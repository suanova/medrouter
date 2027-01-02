package controller

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/config"
	"github.com/suanova/medrouter/internal/middleware"
	"github.com/suanova/medrouter/internal/service"
)

// chatSessionIDPattern matches the ids dsh-api mints (sess-<base36>-<random>).
// The same value also reaches an upstream URL path, so anything outside this
// alphabet is rejected rather than escaped.
var chatSessionIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,200}$`)

// ChatController exposes the DeepSeek Harness agent behind the 对话 page.
// Every call carries the authenticated user's id to dsh-api; the runtime owns
// workspace separation and refuses tasks/sessions created by another account.

// Science tasks should always finish with a rendered Quarto report, not only
// loose Markdown and figures. dsh-api injects this instruction once at session
// creation (continuations keep the original system message in history).
// dsh-medicine (unlike the retired dsh-science bundle) ships no report_plan/
// report_build tools, so the workflow is direct: write a Quarto qmd and render
// it with the quarto CLI preinstalled in the science image.
const scienceReportSystemPrompt = "When you finish a scientific research task and are about to send the final answer, you MUST produce a rendered Quarto HTML report first: write reports/index.qmd covering methods, results and figures, then run `quarto render reports/index.qmd --to html --output-dir _site` so the report lands at reports/_site/index.html, then include that path in the final response. Do not stop at final_answer.md or figures only; if the render fails, report the error and fix the cause when possible. Skip report generation only when the user explicitly asks for a quick answer without a report."

type ChatController struct {
	cfg     *config.Config
	dsh     *service.DshClient
	science bool
}

func NewChatController(cfg *config.Config, dsh *service.DshClient) *ChatController {
	return &ChatController{cfg: cfg, dsh: dsh}
}

// NewScienceController exposes the isolated dsh-science runtime through the
// same task/turn contract as Chat. It keeps its own enable switch, preset,
// prompt limit and upload volume so the two pages cannot cross-configure.
func NewScienceController(cfg *config.Config, dsh *service.DshClient) *ChatController {
	return &ChatController{cfg: cfg, dsh: dsh, science: true}
}

func (cc *ChatController) enabled() bool {
	if cc.dsh == nil || !cc.dsh.Enabled() {
		return false
	}
	if cc.science {
		return cc.cfg.ScienceEnabled
	}
	return cc.cfg.DshEnabled
}

func (cc *ChatController) defaultPreset() string {
	if cc.science {
		return cc.cfg.ScienceDefaultPreset
	}
	return cc.cfg.DshDefaultPreset
}

func (cc *ChatController) maxPromptChars() int {
	if cc.science {
		return cc.cfg.ScienceMaxPromptChars
	}
	return cc.cfg.DshMaxPromptChars
}

func (cc *ChatController) uploadConfig() (service.DshUploadConfig, error) {
	if cc.science {
		return service.LoadScienceUploadConfig(cc.cfg)
	}
	return service.LoadDshUploadConfig(cc.cfg)
}

func (cc *ChatController) uploadSettings() (enabled bool, maxBytes int64, maxFiles int, accept []string) {
	if cc.science {
		return cc.cfg.ScienceUploadsEnabled(), cc.cfg.ScienceUploadMaxBytes, cc.cfg.ScienceUploadMaxFiles, service.ScienceUploadAccept()
	}
	return cc.cfg.DshUploadsEnabled(), cc.cfg.DshUploadMaxBytes, cc.cfg.DshUploadMaxFiles, service.DshUploadAccept()
}

// Status reports whether the page can be used and which models the caller can
// run the agent on: the platform's configured external models plus the
// caller's own running inference deployments.
func (cc *ChatController) Status(c *gin.Context) {
	enabled := cc.enabled()
	var models []service.AgentModel
	if user := middleware.CurrentUser(c); user != nil {
		var found []service.AgentModel
		var err error
		if cc.science {
			found, err = service.ListExternalAgentModels(cc.cfg.DshExternalModelsFile)
		} else {
			found, err = service.ListChatAgentModels(user.ID, cc.cfg.DshExternalModelsFile)
		}
		if err != nil {
			log.Printf("chat: list models for user %d: %v", user.ID, err)
			common.Fail(c, common.NewAPIErrorStatus(http.StatusInternalServerError, "INTERNAL_ERROR", "Internal server error"))
			return
		}
		models = found
	}
	options := make([]gin.H, 0, len(models))
	for _, agentModel := range models {
		options = append(options, gin.H{"id": agentModel.ID, "name": agentModel.Name})
	}
	defaultModel := ""
	if len(models) > 0 {
		defaultModel = models[0].ID
	}
	uploadsEnabled, maxBytes, maxFiles, accept := cc.uploadSettings()
	payload := gin.H{
		"enabled":          enabled,
		"default_preset":   cc.defaultPreset(),
		"max_prompt_chars": cc.maxPromptChars(),
		"models":           options,
		"default_model":    defaultModel,
		"uploads": gin.H{
			"enabled":   enabled && uploadsEnabled,
			"max_bytes": maxBytes,
			"max_files": maxFiles,
			"accept":    accept,
		},
	}
	common.Success(c, payload)
}

// RuntimeModels feeds the dsh container's startup catalog. It is not a browser
// endpoint: the dsh pod authenticates with the shared DSH_API_KEY and receives
// every running deployment plus the configured external models (the runtime
// serves all accounts; the Chat page filters per user).
func (cc *ChatController) RuntimeModels(c *gin.Context) {
	token := strings.TrimSpace(strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer "))
	if cc.cfg.DshAPIKey == "" || subtle.ConstantTimeCompare([]byte(token), []byte(cc.cfg.DshAPIKey)) != 1 {
		common.AbortFail(c, common.NewAPIErrorStatus(http.StatusUnauthorized, "UNAUTHORIZED", "Invalid runtime token"))
		return
	}
	var models []service.RuntimeAgentModel
	var err error
	if cc.science {
		models, err = service.RuntimeExternalAgentModels(cc.cfg.DshExternalModelsFile, cc.cfg.DshExternalProviderPrefix)
	} else {
		models, err = service.RuntimeAgentModels(cc.cfg.DshExternalModelsFile, cc.cfg.DshExternalProviderPrefix)
	}
	if err != nil {
		log.Printf("chat: list runtime models: %v", err)
		common.Fail(c, common.NewAPIErrorStatus(http.StatusInternalServerError, "INTERNAL_ERROR", "Internal server error"))
		return
	}
	common.Success(c, gin.H{"models": models})
}

type chatSubmitRequest struct {
	Prompt         string                  `json:"prompt"`
	SessionID      string                  `json:"sessionId"`
	NewSession     bool                    `json:"newSession"`
	RecoveryPrompt string                  `json:"recoveryPrompt"`
	Preset         string                  `json:"preset"`
	Model          string                  `json:"model"`
	Attachments    []service.DshAttachment `json:"attachments"`
}

// Submit starts one turn. It returns as soon as dsh-api has queued the task;
// the client polls GET /chat/tasks/:id for the reply and artifacts.
func (cc *ChatController) Submit(c *gin.Context) {
	if !cc.enabled() {
		common.Fail(c, common.NewAPIError("AGENT_UNAVAILABLE", "The agent is not available"))
		return
	}
	user := middleware.CurrentUser(c)
	if user == nil {
		common.AbortFail(c, common.NewAPIErrorStatus(http.StatusUnauthorized, "UNAUTHENTICATED", "Please sign in"))
		return
	}
	var req chatSubmitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.NewAPIError("INVALID_REQUEST", "Invalid request body"))
		return
	}
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		common.Fail(c, common.NewAPIError("INVALID_REQUEST", "Write a message before sending"))
		return
	}
	if utf8.RuneCountInString(prompt) > cc.maxPromptChars() {
		common.Fail(c, common.NewAPIError("INVALID_REQUEST",
			fmt.Sprintf("The message can be at most %d characters", cc.maxPromptChars())))
		return
	}
	if req.SessionID != "" && !chatSessionIDPattern.MatchString(req.SessionID) {
		common.Fail(c, common.NewAPIError("INVALID_REQUEST", "Invalid session id"))
		return
	}

	attachments := req.Attachments
	if len(attachments) > 0 {
		upload, err := cc.uploadConfig()
		if err != nil {
			common.Fail(c, common.NewAPIError("UPLOADS_DISABLED", "File uploads are not configured"))
			return
		}
		if req.SessionID == "" {
			common.Fail(c, common.NewAPIError("INVALID_ATTACHMENT", "A session id is required for attachments"))
			return
		}
		if err := service.ValidateDshAttachmentsInSession(upload, user.ID, req.SessionID, attachments); err != nil {
			common.Fail(c, common.NewAPIError("INVALID_ATTACHMENT", err.Error()))
			return
		}
	}

	preset := strings.TrimSpace(req.Preset)
	if cc.science {
		// The science page always runs the dsh-science preset; letting a
		// browser request choose another one would bypass its persona and tools.
		preset = cc.defaultPreset()
	} else if preset == "" {
		preset = cc.defaultPreset()
	}
	// The model is either a platform-configured external model or one of the
	// caller's running inference deployments; anything else must not reach the
	// gateway, which would otherwise serve another account's endpoint.
	model := strings.TrimSpace(req.Model)
	if model == "" {
		common.Fail(c, common.NewAPIError("INVALID_REQUEST", "Select a model"))
		return
	}
	var route service.AgentModelRoute
	var allowed bool
	var routeErr error
	if cc.science {
		// Science only runs on platform-configured external endpoints
		// (CubeRouter), never on models launched inside MedRouter.
		route, allowed, routeErr = service.ResolveExternalAgentModelRoute(
			cc.cfg.DshExternalModelsFile, cc.cfg.DshExternalProviderPrefix, model)
	} else {
		route, allowed, routeErr = service.ResolveAgentModelRoute(
			user.ID, cc.cfg.DshExternalModelsFile, cc.cfg.DshExternalProviderPrefix, cc.cfg.DshProviderPrefix, model)
	}
	if routeErr != nil {
		log.Printf("chat: resolve model for user %d: %v", user.ID, routeErr)
		common.Fail(c, common.NewAPIErrorStatus(http.StatusInternalServerError, "INTERNAL_ERROR", "Internal server error"))
		return
	}
	if !allowed {
		common.Fail(c, common.NewAPIError("MODEL_NOT_AVAILABLE",
			"That model is not available; pick one from the list"))
		return
	}
	// Deployments served by a non-chat engine (NER, embeddings, segmentation)
	// would reach the AI gateway and fail there with an opaque 404. External
	// models are platform-configured chat endpoints and skip this check.
	if !cc.science && route.Provider == cc.cfg.DshProviderPrefix+model {
		found, chatCapable, capErr := service.RunningAgentModelChatCapable(user.ID, model)
		if capErr != nil {
			log.Printf("chat: check model capability for user %d: %v", user.ID, capErr)
			common.Fail(c, common.NewAPIErrorStatus(http.StatusInternalServerError, "INTERNAL_ERROR", "Internal server error"))
			return
		}
		if found && !chatCapable {
			common.Fail(c, common.NewAPIErrorStatus(http.StatusConflict, "MODEL_NOT_CHAT_CAPABLE",
				"That model does not provide a chat API; use it in Studio instead"))
			return
		}
	}
	system := ""
	if cc.science {
		system = scienceReportSystemPrompt
	}
	task, err := cc.dsh.Submit(c.Request.Context(), user.ID, service.DshSubmitInput{
		Prompt:      prompt,
		SessionID:   req.SessionID,
		NewSession:  req.NewSession,
		Preset:      preset,
		Model:       route.Model,
		Provider:    route.Provider,
		System:      system,
		Attachments: attachments,
	})
	if err != nil {
		// dsh-api answers 404 only after verifying the established session is
		// missing/foreign. Recover here, on the server: allocate a fresh id,
		// copy the user's attachments into that session and replay the recap
		// prompt. A client cannot request attachment transfer by itself.
		var dshErr *service.DshError
		if req.SessionID != "" && !req.NewSession && errors.As(err, &dshErr) && dshErr.Status == http.StatusNotFound {
			freshSessionID, genErr := newRecoverySessionID()
			if genErr != nil {
				common.Fail(c, common.NewAPIErrorStatus(http.StatusInternalServerError, "INTERNAL_ERROR", "Internal server error"))
				return
			}
			if len(attachments) > 0 {
				upload, uploadErr := cc.uploadConfig()
				if uploadErr != nil {
					common.Fail(c, common.NewAPIError("UPLOADS_DISABLED", "File uploads are not configured"))
					return
				}
				transferred, transferErr := service.PrepareDshAttachmentsInSession(upload, user.ID, freshSessionID, attachments)
				if transferErr != nil {
					common.Fail(c, common.NewAPIError("INVALID_ATTACHMENT", transferErr.Error()))
					return
				}
				attachments = transferred
			}
			recoveryPrompt := strings.TrimSpace(req.RecoveryPrompt)
			if recoveryPrompt == "" {
				recoveryPrompt = prompt
			}
			task, err = cc.dsh.Submit(c.Request.Context(), user.ID, service.DshSubmitInput{
				Prompt:      recoveryPrompt,
				SessionID:   freshSessionID,
				NewSession:  true,
				Preset:      preset,
				Model:       route.Model,
				Provider:    route.Provider,
				System:      system,
				Attachments: attachments,
			})
		}
		if err != nil {
			writeChatError(c, err)
			return
		}
	}
	common.Success(c, gin.H{"task": task})
}

// Task polls one turn. dsh-api fails closed on another user's task id, and the
// user id forwarded here is the one the submit used, so ownership carries over.
func (cc *ChatController) Task(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		common.AbortFail(c, common.NewAPIErrorStatus(http.StatusUnauthorized, "UNAUTHENTICATED", "Please sign in"))
		return
	}
	if !cc.enabled() {
		common.Fail(c, common.NewAPIError("AGENT_UNAVAILABLE", "The agent is not available"))
		return
	}
	task, err := cc.dsh.Task(c.Request.Context(), user.ID, c.Param("id"))
	if err != nil {
		writeChatError(c, err)
		return
	}
	common.Success(c, gin.H{"task": task})
}

// AnswerQuestion forwards a reply to the running task's ask_user_question call.
func (cc *ChatController) AnswerQuestion(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		common.AbortFail(c, common.NewAPIErrorStatus(http.StatusUnauthorized, "UNAUTHENTICATED", "Please sign in"))
		return
	}
	if !cc.enabled() {
		common.Fail(c, common.NewAPIError("AGENT_UNAVAILABLE", "The agent is not available"))
		return
	}
	var body struct {
		CallID  string          `json:"callId"`
		Answers json.RawMessage `json:"answers"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || len(body.Answers) == 0 {
		common.Fail(c, common.NewAPIError("INVALID_REQUEST", "answers are required"))
		return
	}
	callID := c.Param("callId")
	if strings.TrimSpace(callID) == "" {
		common.Fail(c, common.NewAPIError("INVALID_REQUEST", "callId is required"))
		return
	}
	if strings.TrimSpace(body.CallID) != "" && body.CallID != callID {
		common.Fail(c, common.NewAPIError("INVALID_REQUEST", "callId must match the route"))
		return
	}
	if err := cc.dsh.AnswerQuestion(c.Request.Context(), user.ID, c.Param("id"), callID, body.Answers); err != nil {
		writeChatError(c, err)
		return
	}
	common.Success(c, gin.H{"status": "answered"})
}

// Cancel stops a running turn. Nothing is resubmitted; the task settles as
// canceled and the UI unlocks the composer.
func (cc *ChatController) Cancel(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		common.AbortFail(c, common.NewAPIErrorStatus(http.StatusUnauthorized, "UNAUTHENTICATED", "Please sign in"))
		return
	}
	if !cc.enabled() {
		common.Fail(c, common.NewAPIError("AGENT_UNAVAILABLE", "The agent is not available"))
		return
	}
	if err := cc.dsh.Cancel(c.Request.Context(), user.ID, c.Param("id")); err != nil {
		writeChatError(c, err)
		return
	}
	common.Success(c, gin.H{"status": "cancel-requested"})
}

// Upload stores one attachment in the volume shared with the dsh pod. One file
// per request lets the UI retry a single failed upload.
func (cc *ChatController) Upload(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		common.AbortFail(c, common.NewAPIErrorStatus(http.StatusUnauthorized, "UNAUTHENTICATED", "Please sign in"))
		return
	}
	if !cc.enabled() {
		common.Fail(c, common.NewAPIError("UPLOADS_DISABLED", "The agent is not available"))
		return
	}
	upload, err := cc.uploadConfig()
	if err != nil {
		common.Fail(c, common.NewAPIError("UPLOADS_DISABLED", "File uploads are not configured"))
		return
	}
	// Uploads are multipart and much larger than the JSON API body limit, and
	// the server's global 30s read/write deadlines are tuned for JSON. Give
	// this one request room to finish on a slow link.
	responseController := http.NewResponseController(c.Writer)
	_ = responseController.SetReadDeadline(time.Now().Add(5 * time.Minute))
	// The response is tiny, but it is written after the slow body has been
	// received; the server's global 60s write deadline would otherwise expire
	// before the saved attachment receipt can be sent.
	_ = responseController.SetWriteDeadline(time.Now().Add(5 * time.Minute))
	// Leave 1 MiB for the multipart envelope; SaveDshAttachment enforces the
	// real file size again after writing.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, upload.MaxBytes+(1<<20))
	// 1 MiB stays in memory; the rest spills to a temp file that is copied into
	// the shared volume and then removed.
	if err := c.Request.ParseMultipartForm(1 << 20); err != nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusRequestEntityTooLarge, "INVALID_REQUEST",
			fmt.Sprintf("Upload a single file of at most %d MB", upload.MaxBytes>>20)))
		return
	}
	defer func() {
		if c.Request.MultipartForm != nil {
			_ = c.Request.MultipartForm.RemoveAll()
		}
	}()
	file, err := c.FormFile("file")
	if err != nil {
		common.Fail(c, common.NewAPIError("INVALID_REQUEST", "Upload a single file in the file field"))
		return
	}
	relativePath := strings.TrimSpace(c.PostForm("path"))
	sessionID := strings.TrimSpace(c.PostForm("sessionId"))
	if !chatSessionIDPattern.MatchString(sessionID) {
		common.Fail(c, common.NewAPIError("INVALID_REQUEST", "A valid session id is required"))
		return
	}
	attachment, err := service.SaveDshAttachmentInSession(upload, user.ID, sessionID, file, relativePath)
	if err != nil {
		common.Fail(c, common.NewAPIError("INVALID_ATTACHMENT", err.Error()))
		return
	}
	common.Success(c, gin.H{"attachment": attachment})
}

// Artifact proxies one produced file. Bytes stream through MedRouter so the
// dsh pod stays cluster-internal and the browser only needs the session cookie.
func (cc *ChatController) Artifact(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		common.AbortFail(c, common.NewAPIErrorStatus(http.StatusUnauthorized, "UNAUTHENTICATED", "Please sign in"))
		return
	}
	if !cc.enabled() {
		common.Fail(c, common.NewAPIError("AGENT_UNAVAILABLE", "The agent is not available"))
		return
	}
	resp, err := cc.dsh.DownloadArtifact(c.Request.Context(), user.ID, c.Param("id"), c.Param("key"))
	if err != nil {
		writeChatError(c, err)
		return
	}
	defer resp.Body.Close()

	if contentType := strings.TrimSpace(resp.Header.Get("Content-Type")); contentType != "" {
		c.Header("Content-Type", contentType)
	} else {
		c.Header("Content-Type", "application/octet-stream")
	}
	if disposition := strings.TrimSpace(resp.Header.Get("Content-Disposition")); disposition != "" {
		c.Header("Content-Disposition", disposition)
	}
	if length := strings.TrimSpace(resp.Header.Get("Content-Length")); length != "" {
		c.Header("Content-Length", length)
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Status(http.StatusOK)
	// A produced file can be tens of megabytes; extend the server's 60s write
	// deadline for this response only.
	_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(5 * time.Minute))
	if _, err := io.Copy(c.Writer, resp.Body); err != nil {
		// The client went away; there is no response left to correct.
		return
	}
}

// writeChatError keeps upstream error text out of 5xx responses while still
// giving the page a stable code it can translate.
func writeChatError(c *gin.Context, err error) {
	var dshErr *service.DshError
	if errors.As(err, &dshErr) {
		switch {
		case dshErr.Status == http.StatusNotFound:
			common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "TASK_NOT_FOUND", "Task not found"))
		case dshErr.Status >= 400 && dshErr.Status < 500:
			message := dshErr.Message
			if message == "" {
				message = "The agent rejected the request"
			}
			common.Fail(c, common.NewAPIError("AGENT_REQUEST_INVALID", message))
		default:
			log.Printf("chat: dsh returned %d: %v", dshErr.Status, dshErr)
			common.Fail(c, common.NewAPIErrorStatus(http.StatusBadGateway, "AGENT_ERROR", "The agent failed to process the request"))
		}
		return
	}
	var unavailable *service.DshUnavailableError
	if errors.As(err, &unavailable) {
		log.Printf("chat: dsh unavailable: %v", err)
		common.Fail(c, common.NewAPIErrorStatus(http.StatusServiceUnavailable, "AGENT_UNAVAILABLE", "The agent is not reachable"))
		return
	}
	log.Printf("chat: %v", err)
	common.Fail(c, common.NewAPIErrorStatus(http.StatusInternalServerError, "INTERNAL_ERROR", "Internal server error"))
}

func newRecoverySessionID() (string, error) {
	random := make([]byte, 6)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return "api-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "-" + hex.EncodeToString(random), nil
}
