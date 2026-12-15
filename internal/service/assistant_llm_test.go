package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/suanova/medrouter/internal/config"
)

func writeAssistantModels(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "models.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write models: %v", err)
	}
	return path
}

func TestResolveAssistantLLMPrefersExplicitPair(t *testing.T) {
	cfg := &config.Config{
		AssistantBaseURL:      "https://api.example.com/v1/",
		AssistantModel:        "small-model",
		AssistantAPIKey:       "sk-explicit",
		DshLLMBaseURL:         "http://gateway/v1",
		DshExternalModelsFile: writeAssistantModels(t, `[{"id":"other","baseURL":"https://other/v1"}]`),
	}

	got := ResolveAssistantLLM(cfg)
	if got.Source != "explicit" {
		t.Fatalf("source = %q, want explicit", got.Source)
	}
	if got.BaseURL != "https://api.example.com/v1" || got.Model != "small-model" || got.APIKey != "sk-explicit" {
		t.Fatalf("unexpected route: %+v", got)
	}
}

// The catalog entry carries its own base URL and key, so reusing it is the
// zero-configuration path: nothing else has to be set.
func TestResolveAssistantLLMReusesExternalCatalog(t *testing.T) {
	cfg := &config.Config{
		DshLLMBaseURL: "http://gateway/v1",
		DshExternalModelsFile: writeAssistantModels(t, `[
			{"id":"deepseek","model":"deepseek-chat","baseURL":"https://api.deepseek.com/v1","apiKey":"sk-catalog"}
		]`),
	}

	got := ResolveAssistantLLM(cfg)
	if got.Source != "external" {
		t.Fatalf("source = %q, want external", got.Source)
	}
	if got.BaseURL != "https://api.deepseek.com/v1" {
		t.Fatalf("baseURL = %q", got.BaseURL)
	}
	// The upstream model id wins over the catalog id.
	if got.Model != "deepseek-chat" {
		t.Fatalf("model = %q", got.Model)
	}
	if got.APIKey != "sk-catalog" {
		t.Fatalf("apiKey = %q", got.APIKey)
	}
}

func TestResolveAssistantLLMUsesGatewayWithExplicitModel(t *testing.T) {
	cfg := &config.Config{
		AssistantModel:  "qwen2.5-7b-instruct",
		AssistantAPIKey: "sk-gateway",
		DshLLMBaseURL:   "http://cubestack-ai-private.envoy-gateway-system.svc.cluster.local/v1/",
	}

	got := ResolveAssistantLLM(cfg)
	if got.Source != "gateway" {
		t.Fatalf("source = %q, want gateway", got.Source)
	}
	if got.BaseURL != "http://cubestack-ai-private.envoy-gateway-system.svc.cluster.local/v1" {
		t.Fatalf("baseURL = %q", got.BaseURL)
	}
	if got.Model != "qwen2.5-7b-instruct" || got.APIKey != "sk-gateway" {
		t.Fatalf("unexpected route: %+v", got)
	}
}

// A gateway with no model name must not guess: deployed inference services
// belong to one account, so borrowing one would be arbitrary and fragile.
func TestResolveAssistantLLMStaysGuidelesslyOnGateway(t *testing.T) {
	cfg := &config.Config{DshLLMBaseURL: "http://gateway/v1"}

	got := ResolveAssistantLLM(cfg)
	if got.Source != "none" || got.BaseURL != "" || got.Model != "" {
		t.Fatalf("expected no model route, got %+v", got)
	}
}

func TestResolveAssistantLLMSurvivesUnreadableCatalog(t *testing.T) {
	cfg := &config.Config{
		DshExternalModelsFile: filepath.Join(t.TempDir(), "missing.json"),
		AssistantModel:        "qwen2.5-7b-instruct",
		DshLLMBaseURL:         "http://gateway/v1",
	}

	got := ResolveAssistantLLM(cfg)
	if got.Source != "gateway" || got.Model != "qwen2.5-7b-instruct" {
		t.Fatalf("a broken catalog must not disable the gateway route: %+v", got)
	}
}
