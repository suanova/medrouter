package service

import (
	"context"
	"errors"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/suanova/medrouter/internal/config"
	"github.com/suanova/medrouter/internal/model"
)

func TestChatCapableEngine(t *testing.T) {
	cases := map[string]bool{
		"vllm":                       true,
		"sglang":                     true,
		"vLLM":                       true,
		" SGLang ":                   true,
		"custom":                     false,
		"triton":                     false,
		"":                           true, // unknown engine: keep it visible
		"some-new-openai-compatible": false,
	}
	for engine, want := range cases {
		if got := ChatCapableEngine(engine); got != want {
			t.Errorf("ChatCapableEngine(%q) = %v, want %v", engine, got, want)
		}
	}
}

func TestAgentModelEngineFromMatchedImage(t *testing.T) {
	cases := []struct {
		name    string
		matched string
		want    string
	}{
		{"vllm", `{"image":"vllm 0.27.0-maca.ai3.8.2.302","profile":"p"}`, "vllm"},
		{"sglang", `{"image":"sglang 0.5.14","profile":"p"}`, "sglang"},
		{"custom", `{"image":"custom 0.1.0"}`, "custom"},
		{"empty", ``, ""},
		{"no image", `{"profile":"p"}`, ""},
		{"bad json", `{`, ""},
	}
	for _, tc := range cases {
		if got := agentModelEngine(model.Workspace{Matched: tc.matched}); got != tc.want {
			t.Errorf("%s: agentModelEngine = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func useWorkspaceTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:dsh-models?mode=memory&cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	if err := db.AutoMigrate(&model.Workspace{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	previous := model.DB
	model.DB = db
	t.Cleanup(func() {
		model.DB = previous
		sqlDB, err := db.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func seedWorkspace(t *testing.T, db *gorm.DB, name, image string) {
	t.Helper()
	row := model.Workspace{
		OwnerID: 7,
		Kind:    WorkspaceInference,
		Name:    name,
		Phase:   model.WorkspaceRunning,
		Matched: `{"image":"` + image + `","profile":"p"}`,
	}
	if err := db.Create(&row).Error; err != nil {
		t.Fatalf("seed %s: %v", name, err)
	}
}

func TestListChatAgentModelsHidesNonChatDeployments(t *testing.T) {
	db := useWorkspaceTestDB(t)
	seedWorkspace(t, db, "huatuogpt-o1-7b-u3-svc", "vllm 0.27.0")
	seedWorkspace(t, db, "biomistral-7b-u3-svc", "sglang 0.5.14")
	seedWorkspace(t, db, "openmed-ner-u3-svc", "custom 0.1.0")
	seedWorkspace(t, db, "medsam-u3-svc", "custom 0.1.0")

	models, err := ListChatAgentModels(7, "")
	if err != nil {
		t.Fatalf("ListChatAgentModels: %v", err)
	}
	names := make(map[string]bool, len(models))
	for _, entry := range models {
		names[entry.ID] = true
	}
	if !names["huatuogpt-o1-7b-u3-svc"] || !names["biomistral-7b-u3-svc"] {
		t.Fatalf("chat engines missing from picker: %+v", models)
	}
	if names["openmed-ner-u3-svc"] || names["medsam-u3-svc"] {
		t.Fatalf("non-chat deployments must be hidden: %+v", models)
	}
}

func TestRunningAgentModelChatCapable(t *testing.T) {
	db := useWorkspaceTestDB(t)
	seedWorkspace(t, db, "custom-svc", "custom 0.1.0")
	seedWorkspace(t, db, "vllm-svc", "vllm 0.27.0")

	for _, tc := range []struct {
		name       string
		wantFound  bool
		wantChatOK bool
	}{
		{"custom-svc", true, false},
		{"vllm-svc", true, true},
		{"external-model", false, false},
	} {
		found, capable, err := RunningAgentModelChatCapable(7, tc.name)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if found != tc.wantFound || capable != tc.wantChatOK {
			t.Errorf("%s: found=%v capable=%v, want found=%v capable=%v",
				tc.name, found, capable, tc.wantFound, tc.wantChatOK)
		}
	}
}

type fakeCatalogAnnotator struct {
	*fakeNotebooks
	annotations map[string]string
	fail        map[string]error
}

func (f *fakeCatalogAnnotator) SetDeploymentPodAnnotation(_ context.Context, namespace, name, key, value string) error {
	keyPath := namespace + "/" + name
	if err := f.fail[keyPath]; err != nil {
		return err
	}
	if f.annotations[keyPath] != value {
		f.annotations[keyPath] = value
	}
	return nil
}

func TestSyncAgentCatalogHandlesScienceOnlyAndPerTargetFailures(t *testing.T) {
	db := useWorkspaceTestDB(t)
	seedWorkspace(t, db, "model-a", "vllm 0.27.0")
	annotator := &fakeCatalogAnnotator{
		fakeNotebooks: &fakeNotebooks{},
		annotations:   map[string]string{},
		fail:          map[string]error{},
	}
	svc := NewWorkspaceService(&config.Config{}, annotator, nil).
		WithDshCatalog("chat-dsh", "ns").
		WithScienceDshCatalog("science-dsh", "ns")

	// A Science-only configuration must still roll the Science runtime.
	scienceOnly := NewWorkspaceService(&config.Config{}, annotator, nil).
		WithScienceDshCatalog("science-dsh", "ns")
	scienceOnly.syncAgentCatalog(context.Background())
	hashA := annotator.annotations["ns/science-dsh"]
	if hashA == "" {
		t.Fatal("science-only catalog sync did not annotate the science deployment")
	}
	if _, ok := annotator.annotations["ns/chat-dsh"]; ok {
		t.Fatal("science-only sync must not touch chat")
	}

	// Start with both targets at catalog A.
	svc.syncAgentCatalog(context.Background())
	if annotator.annotations["ns/chat-dsh"] != hashA || annotator.annotations["ns/science-dsh"] != hashA {
		t.Fatalf("initial hashes = %+v", annotator.annotations)
	}

	// Catalog B: chat succeeds, science fails. Chat must still update.
	if err := db.Model(&model.Workspace{}).Where("name = ?", "model-a").Update("name", "model-b").Error; err != nil {
		t.Fatalf("rename model: %v", err)
	}
	annotator.fail["ns/science-dsh"] = errors.New("science unavailable")
	svc.syncAgentCatalog(context.Background())
	hashB := annotator.annotations["ns/chat-dsh"]
	if hashB == "" || hashB == hashA {
		t.Fatalf("chat hash = %q, want catalog B", hashB)
	}
	if annotator.annotations["ns/science-dsh"] != hashA {
		t.Fatalf("science hash = %q, want previous A", annotator.annotations["ns/science-dsh"])
	}

	// Roll back to A while science is still failing: chat must be restored.
	if err := db.Model(&model.Workspace{}).Where("name = ?", "model-b").Update("name", "model-a").Error; err != nil {
		t.Fatalf("rollback model: %v", err)
	}
	svc.syncAgentCatalog(context.Background())
	if annotator.annotations["ns/chat-dsh"] != hashA || annotator.annotations["ns/science-dsh"] != hashA {
		t.Fatalf("rollback hashes = %+v, want A for both", annotator.annotations)
	}

	// Catalog B again with chat failing: science must still update, and chat
	// catches up on the next pass after recovery.
	if err := db.Model(&model.Workspace{}).Where("name = ?", "model-a").Update("name", "model-b").Error; err != nil {
		t.Fatalf("rename model: %v", err)
	}
	delete(annotator.fail, "ns/science-dsh")
	annotator.fail["ns/chat-dsh"] = errors.New("chat unavailable")
	svc.syncAgentCatalog(context.Background())
	if annotator.annotations["ns/chat-dsh"] != hashA || annotator.annotations["ns/science-dsh"] != hashB {
		t.Fatalf("partial update hashes = %+v, want chat A / science B", annotator.annotations)
	}
	delete(annotator.fail, "ns/chat-dsh")
	svc.syncAgentCatalog(context.Background())
	if annotator.annotations["ns/chat-dsh"] != hashB || annotator.annotations["ns/science-dsh"] != hashB {
		t.Fatalf("recovered hashes = %+v, want B for both", annotator.annotations)
	}
}
