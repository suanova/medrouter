package router_test

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/suanova/medrouter/internal/config"
	"github.com/suanova/medrouter/internal/model"
	"github.com/suanova/medrouter/internal/service"
)

// dshFake records what MedRouter forwarded to the agent runtime and answers
// the dsh-api task endpoints.
type dshFake struct {
	mu             sync.Mutex
	lastUser       string
	lastPrompt     string
	lastSession    string
	lastNewSession bool
	lastPreset     string
	lastModel      string
	lastProvider   string
	lastSystem     string
	cancelCalled   bool
	answerCall     string
	answerBody     string
}

func (f *dshFake) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Record the identity on every call: polling and download must carry the
		// same user as the submit.
		if user := r.Header.Get("X-DSH-User-Id"); user != "" {
			f.mu.Lock()
			f.lastUser = user
			f.mu.Unlock()
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/tasks":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.mu.Lock()
			f.lastPrompt, _ = body["prompt"].(string)
			f.lastSession, _ = body["sessionId"].(string)
			f.lastNewSession, _ = body["newSession"].(bool)
			f.lastPreset, _ = body["preset"].(string)
			f.lastModel, _ = body["model"].(string)
			f.lastProvider, _ = body["provider"].(string)
			f.lastSystem, _ = body["system"].(string)
			f.mu.Unlock()
			// Simulates a session that lived on a dsh pod which no longer
			// holds it (scale-in or restart).
			if f.lastSession == "sess-missing" {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"ok":false,"error":{"code":"unknown_session","message":"session sess-missing was not created through this API"}}`))
				return
			}
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"ok":true,"data":{"taskId":"task-1","sessionId":"sess-1","status":"running"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/tasks/task-1":
			_, _ = w.Write([]byte(`{"ok":true,"data":{"taskId":"task-1","sessionId":"sess-1","status":"completed","reply":"done","pendingQuestions":[{"callId":"call-1","questions":[{"id":"q1","question":"topic?"}]}],"artifacts":[{"key":"report.pdf","type":"file","mimeType":"application/pdf","name":"report.pdf"}]}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/tasks/task-1/questions/call-1/answer":
			raw, _ := io.ReadAll(r.Body)
			f.mu.Lock()
			f.answerCall = "call-1"
			f.answerBody = string(raw)
			f.mu.Unlock()
			_, _ = w.Write([]byte(`{"ok":true,"data":{"taskId":"task-1","callId":"call-1","status":"answered"}}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/tasks/task-1":
			f.mu.Lock()
			f.cancelCalled = true
			f.mu.Unlock()
			_, _ = w.Write([]byte(`{"ok":true,"data":{"taskId":"task-1","status":"cancel-requested"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/tasks/task-1/files/report.pdf":
			w.Header().Set("Content-Type", "application/pdf")
			w.Header().Set("Content-Disposition", `attachment; filename="report.pdf"`)
			_, _ = w.Write([]byte("pdf-bytes"))
		default:
			http.NotFound(w, r)
		}
	})
}

func (f *dshFake) snapshot() (user, prompt, session, preset, model, provider string, canceled bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastUser, f.lastPrompt, f.lastSession, f.lastPreset, f.lastModel, f.lastProvider, f.cancelCalled
}

func (f *dshFake) system() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastSystem
}

func (f *dshFake) sessionPayload() (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastSession, f.lastNewSession
}

func newChatTestApp(t *testing.T, fake *dshFake) *testApp {
	t.Helper()
	return newChatTestAppWith(t, fake, nil)
}

// newChatTestAppWith lets a test add DSH settings on top of the standard chat
// configuration (for example an external model catalog file).
func newChatTestAppWith(t *testing.T, fake *dshFake, mutate func(*config.Config)) *testApp {
	t.Helper()
	server := httptest.NewServer(fake.handler())
	t.Cleanup(server.Close)
	return newTestApp(t, func(cfg *config.Config) {
		cfg.DshEnabled = true
		cfg.DshBaseURL = server.URL
		cfg.DshAPIKey = "secret"
		cfg.DshDefaultPreset = "standard"
		cfg.DshMaxPromptChars = 10000
		cfg.DshProviderPrefix = "mr-"
		cfg.DshUploadRoot = filepath.Join(t.TempDir(), "dsh")
		cfg.DshUploadMount = "/data/uploads"
		cfg.DshUploadMaxBytes = 1 << 20
		cfg.DshUploadMaxFiles = 5
		if mutate != nil {
			mutate(cfg)
		}
	})
}

// seedInference adds one deployment row the way the Studio reconciler would.
func seedInference(t *testing.T, ownerID int64, name, source, phase string) {
	t.Helper()
	row := model.Workspace{
		OwnerID:    ownerID,
		Kind:       service.WorkspaceInference,
		SourceKind: "model",
		SourceName: source,
		Name:       name,
		Namespace:  "medrouter-workspace",
		Phase:      phase,
		Matched:    "{}",
		Spec:       `{"modelRef":"` + source + `"}`,
	}
	if err := model.DB.Create(&row).Error; err != nil {
		t.Fatalf("seed inference %s: %v", name, err)
	}
}

// upload posts one multipart file through the authenticated session.
func (a *testApp) upload(filename, content string) (*http.Response, envelope) {
	a.t.Helper()
	return a.uploadAt("/api/chat/uploads", filename, content)
}

func (a *testApp) uploadAt(endpoint, filename, content string) (*http.Response, envelope) {
	a.t.Helper()
	return a.uploadAtWithPath(endpoint, filename, content, "")
}

func (a *testApp) uploadAtWithPath(endpoint, filename, content, relativePath string) (*http.Response, envelope) {
	a.t.Helper()
	return a.uploadAtWithSession(endpoint, filename, content, relativePath, "")
}

func (a *testApp) uploadAtWithSession(endpoint, filename, content, relativePath, sessionID string) (*http.Response, envelope) {
	a.t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	if relativePath != "" {
		if err := writer.WriteField("path", relativePath); err != nil {
			a.t.Fatalf("WriteField path: %v", err)
		}
	}
	if sessionID != "" {
		if err := writer.WriteField("sessionId", sessionID); err != nil {
			a.t.Fatalf("WriteField sessionId: %v", err)
		}
	}
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		a.t.Fatalf("CreateFormFile: %v", err)
	}
	_, _ = part.Write([]byte(content))
	if err := writer.Close(); err != nil {
		a.t.Fatalf("close writer: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, a.server.URL+a.apiPath(endpoint), body)
	if err != nil {
		a.t.Fatalf("new upload request: %v", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Origin", a.cfg.PublicOrigin)
	resp, err := a.client.Do(req)
	if err != nil {
		a.t.Fatalf("upload: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		a.t.Fatalf("read upload response: %v", err)
	}
	var env envelope
	if len(raw) > 0 && strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		if err := json.Unmarshal(raw, &env); err != nil {
			a.t.Fatalf("decode upload envelope: %v (%s)", err, raw)
		}
	}
	return resp, env
}

func TestChatRequiresSignIn(t *testing.T) {
	app := newChatTestApp(t, &dshFake{})
	resp, env := app.request(http.MethodGet, "/api/chat/status", nil)
	app.mustCode(resp, env, http.StatusUnauthorized, "UNAUTHENTICATED", "chat status without a session")
}

func TestChatFlowScopesEveryCallToTheSignedInUser(t *testing.T) {
	fake := &dshFake{}
	app := newChatTestApp(t, fake)

	// Unauthenticated status is checked first so the route is proven closed.
	if resp, env := app.request(http.MethodGet, "/api/chat/status", nil); resp.StatusCode != http.StatusUnauthorized || env.Success {
		t.Fatalf("unauthenticated status: %d %+v", resp.StatusCode, env)
	}

	app.registerOrFail("alice", "alice@example.com", "Password1abc")
	if _, env := app.login("alice", "Password1abc"); !env.Success {
		t.Fatalf("login alice: %+v", env)
	}
	_, selfEnv := app.self()
	aliceID := decodeUser(t, selfEnv).ID

	// Alice has one ready deployment and one stopped one. Only the running
	// service may be offered and used.
	const aliceService = "biomistral-7b-u1-svc"
	seedInference(t, aliceID, aliceService, "biomistral-7b-medmcqa-u3-lora", model.WorkspaceRunning)
	// A stopped service on another account must not reach the runtime catalog;
	// one-per-kind also means Alice cannot have a second inference row.
	seedInference(t, 99, "stopped-u99-svc", "stopped", model.WorkspaceStopped)

	_, env := app.request(http.MethodGet, "/api/chat/status", nil)
	app.mustSuccess(env, "chat status")
	var status struct {
		Enabled      bool   `json:"enabled"`
		DefaultModel string `json:"default_model"`
		Models       []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"models"`
		Uploads struct {
			Enabled bool `json:"enabled"`
		} `json:"uploads"`
	}
	if err := json.Unmarshal(env.Data, &status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if !status.Enabled || !status.Uploads.Enabled {
		t.Fatalf("status = %+v", status)
	}
	if len(status.Models) != 1 || status.Models[0].ID != aliceService || status.DefaultModel != aliceService {
		t.Fatalf("models = %+v, default = %q", status.Models, status.DefaultModel)
	}
	if status.Models[0].Name != "biomistral-7b-medmcqa-u3-lora" {
		t.Fatalf("display name = %q", status.Models[0].Name)
	}

	// Alice uploads one file into her conversation and attaches it.
	const aliceSession = "api-chat-session-alice"
	_, uploadEnv := app.uploadAtWithSession("/api/chat/uploads", "deck.pdf", "pdf", "", aliceSession)
	app.mustSuccess(uploadEnv, "alice upload")
	var uploaded struct {
		Attachment struct {
			Name string `json:"name"`
			Path string `json:"path"`
		} `json:"attachment"`
	}
	if err := json.Unmarshal(uploadEnv.Data, &uploaded); err != nil {
		t.Fatalf("decode upload: %v", err)
	}
	if !strings.Contains(uploaded.Attachment.Path, "/"+aliceSession+"/") || !strings.HasSuffix(uploaded.Attachment.Path, "deck.pdf") {
		t.Fatalf("attachment = %+v", uploaded.Attachment)
	}

	crossHTTP, crossEnv := app.request(http.MethodPost, "/api/chat/tasks", map[string]any{
		"prompt":              "wrong session",
		"sessionId":           "api-chat-session-other",
		"newSession":          true,
		"transferAttachments": true,
		"model":               aliceService,
		"attachments":         []map[string]any{{"name": "deck.pdf", "path": uploaded.Attachment.Path}},
	})
	app.mustCode(crossHTTP, crossEnv, http.StatusOK, "INVALID_ATTACHMENT", "same user different session")

	_, submitEnv := app.request(http.MethodPost, "/api/chat/tasks", map[string]any{
		"prompt":      "build a deck",
		"sessionId":   aliceSession,
		"newSession":  true,
		"model":       aliceService,
		"attachments": []map[string]any{{"name": "deck.pdf", "path": uploaded.Attachment.Path}},
	})
	app.mustSuccess(submitEnv, "alice submit")
	user, prompt, _, preset, modelName, provider, _ := fake.snapshot()
	if user != jsonNumber(aliceID) {
		t.Fatalf("forwarded user = %q, want %d", user, aliceID)
	}
	if !strings.Contains(prompt, uploaded.Attachment.Path) || preset != "standard" {
		t.Fatalf("prompt = %q preset = %q", prompt, preset)
	}
	if modelName != aliceService || provider != "mr-"+aliceService {
		t.Fatalf("forwarded model/provider = %q/%q", modelName, provider)
	}

	// A model outside the caller's running set is rejected before it reaches
	// the runtime: unknown, stopped, or another account's.
	for _, bad := range []string{"not-a-model", "stopped-u99-svc"} {
		_, badEnv := app.request(http.MethodPost, "/api/chat/tasks", map[string]any{
			"prompt": "hi",
			"model":  bad,
		})
		if badEnv.Success || badEnv.Code != "MODEL_NOT_AVAILABLE" {
			t.Fatalf("model %q: %+v", bad, badEnv)
		}
	}
	_, missingEnv := app.request(http.MethodPost, "/api/chat/tasks", map[string]any{"prompt": "hi"})
	if missingEnv.Success || missingEnv.Code != "INVALID_REQUEST" {
		t.Fatalf("missing model: %+v", missingEnv)
	}

	// Polling and artifact download use the same identity.
	_, taskEnv := app.request(http.MethodGet, "/api/chat/tasks/task-1", nil)
	app.mustSuccess(taskEnv, "alice poll")
	if !bytes.Contains(taskEnv.Data, []byte(`"reply":"done"`)) {
		t.Fatalf("task = %s", taskEnv.Data)
	}
	if !bytes.Contains(taskEnv.Data, []byte(`"pendingQuestions":[{"callId":"call-1"`)) {
		t.Fatalf("task lost pendingQuestions: %s", taskEnv.Data)
	}
	_, answerEnv := app.request(http.MethodPost, "/api/chat/tasks/task-1/questions/call-1/answer", map[string]any{
		"callId":  "call-1",
		"answers": []map[string]any{{"id": "q1", "selected": []string{"技术"}}},
	})
	app.mustSuccess(answerEnv, "alice answer question")
	fake.mu.Lock()
	answerCall, answerBody := fake.answerCall, fake.answerBody
	fake.mu.Unlock()
	if answerCall != "call-1" || !strings.Contains(answerBody, `"selected":["技术"]`) {
		t.Fatalf("answer forward = %q %s", answerCall, answerBody)
	}

	// The route callId is authoritative: a mismatched body is rejected, and
	// the body field is optional for clients that only send answers.
	fake.mu.Lock()
	fake.answerCall, fake.answerBody = "", ""
	fake.mu.Unlock()
	_, mismatchEnv := app.request(http.MethodPost, "/api/chat/tasks/task-1/questions/call-1/answer", map[string]any{
		"callId":  "call-2",
		"answers": []map[string]any{{"id": "q1", "selected": []string{"技术"}}},
	})
	if mismatchEnv.Success || mismatchEnv.Code != "INVALID_REQUEST" {
		t.Fatalf("mismatched callId: %+v", mismatchEnv)
	}
	_, routeOnlyEnv := app.request(http.MethodPost, "/api/chat/tasks/task-1/questions/call-1/answer", map[string]any{
		"answers": []map[string]any{{"id": "q1", "selected": []string{"技术"}}},
	})
	app.mustSuccess(routeOnlyEnv, "answer without body callId")
	fake.mu.Lock()
	answerCall, answerBody = fake.answerCall, fake.answerBody
	fake.mu.Unlock()
	if answerCall != "call-1" || strings.Contains(answerBody, `"callId"`) || !strings.Contains(answerBody, `"selected":["技术"]`) {
		t.Fatalf("route-only answer forward = %q %s", answerCall, answerBody)
	}
	resp, err := app.client.Get(app.server.URL + app.apiPath("/api/chat/tasks/task-1/files/report.pdf"))
	if err != nil {
		t.Fatalf("artifact: %v", err)
	}
	artifactBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(artifactBody) != "pdf-bytes" {
		t.Fatalf("artifact status=%d body=%q", resp.StatusCode, artifactBody)
	}
	if resp.Header.Get("Content-Disposition") == "" {
		t.Fatal("artifact response lost the download filename")
	}

	// Cancel reaches the runtime.
	_, cancelEnv := app.request(http.MethodDelete, "/api/chat/tasks/task-1", nil)
	app.mustSuccess(cancelEnv, "alice cancel")
	if _, _, _, _, _, _, canceled := fake.snapshot(); !canceled {
		t.Fatal("cancel did not reach dsh")
	}

	// Bob cannot attach Alice's file, use her model, or read her task.
	app.registerOrFail("bob", "bob@example.com", "Password1abc")
	if _, env := app.login("bob", "Password1abc"); !env.Success {
		t.Fatalf("login bob: %+v", env)
	}
	_, bobSelfEnv := app.self()
	bobID := decodeUser(t, bobSelfEnv).ID
	const bobService = "qwen3-27b-u2-svc"
	seedInference(t, bobID, bobService, "qwen3-27b", model.WorkspaceRunning)

	_, bobStatusEnv := app.request(http.MethodGet, "/api/chat/status", nil)
	app.mustSuccess(bobStatusEnv, "bob status")
	var bobStatus struct {
		Models []struct {
			ID string `json:"id"`
		} `json:"models"`
	}
	if err := json.Unmarshal(bobStatusEnv.Data, &bobStatus); err != nil {
		t.Fatalf("decode bob status: %v", err)
	}
	if len(bobStatus.Models) != 1 || bobStatus.Models[0].ID != bobService {
		t.Fatalf("bob models = %+v", bobStatus.Models)
	}

	_, stolenEnv := app.request(http.MethodPost, "/api/chat/tasks", map[string]any{
		"prompt":      "steal",
		"sessionId":   "api-chat-session-bob",
		"newSession":  true,
		"model":       aliceService,
		"attachments": []map[string]any{{"path": uploaded.Attachment.Path}},
	})
	if stolenEnv.Success || stolenEnv.Code != "INVALID_ATTACHMENT" {
		t.Fatalf("bob attaching alice's file: %+v", stolenEnv)
	}
	if user, _, _, _, _, _, _ := fake.snapshot(); user != jsonNumber(aliceID) {
		t.Fatalf("a rejected submit must not forward a bad identity: %q", user)
	}

	_, bobUploadEnv := app.uploadAtWithSession("/api/chat/uploads", "notes.txt", "hi", "", "api-chat-session-bob")
	app.mustSuccess(bobUploadEnv, "bob upload")
	_, bobSubmitEnv := app.request(http.MethodPost, "/api/chat/tasks", map[string]any{
		"prompt":     "hello",
		"sessionId":  "api-chat-session-bob",
		"newSession": true,
		"model":      bobService,
	})
	app.mustSuccess(bobSubmitEnv, "bob submit")
	user, _, _, _, modelName, provider, _ = fake.snapshot()
	if user != jsonNumber(bobID) || modelName != bobService || provider != "mr-"+bobService {
		t.Fatalf("bob submit forwarded user/model/provider = %q/%q/%q", user, modelName, provider)
	}

	// The runtime catalog endpoint is for the dsh container: shared key only,
	// and it lists every running service, not one user's.
	if resp, env := app.request(http.MethodGet, "/api/chat/runtime/models", nil); resp.StatusCode != http.StatusUnauthorized || env.Success {
		t.Fatalf("catalog without a key: %d %+v", resp.StatusCode, env)
	}
	resp, env = app.request(http.MethodGet, "/api/chat/runtime/models", nil, func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer wrong")
	})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("catalog with a wrong key: %d", resp.StatusCode)
	}
	_, catalogEnv := app.request(http.MethodGet, "/api/chat/runtime/models", nil, func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer secret")
	})
	app.mustSuccess(catalogEnv, "catalog")
	var catalog struct {
		Models []struct {
			ID string `json:"id"`
		} `json:"models"`
	}
	if err := json.Unmarshal(catalogEnv.Data, &catalog); err != nil {
		t.Fatalf("decode catalog: %v", err)
	}
	if len(catalog.Models) != 2 {
		t.Fatalf("catalog = %+v", catalog.Models)
	}
	for _, entry := range catalog.Models {
		if entry.ID == "stopped-u99-svc" {
			t.Fatalf("catalog must not include stopped services: %+v", catalog.Models)
		}
	}
}

func TestChatSubmitRecoversExpiredSessionOnServer(t *testing.T) {
	fake := &dshFake{}
	app := newChatTestApp(t, fake)
	app.registerOrFail("dave", "dave@example.com", "Password1abc")
	if _, env := app.login("dave", "Password1abc"); !env.Success {
		t.Fatalf("login dave: %+v", env)
	}
	_, selfEnv := app.self()
	userID := decodeUser(t, selfEnv).ID
	seedInference(t, userID, "dave-u3-svc", "dave-model", model.WorkspaceRunning)

	const expiredSession = "sess-missing"
	_, uploadEnv := app.uploadAtWithSession("/api/chat/uploads", "notes.txt", "hi", "", expiredSession)
	app.mustSuccess(uploadEnv, "upload under expired session")
	var uploaded struct {
		Attachment service.DshAttachment `json:"attachment"`
	}
	if err := json.Unmarshal(uploadEnv.Data, &uploaded); err != nil {
		t.Fatalf("decode upload: %v", err)
	}

	_, env := app.request(http.MethodPost, "/api/chat/tasks", map[string]any{
		"prompt":         "continue",
		"recoveryPrompt": "[Previous conversation]\nUser: earlier\n[End previous conversation]\n\ncontinue",
		"model":          "dave-u3-svc",
		"sessionId":      expiredSession,
		"attachments":    []map[string]any{{"name": "notes.txt", "path": uploaded.Attachment.Path}},
	})
	app.mustSuccess(env, "server-side expired session recovery")
	_, recoveredPrompt, recoveredSession, _, _, _, _ := fake.snapshot()
	if recoveredSession == "" || recoveredSession == expiredSession {
		t.Fatalf("recovery did not use a fresh session id: %q", recoveredSession)
	}
	if _, recoveredNew := fake.sessionPayload(); !recoveredNew {
		t.Fatal("recovery retry must use newSession")
	}
	if !strings.Contains(recoveredPrompt, "[Previous conversation]") ||
		!strings.Contains(recoveredPrompt, "/"+recoveredSession+"/") {
		t.Fatalf("recovered prompt did not carry recap and transferred attachment: %q", recoveredPrompt)
	}

	// Without a session id the same prompt starts a fresh session.
	_, fresh := app.request(http.MethodPost, "/api/chat/tasks", map[string]any{
		"prompt": "start over",
		"model":  "dave-u3-svc",
	})
	app.mustSuccess(fresh, "fresh submit")
}

func TestChatUploadRejectsWrongContentType(t *testing.T) {
	app := newChatTestApp(t, &dshFake{})
	app.registerOrFail("carol", "carol@example.com", "Password1abc")
	if _, env := app.login("carol", "Password1abc"); !env.Success {
		t.Fatalf("login carol: %+v", env)
	}
	resp, env := app.request(http.MethodPost, "/api/chat/uploads", map[string]any{"file": "x"})
	app.mustCode(resp, env, http.StatusUnsupportedMediaType, "INVALID_REQUEST", "JSON body on the upload route")
}

func TestChatExternalModels(t *testing.T) {
	fake := &dshFake{}
	var modelsPath string
	app := newChatTestAppWith(t, fake, func(cfg *config.Config) {
		cfg.DshExternalProviderPrefix = "mr-ext-"
		cfg.DshExternalModelsFile = filepath.Join(t.TempDir(), "models.json")
		modelsPath = cfg.DshExternalModelsFile
	})
	body := `{"models":[{"id":"deepseek-chat","name":"DeepSeek Chat","model":"deepseek-chat-v3",
		"baseURL":"https://api.deepseek.com/v1","apiKey":"sk-ext","contextWindow":65536,"maxTokens":4096}]}`
	if err := os.WriteFile(modelsPath, []byte(body), 0o600); err != nil {
		t.Fatalf("write external models: %v", err)
	}

	app.registerOrFail("alice", "alice@example.com", "Password1abc")
	if _, env := app.login("alice", "Password1abc"); !env.Success {
		t.Fatalf("login alice: %+v", env)
	}
	_, selfEnv := app.self()
	const serviceName = "alice-u1-svc"
	seedInference(t, decodeUser(t, selfEnv).ID, serviceName, "alice-model", model.WorkspaceRunning)

	// The picker lists configured external models first, then the caller's own
	// running deployments, and defaults to the external one.
	_, statusEnv := app.request(http.MethodGet, "/api/chat/status", nil)
	app.mustSuccess(statusEnv, "status")
	var status struct {
		Models []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"models"`
		DefaultModel string `json:"default_model"`
	}
	if err := json.Unmarshal(statusEnv.Data, &status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if len(status.Models) != 2 {
		t.Fatalf("status models = %+v", status.Models)
	}
	if status.Models[0].ID != "deepseek-chat" || status.Models[0].Name != "DeepSeek Chat" {
		t.Fatalf("external model must come first: %+v", status.Models)
	}
	if status.Models[1].ID != serviceName {
		t.Fatalf("workspace model missing: %+v", status.Models)
	}
	if status.DefaultModel != "deepseek-chat" {
		t.Fatalf("default model = %q", status.DefaultModel)
	}
	// A browser must never receive the external API key.
	if strings.Contains(string(statusEnv.Data), "sk-ext") {
		t.Fatal("status leaked the external API key")
	}

	// Submitting the external selection sends its provider and upstream model
	// id, not the deployed-service form.
	_, submitEnv := app.request(http.MethodPost, "/api/chat/tasks", map[string]any{
		"prompt": "hello",
		"model":  "deepseek-chat",
	})
	app.mustSuccess(submitEnv, "external submit")
	_, _, _, _, modelName, provider, _ := fake.snapshot()
	if modelName != "deepseek-chat-v3" || provider != "mr-ext-deepseek-chat" {
		t.Fatalf("external submit forwarded model/provider = %q/%q", modelName, provider)
	}

	// The runtime catalog carries the endpoint and key for the dsh container.
	_, catalogEnv := app.request(http.MethodGet, "/api/chat/runtime/models", nil, func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer secret")
	})
	app.mustSuccess(catalogEnv, "catalog")
	var catalog struct {
		Models []struct {
			ID            string `json:"id"`
			Provider      string `json:"provider"`
			Model         string `json:"model"`
			BaseURL       string `json:"baseURL"`
			APIKey        string `json:"apiKey"`
			ContextWindow int    `json:"contextWindow"`
			MaxTokens     int    `json:"maxTokens"`
		} `json:"models"`
	}
	if err := json.Unmarshal(catalogEnv.Data, &catalog); err != nil {
		t.Fatalf("decode catalog: %v", err)
	}
	if len(catalog.Models) != 2 {
		t.Fatalf("catalog = %+v", catalog.Models)
	}
	external := catalog.Models[0]
	if external.ID != "deepseek-chat" || external.Provider != "mr-ext-deepseek-chat" ||
		external.Model != "deepseek-chat-v3" || external.BaseURL != "https://api.deepseek.com/v1" ||
		external.APIKey != "sk-ext" || external.ContextWindow != 65536 || external.MaxTokens != 4096 {
		t.Fatalf("external catalog entry = %+v", external)
	}
	if catalog.Models[1].ID != serviceName || catalog.Models[1].BaseURL != "" {
		t.Fatalf("workspace catalog entry = %+v", catalog.Models[1])
	}

	// Unknown ids are still rejected before they reach dsh.
	resp, rejected := app.request(http.MethodPost, "/api/chat/tasks", map[string]any{
		"prompt": "hello",
		"model":  "not-a-model",
	})
	app.mustCode(resp, rejected, http.StatusOK, "MODEL_NOT_AVAILABLE", "unknown model")
}

func jsonNumber(id int64) string {
	raw, _ := json.Marshal(id)
	return string(raw)
}

func newScienceTestApp(t *testing.T, fake *dshFake) *testApp {
	t.Helper()
	server := httptest.NewServer(fake.handler())
	t.Cleanup(server.Close)
	modelsPath := filepath.Join(t.TempDir(), "models.json")
	if err := os.WriteFile(modelsPath, []byte(`{"models":[{"id":"cuberouter-chat","name":"CubeRouter Chat","model":"deepseek-v4.1-flash","baseURL":"https://cuberouter.cn/v1","apiKey":"sk-cube"}]}`), 0o600); err != nil {
		t.Fatalf("write science external models: %v", err)
	}
	return newTestApp(t, func(cfg *config.Config) {
		cfg.DshEnabled = true
		cfg.DshBaseURL = server.URL
		cfg.DshUploadRoot = filepath.Join(t.TempDir(), "chat")
		cfg.DshUploadMount = "/data/uploads"
		cfg.DshUploadMaxBytes = 1 << 20
		cfg.DshUploadMaxFiles = 5
		cfg.DshExternalModelsFile = modelsPath
		cfg.DshExternalProviderPrefix = "mr-ext-"
		cfg.ScienceEnabled = true
		cfg.ScienceBaseURL = server.URL
		cfg.ScienceDefaultPreset = "science"
		cfg.ScienceMaxPromptChars = 10000
		cfg.DshAPIKey = "secret"
		cfg.DshProviderPrefix = "mr-"
		cfg.ScienceUploadRoot = filepath.Join(t.TempDir(), "science")
		cfg.ScienceUploadMount = "/data/uploads"
		cfg.ScienceUploadMaxBytes = 1 << 20
		cfg.ScienceUploadMaxFiles = 5
	})
}

func TestScienceFlowUsesIndependentRuntimeAndUploads(t *testing.T) {
	fake := &dshFake{}
	app := newScienceTestApp(t, fake)
	app.registerOrFail("alice", "alice@example.com", "Password1abc")
	if _, env := app.login("alice", "Password1abc"); !env.Success {
		t.Fatalf("login alice: %+v", env)
	}
	_, selfEnv := app.self()
	const serviceName = "alice-science-svc"
	seedInference(t, decodeUser(t, selfEnv).ID, serviceName, "science-model", model.WorkspaceRunning)

	_, statusEnv := app.request(http.MethodGet, "/api/science/status", nil)
	app.mustSuccess(statusEnv, "science status")
	var status struct {
		Enabled       bool   `json:"enabled"`
		DefaultPreset string `json:"default_preset"`
		DefaultModel  string `json:"default_model"`
		Models        []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"models"`
		Uploads struct {
			Enabled bool     `json:"enabled"`
			Accept  []string `json:"accept"`
		} `json:"uploads"`
	}
	if err := json.Unmarshal(statusEnv.Data, &status); err != nil {
		t.Fatalf("decode science status: %v", err)
	}
	if !status.Enabled || status.DefaultPreset != "science" || !status.Uploads.Enabled {
		t.Fatalf("science status = %+v", status)
	}
	if len(status.Models) != 1 || status.Models[0].ID != "cuberouter-chat" ||
		status.Models[0].Name != "CubeRouter Chat" || status.DefaultModel != "cuberouter-chat" {
		t.Fatalf("science models must contain only CubeRouter external models: %+v", status)
	}
	acceptsFastq := false
	for _, extension := range status.Uploads.Accept {
		if extension == ".fastq" {
			acceptsFastq = true
			break
		}
	}
	if !acceptsFastq {
		t.Fatalf("science accept list is missing .fastq: %v", status.Uploads.Accept)
	}

	const scienceSession = "api-science-session-1"
	_, uploadEnv := app.uploadAtWithSession("/api/science/uploads", "reads.fastq", "@read\nACGT\n+\nIIII\n", "study/sub/reads.fastq", scienceSession)
	app.mustSuccess(uploadEnv, "science folder upload")
	var uploaded struct {
		Attachment service.DshAttachment `json:"attachment"`
	}
	if err := json.Unmarshal(uploadEnv.Data, &uploaded); err != nil {
		t.Fatalf("decode science upload: %v", err)
	}
	if uploaded.Attachment.Size == 0 || uploaded.Attachment.Name != "study/sub/reads.fastq" ||
		!strings.Contains(uploaded.Attachment.Path, "/"+scienceSession+"/study/sub/") {
		t.Fatalf("science folder attachment = %+v", uploaded.Attachment)
	}
	if _, missingSession := app.uploadAtWithPath("/api/science/uploads", "reads.fastq", "@read\nACGT\n", ""); missingSession.Success || missingSession.Code != "INVALID_REQUEST" {
		t.Fatalf("science upload must require sessionId: %+v", missingSession)
	}
	if _, chatUploadEnv := app.uploadAtWithSession("/api/chat/uploads", "chat.fastq", "@read\nACGT\n", "", "api-chat-session-check"); chatUploadEnv.Success || chatUploadEnv.Code != "INVALID_ATTACHMENT" {
		t.Fatalf("chat upload should keep its own allowlist: %+v", chatUploadEnv)
	}
	if _, chatFolderEnv := app.uploadAtWithSession("/api/chat/uploads", "notes.txt", "hi", "folder/notes.txt", "api-chat-session-check"); chatFolderEnv.Success || chatFolderEnv.Code != "INVALID_ATTACHMENT" {
		t.Fatalf("chat upload should reject folder paths: %+v", chatFolderEnv)
	}

	// MedRouter deployments are not selectable from the Science page.
	rejectedHTTP, rejectedEnv := app.request(http.MethodPost, "/api/science/tasks", map[string]any{
		"prompt": "compare the reads",
		"model":  serviceName,
	})
	app.mustCode(rejectedHTTP, rejectedEnv, http.StatusOK, "MODEL_NOT_AVAILABLE", "service model on science")

	_, submitEnv := app.request(http.MethodPost, "/api/science/tasks", map[string]any{
		"prompt":      "compare the reads",
		"sessionId":   scienceSession,
		"newSession":  true,
		"preset":      "chat",
		"model":       "cuberouter-chat",
		"attachments": []map[string]any{{"name": uploaded.Attachment.Name, "path": uploaded.Attachment.Path}},
	})
	app.mustSuccess(submitEnv, "science submit")
	user, prompt, _, preset, modelName, provider, _ := fake.snapshot()
	if user != jsonNumber(decodeUser(t, selfEnv).ID) || preset != "science" {
		t.Fatalf("science submit forwarded user/preset = %q/%q", user, preset)
	}
	if modelName != "deepseek-v4.1-flash" || provider != "mr-ext-cuberouter-chat" {
		t.Fatalf("science model/provider = %q/%q", modelName, provider)
	}
	if !strings.Contains(prompt, "[Uploaded files]") || !strings.Contains(prompt, uploaded.Attachment.Path) {
		t.Fatalf("science prompt = %q", prompt)
	}
	if sys := fake.system(); !strings.Contains(sys, "quarto render") || !strings.Contains(sys, "reports/_site/index.html") {
		t.Fatalf("science system prompt = %q", sys)
	}
	if fakeSession, fakeNew := fake.sessionPayload(); fakeSession != scienceSession || !fakeNew {
		t.Fatalf("science submit forwarded sessionId/newSession = %q/%v", fakeSession, fakeNew)
	}

	_, answerEnv := app.request(http.MethodPost, "/api/science/tasks/task-1/questions/call-1/answer", map[string]any{
		"answers": []map[string]any{{"id": "q1", "selected": []string{"继续"}}},
	})
	app.mustSuccess(answerEnv, "science answer")

	resp, err := app.client.Get(app.server.URL + app.apiPath("/api/science/tasks/task-1/files/report.pdf"))
	if err != nil {
		t.Fatalf("science artifact download: %v", err)
	}
	defer resp.Body.Close()
	artifactBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(artifactBody) != "pdf-bytes" {
		t.Fatalf("science artifact: %d %s", resp.StatusCode, artifactBody)
	}

	_, catalogEnv := app.request(http.MethodGet, "/api/science/runtime/models", nil, func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer secret")
	})
	app.mustSuccess(catalogEnv, "science runtime catalog")
	var catalog struct {
		Models []struct {
			ID       string `json:"id"`
			Provider string `json:"provider"`
			Model    string `json:"model"`
			BaseURL  string `json:"baseURL"`
		} `json:"models"`
	}
	if err := json.Unmarshal(catalogEnv.Data, &catalog); err != nil {
		t.Fatalf("decode science catalog: %v", err)
	}
	if len(catalog.Models) != 1 || catalog.Models[0].ID != "cuberouter-chat" ||
		catalog.Models[0].Provider != "mr-ext-cuberouter-chat" ||
		catalog.Models[0].Model != "deepseek-v4.1-flash" ||
		catalog.Models[0].BaseURL != "https://cuberouter.cn/v1" {
		t.Fatalf("science runtime catalog must only contain external models: %+v", catalog.Models)
	}
}
