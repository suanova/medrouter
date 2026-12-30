package service

import (
	"os"
	"path/filepath"
	"testing"
)

func writeExternalModelsFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "models.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write external models: %v", err)
	}
	return path
}

func TestLoadExternalAgentModelsAcceptsObjectAndArray(t *testing.T) {
	objectPath := writeExternalModelsFile(t, `{
		"models": [
			{"id": "deepseek-chat", "name": "DeepSeek Chat", "baseURL": "https://api.deepseek.com/v1/", "apiKey": "sk-1"},
			{"id": "qwen-max", "model": "qwen-max-2025-01-25", "baseURL": "https://dashscope.example.com/v1",
			 "contextWindow": 131072, "maxTokens": 4096}
		]
	}`)
	models, err := LoadExternalAgentModels(objectPath)
	if err != nil {
		t.Fatalf("LoadExternalAgentModels: %v", err)
	}
	if len(models) != 2 {
		t.Fatalf("models = %+v", models)
	}
	first := models[0]
	if first.ID != "deepseek-chat" || first.Name != "DeepSeek Chat" || first.BaseURL != "https://api.deepseek.com/v1" {
		t.Fatalf("first = %+v", first)
	}
	// model defaults to the selection id.
	if first.UpstreamModel() != "deepseek-chat" {
		t.Fatalf("upstream = %q", first.UpstreamModel())
	}
	second := models[1]
	if second.Name != "qwen-max" || second.UpstreamModel() != "qwen-max-2025-01-25" {
		t.Fatalf("second = %+v", second)
	}
	if second.ContextWindow != 131072 || second.MaxTokens != 4096 {
		t.Fatalf("second limits = %+v", second)
	}

	visionPath := writeExternalModelsFile(t, `{"models":[{"id":"vision-chat","baseURL":"https://api.example.com/v1","input":["Text","IMAGE","text"]}]}`)
	visionModels, err := LoadExternalAgentModels(visionPath)
	if err != nil {
		t.Fatalf("vision model: %v", err)
	}
	if len(visionModels) != 1 || len(visionModels[0].Input) != 2 ||
		visionModels[0].Input[0] != "text" || visionModels[0].Input[1] != "image" {
		t.Fatalf("normalized input = %+v", visionModels)
	}
	runtimeVision, err := RuntimeExternalAgentModels(visionPath, "mr-ext-")
	if err != nil {
		t.Fatalf("RuntimeExternalAgentModels vision: %v", err)
	}
	if len(runtimeVision) != 1 || len(runtimeVision[0].Input) != 2 || runtimeVision[0].Input[1] != "image" {
		t.Fatalf("runtime input = %+v", runtimeVision)
	}

	arrayPath := writeExternalModelsFile(t, `[{"id":"gpt-4o","baseURL":"https://api.example.com/v1"}]`)
	arrayModels, err := LoadExternalAgentModels(arrayPath)
	if err != nil {
		t.Fatalf("bare array: %v", err)
	}
	if len(arrayModels) != 1 || arrayModels[0].UpstreamModel() != "gpt-4o" {
		t.Fatalf("bare array models = %+v", arrayModels)
	}
}

func TestLoadExternalAgentModelsRejectsBadEntries(t *testing.T) {
	cases := map[string]string{
		"missing id":       `{"models":[{"baseURL":"https://api.example.com/v1"}]}`,
		"bad id":           `{"models":[{"id":"has space","baseURL":"https://api.example.com/v1"}]}`,
		"duplicate id":     `{"models":[{"id":"a","baseURL":"https://api.example.com/v1"},{"id":"a","baseURL":"https://api.example.com/v1"}]}`,
		"relative baseURL": `{"models":[{"id":"a","baseURL":"api.example.com/v1"}]}`,
		"empty baseURL":    `{"models":[{"id":"a"}]}`,
		"ftp baseURL":      `{"models":[{"id":"a","baseURL":"ftp://api.example.com/v1"}]}`,
		"bad model":        `{"models":[{"id":"a","model":"bad model","baseURL":"https://api.example.com/v1"}]}`,
		"negative window":  `{"models":[{"id":"a","baseURL":"https://api.example.com/v1","contextWindow":-1}]}`,
		"bad input":        `{"models":[{"id":"a","baseURL":"https://api.example.com/v1","input":["audio"]}]}`,
		"not json":         `not-json`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := LoadExternalAgentModels(writeExternalModelsFile(t, body)); err == nil {
				t.Fatal("expected the catalog to be rejected")
			}
		})
	}
}

func TestLoadExternalAgentModelsDisabledAndMissing(t *testing.T) {
	if models, err := LoadExternalAgentModels("  "); err != nil || models != nil {
		t.Fatalf("empty path = %v / %v", models, err)
	}
	if _, err := LoadExternalAgentModels(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Fatal("expected a missing catalog file to be reported")
	}
}

func TestResolveAgentModelRoutePrefersExternal(t *testing.T) {
	path := writeExternalModelsFile(t, `{"models":[{"id":"deepseek-chat","model":"deepseek-chat-v3",
		"baseURL":"https://api.deepseek.com/v1","apiKey":"sk-1"}]}`)

	route, ok, err := ResolveAgentModelRoute(42, path, "mr-ext-", "mr-", "deepseek-chat")
	if err != nil {
		t.Fatalf("ResolveAgentModelRoute: %v", err)
	}
	if !ok || route.Provider != "mr-ext-deepseek-chat" || route.Model != "deepseek-chat-v3" {
		t.Fatalf("route = %+v ok=%v", route, ok)
	}

	if _, ok, err := ResolveAgentModelRoute(42, path, "mr-ext-", "mr-", ""); err != nil || ok {
		t.Fatalf("empty selection = ok=%v err=%v", ok, err)
	}
}

func TestAgentModelCatalogHashTracksExternalChanges(t *testing.T) {
	base := []ExternalAgentModel{{
		ID:      "deepseek-chat",
		Name:    "DeepSeek Chat",
		BaseURL: "https://api.deepseek.com/v1",
		APIKey:  "sk-old",
	}}
	workspaceModels := []AgentModel{{ID: "biomistral-7b-u3-svc", Name: "biomistral-7b"}}

	hash := AgentModelCatalogHash(workspaceModels, base)
	if hash == "" {
		t.Fatal("expected a hash")
	}
	if again := AgentModelCatalogHash(workspaceModels, base); again != hash {
		t.Fatalf("hash is not stable: %q vs %q", hash, again)
	}

	rotated := []ExternalAgentModel{base[0]}
	rotated[0].APIKey = "sk-new"
	if got := AgentModelCatalogHash(workspaceModels, rotated); got == hash {
		t.Fatal("a key rotation must change the hash so dsh rolls")
	}

	removed := AgentModelCatalogHash(workspaceModels, nil)
	if removed == hash {
		t.Fatal("removing external models must change the hash")
	}
}

func TestScienceAgentModelsOnlyUseExternalCatalog(t *testing.T) {
	path := writeExternalModelsFile(t, `{"models":[{"id":"cuberouter-chat","name":"CubeRouter Chat",
		"model":"deepseek-v4.1-flash","baseURL":"https://cuberouter.cn/v1","apiKey":"sk-cube"}]}`)

	picker, err := ListExternalAgentModels(path)
	if err != nil {
		t.Fatalf("ListExternalAgentModels: %v", err)
	}
	if len(picker) != 1 || picker[0].ID != "cuberouter-chat" || picker[0].Name != "CubeRouter Chat" {
		t.Fatalf("picker = %+v", picker)
	}

	runtime, err := RuntimeExternalAgentModels(path, "mr-ext-")
	if err != nil {
		t.Fatalf("RuntimeExternalAgentModels: %v", err)
	}
	if len(runtime) != 1 || runtime[0].Provider != "mr-ext-cuberouter-chat" ||
		runtime[0].Model != "deepseek-v4.1-flash" || runtime[0].BaseURL != "https://cuberouter.cn/v1" {
		t.Fatalf("runtime = %+v", runtime)
	}

	route, ok, err := ResolveExternalAgentModelRoute(path, "mr-ext-", "cuberouter-chat")
	if err != nil || !ok || route.Provider != "mr-ext-cuberouter-chat" || route.Model != "deepseek-v4.1-flash" {
		t.Fatalf("external route = %+v ok=%v err=%v", route, ok, err)
	}
	if _, ok, err := ResolveExternalAgentModelRoute(path, "mr-ext-", "my-medrouter-service"); err != nil || ok {
		t.Fatalf("science must reject MedRouter deployments: ok=%v err=%v", ok, err)
	}
}
