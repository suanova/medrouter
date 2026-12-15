package controller

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/suanova/medrouter/internal/assistant"
	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/middleware"
)

// AssistantController serves the in-app help widget. Both routes are public:
// the widget is most useful to someone deciding whether to sign up, and every
// answer comes from the curated knowledge base, so a visitor cannot make the
// deployment say anything the operators did not publish.
type AssistantController struct {
	assistant *assistant.Service
}

func NewAssistantController(service *assistant.Service) *AssistantController {
	return &AssistantController{assistant: service}
}

// Status tells the widget whether to render and which built-in questions to
// show. It stays available when the assistant is off so the frontend can hide
// the launcher without treating 404 as an error.
func (h *AssistantController) Status(c *gin.Context) {
	enabled := h.assistant != nil && h.assistant.Enabled()
	payload := gin.H{"enabled": false}
	if enabled {
		suggestions := h.assistant.Suggestions()
		items := make([]gin.H, 0, len(suggestions))
		for _, suggestion := range suggestions {
			items = append(items, gin.H{
				"topic_id":    suggestion.TopicID,
				"question_en": suggestion.QuestionEN,
				"question_zh": suggestion.QuestionZH,
			})
		}
		payload = gin.H{
			"enabled":     true,
			"model":       h.assistant.ModelEnabled(),
			"suggestions": items,
		}
	}
	common.Success(c, payload)
}

type assistantAskRequest struct {
	Message string           `json:"message"`
	TopicID string           `json:"topic_id"`
	History []assistant.Turn `json:"history"`
	Locale  string           `json:"locale"`
}

// Ask answers one question. A signed-in caller is metered per account, a
// visitor per IP; the service applies both limits before any model call.
func (h *AssistantController) Ask(c *gin.Context) {
	locale := assistantLocale("", c.GetHeader("Accept-Language"))
	if h.assistant == nil || !h.assistant.Enabled() {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "ASSISTANT_DISABLED", assistantMessage(locale, "智能助手暂不可用", "The assistant is not available")))
		return
	}
	var req assistantAskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.NewAPIError("INVALID_REQUEST", assistantMessage(locale, "请求格式不正确", "Invalid request body")))
		return
	}
	// The UI knows which language it is showing, so its explicit value wins.
	locale = assistantLocale(req.Locale, c.GetHeader("Accept-Language"))

	userID := int64(0)
	admin := false
	if user := middleware.CurrentUser(c); user != nil {
		userID = user.ID
		admin = user.IsRoot()
	}

	reply, err := h.assistant.Ask(c.Request.Context(), assistant.Request{
		Message: req.Message,
		TopicID: req.TopicID,
		History: req.History,
		UserID:  userID,
		Admin:   admin,
		IP:      c.ClientIP(),
		Locale:  locale,
	})
	if err != nil {
		writeAssistantError(c, err, locale)
		return
	}
	common.Success(c, gin.H{"reply": reply})
}

// assistantMessage picks the message for the caller's language so a Chinese UI
// never shows an English limit warning.
func assistantMessage(locale, zh, en string) string {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return zh
	}
	return en
}

// assistantLocale picks the answer language: the UI knows which language it is
// showing, so its explicit value wins; the header is only a fallback for a
// client that omits it.
func assistantLocale(requested string, acceptLanguage string) string {
	if value := strings.TrimSpace(requested); value != "" {
		if strings.HasPrefix(strings.ToLower(value), "zh") {
			return "zh"
		}
		return "en"
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(acceptLanguage)), "zh") {
		return "zh"
	}
	return "en"
}

func writeAssistantError(c *gin.Context, err error, locale string) {
	switch {
	case errors.Is(err, assistant.ErrEmptyMessage):
		common.Fail(c, common.NewAPIError("INVALID_REQUEST", assistantMessage(locale, "请先写一个问题", "Write a question first")))
	case errors.Is(err, assistant.ErrQuestionTooLong):
		common.Fail(c, common.NewAPIError("INVALID_REQUEST", assistantMessage(locale, "问题太长了，请缩短后再问", "That question is too long; please shorten it")))
	case errors.Is(err, assistant.ErrRateLimited):
		common.Fail(c, common.NewAPIErrorStatus(http.StatusTooManyRequests, "ASSISTANT_RATE_LIMITED",
			assistantMessage(locale, "提问太快了，请稍后再试", "Too many questions in a short time; please try again later")))
	case errors.Is(err, assistant.ErrDailyLimit):
		common.Fail(c, common.NewAPIErrorStatus(http.StatusTooManyRequests, "ASSISTANT_DAILY_LIMIT",
			assistantMessage(locale, "今天的提问次数已用完，请明天再来", "Today's question limit is used up; please try again tomorrow")))
	case errors.Is(err, assistant.ErrDisabled):
		common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "ASSISTANT_DISABLED", assistantMessage(locale, "智能助手暂不可用", "The assistant is not available")))
	default:
		log.Printf("assistant: %v", err)
		common.Fail(c, common.NewAPIErrorStatus(http.StatusInternalServerError, "INTERNAL_ERROR", "Internal server error"))
	}
}
