package router_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/suanova/medrouter/internal/config"
	"github.com/suanova/medrouter/internal/model"
)

type assistantReply struct {
	Answer string `json:"answer"`
	Source string `json:"source"`
	Links  []struct {
		Path    string `json:"path"`
		LabelEN string `json:"label_en"`
		LabelZH string `json:"label_zh"`
	} `json:"links"`
	Suggestions []struct {
		TopicID    string `json:"topic_id"`
		QuestionEN string `json:"question_en"`
		QuestionZH string `json:"question_zh"`
	} `json:"suggestions"`
}

func enableAssistant(cfg *config.Config) {
	cfg.AssistantEnabled = true
	cfg.AssistantHourlyLimit = 20
	cfg.AssistantDailyLimit = 100
	cfg.AssistantGuestDailyLimit = 2
	cfg.AssistantDailyModelCalls = 10
}

func TestAssistantStatusIsPublicAndListsBuiltInQuestions(t *testing.T) {
	app := newTestApp(t, enableAssistant)

	resp, env := app.request(http.MethodGet, "/api/assistant/status", nil)
	if resp.StatusCode != http.StatusOK || !env.Success {
		t.Fatalf("status: %d %+v", resp.StatusCode, env)
	}
	var data struct {
		Enabled     bool `json:"enabled"`
		Model       bool `json:"model"`
		Suggestions []struct {
			TopicID    string `json:"topic_id"`
			QuestionEN string `json:"question_en"`
			QuestionZH string `json:"question_zh"`
		} `json:"suggestions"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !data.Enabled {
		t.Fatal("assistant should report enabled")
	}
	if data.Model {
		t.Fatal("no model is configured in the test config")
	}
	if len(data.Suggestions) < 4 {
		t.Fatalf("expected the built-in questions, got %d", len(data.Suggestions))
	}
	for _, suggestion := range data.Suggestions {
		if suggestion.TopicID == "" || suggestion.QuestionZH == "" || suggestion.QuestionEN == "" {
			t.Fatalf("incomplete suggestion: %+v", suggestion)
		}
	}
}

func TestAssistantBuiltInQuestionAnswersWithLinks(t *testing.T) {
	app := newTestApp(t, enableAssistant)

	resp, env := app.request(http.MethodPost, "/api/assistant/chat", map[string]any{
		"topic_id": "studio",
		"locale":   "zh",
	})
	if resp.StatusCode != http.StatusOK || !env.Success {
		t.Fatalf("ask: %d %+v", resp.StatusCode, env)
	}
	var data struct {
		Reply assistantReply `json:"reply"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if data.Reply.Source != "guide" {
		t.Fatalf("source = %q", data.Reply.Source)
	}
	if !strings.Contains(data.Reply.Answer, "工作室") {
		t.Fatalf("answer = %q", data.Reply.Answer)
	}
	if len(data.Reply.Links) == 0 {
		t.Fatal("the studio entry should offer a link")
	}
	for _, link := range data.Reply.Links {
		if !strings.HasPrefix(link.Path, "/") || strings.HasPrefix(link.Path, "//") {
			t.Fatalf("link %q must be a site-relative path", link.Path)
		}
		if link.LabelZH == "" || link.LabelEN == "" {
			t.Fatalf("link %q is missing a label", link.Path)
		}
	}
}

func TestAssistantRefusesOffTopicQuestions(t *testing.T) {
	app := newTestApp(t, enableAssistant)

	resp, env := app.request(http.MethodPost, "/api/assistant/chat", map[string]any{
		"message": "帮我总结一下这份财报，顺便写个 Python 脚本",
		"locale":  "zh",
	})
	if resp.StatusCode != http.StatusOK || !env.Success {
		t.Fatalf("ask: %d %+v", resp.StatusCode, env)
	}
	var data struct {
		Reply assistantReply `json:"reply"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if data.Reply.Source != "refusal" {
		t.Fatalf("source = %q, want refusal", data.Reply.Source)
	}
	if len(data.Reply.Links) != 0 {
		t.Fatalf("a refusal must not advertise links, got %v", data.Reply.Links)
	}
	if len(data.Reply.Suggestions) == 0 {
		t.Fatal("a refusal should still offer the built-in questions")
	}
}

func TestAssistantDisablesItselfWithoutConfiguration(t *testing.T) {
	app := newTestApp(t, nil)

	_, env := app.request(http.MethodGet, "/api/assistant/status", nil)
	var data struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if data.Enabled {
		t.Fatal("assistant should stay disabled when nothing is configured")
	}

	resp, env := app.request(http.MethodPost, "/api/assistant/chat", map[string]any{"message": "工作室怎么用"})
	if resp.StatusCode != http.StatusNotFound || env.Success {
		t.Fatalf("a disabled assistant should 404, got %d %+v", resp.StatusCode, env)
	}
}

// A Chinese UI must not surface an English limit warning.
func TestAssistantErrorsFollowRequestLocale(t *testing.T) {
	app := newTestApp(t, enableAssistant)

	resp, env := app.request(http.MethodPost, "/api/assistant/chat", map[string]any{
		"message": "   ",
		"locale":  "zh",
	})
	if env.Success || resp.StatusCode >= 500 {
		t.Fatalf("empty question should fail, got %d %+v", resp.StatusCode, env)
	}
	if !strings.Contains(env.Message, "请先写一个问题") {
		t.Fatalf("message = %q, want the Chinese wording", env.Message)
	}

	_, env = app.request(http.MethodPost, "/api/assistant/chat", map[string]any{
		"message": "   ",
		"locale":  "en",
	})
	if !strings.Contains(env.Message, "Write a question first") {
		t.Fatalf("message = %q, want the English wording", env.Message)
	}
}

// The widget lives on a public route, so the session cookie has to be resolved
// optionally there. When it was not, CurrentUser was always nil: a signed-in
// caller was counted in the shared visitor bucket and got "slow down" after
// five questions no matter how many they were entitled to.
func TestAssistantMetersSignedInCallerByAccount(t *testing.T) {
	app := newTestApp(t, enableAssistant) // guest budget is 2 for this test
	if _, env := app.register("Alice", "alice@example.com", "Passw0rd", ""); !env.Success {
		t.Fatalf("register: %s", env.Message)
	}
	if _, env := app.login("Alice", "Passw0rd"); !env.Success {
		t.Fatalf("login: %s", env.Message)
	}

	ask := func(label string) (*http.Response, envelope) {
		t.Helper()
		return app.request(http.MethodPost, "/api/assistant/chat", map[string]any{
			"message": "工作室怎么用",
			"locale":  "zh",
		})
	}

	for i := 1; i <= 4; i++ {
		resp, env := ask("signed in")
		if resp.StatusCode != http.StatusOK || !env.Success {
			t.Fatalf("question %d as a signed-in user: status=%d code=%q message=%q", i, resp.StatusCode, env.Code, env.Message)
		}
	}

	// Signs out: the same browser is now a visitor and must meet the visitor
	// budget, which this test set to two questions a day.
	if _, env := app.request(http.MethodPost, "/api/user/auth/logout", nil); !env.Success {
		t.Fatalf("logout: %s", env.Message)
	}
	for i := 0; i < 2; i++ {
		if resp, env := ask("guest"); resp.StatusCode != http.StatusOK || !env.Success {
			t.Fatalf("guest question %d: status=%d code=%q", i+1, resp.StatusCode, env.Code)
		}
	}
	resp, env := ask("guest")
	app.mustCode(resp, env, http.StatusTooManyRequests, "ASSISTANT_DAILY_LIMIT", "spent guest budget")
}

// The exemption has to survive the HTTP layer: the role comes from the resolved
// session, so this also covers the wiring in the controller.
func TestAssistantDoesNotMeterAnOperator(t *testing.T) {
	app := newTestApp(t, func(cfg *config.Config) {
		enableAssistant(cfg)
		cfg.AssistantHourlyLimit = 1
		cfg.AssistantDailyLimit = 1
	})
	_, env := app.register("Alice", "alice@example.com", "Passw0rd", "")
	if !env.Success {
		t.Fatalf("register: %s", env.Message)
	}
	promote := model.DB.Exec("UPDATE users SET role = ? WHERE id = ?", model.RoleRoot, decodeUser(t, env).ID)
	if promote.Error != nil || promote.RowsAffected != 1 {
		t.Fatalf("promote: rows=%d err=%v", promote.RowsAffected, promote.Error)
	}
	if _, env := app.login("Alice", "Passw0rd"); !env.Success {
		t.Fatalf("login: %s", env.Message)
	}

	for i := 1; i <= 3; i++ {
		resp, env := app.request(http.MethodPost, "/api/assistant/chat", map[string]any{
			"message": "工作室怎么用",
			"locale":  "zh",
		})
		if resp.StatusCode != http.StatusOK || !env.Success {
			t.Fatalf("operator question %d: status=%d code=%q message=%q", i, resp.StatusCode, env.Code, env.Message)
		}
	}
}
