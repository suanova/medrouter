package service

import (
	"context"
	"testing"
	"time"

	"github.com/suanova/medrouter/internal/config"
	"github.com/suanova/medrouter/internal/kube"
)

func TestModelCatalogVisibilityFiltering(t *testing.T) {
	now := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	base := time.Date(2026, 12, 1, 7, 0, 0, 0, time.UTC)
	public := testModelVersion("pub-v1", "public-model", "v1", "qwen2", "bf16", base, map[string]string{
		annotationDisplayName: "Public",
		annotationOwnerID:     "7",
	})
	private := testModelVersion("priv-v1", "private-7-secret", "v1", "qwen2", "bf16", base, map[string]string{
		annotationDisplayName: "Secret",
		annotationOwnerID:     "7",
		annotationVisibility:  VisibilityPrivate,
	})
	source := &fakeSource{mvs: []kube.ModelVersion{public, private}}
	catalog := newTestCatalog(source, &now)

	publicList := catalog.List(context.Background())
	if publicList.Total != 1 || publicList.Models[0].Model != "public-model" {
		t.Fatalf("public list = %#v", publicList.Models)
	}
	mine := catalog.ListFor(context.Background(), 7, true)
	if mine.Total != 2 {
		t.Fatalf("mine total = %d, want 2: %#v", mine.Total, mine.Models)
	}
	otherMine := catalog.ListFor(context.Background(), 8, true)
	if otherMine.Total != 0 {
		t.Fatalf("other mine total = %d, want 0", otherMine.Total)
	}

	if _, ok := catalog.DetailFor(context.Background(), "private-7-secret", 7); !ok {
		t.Fatal("owner must be able to read the private model detail")
	}
	if _, ok := catalog.DetailFor(context.Background(), "private-7-secret", 8); ok {
		t.Fatal("another user must not read the private model detail")
	}
	if _, ok := catalog.Detail(context.Background(), "private-7-secret"); ok {
		t.Fatal("anonymous detail must not expose the private model")
	}
	if !catalog.CanAccessVersion(context.Background(), "private-7-secret", "priv-v1", 7) {
		t.Fatal("owner must be able to browse private model files")
	}
	if catalog.CanAccessVersion(context.Background(), "private-7-secret", "priv-v1", 8) {
		t.Fatal("another user must not browse private model files")
	}
	if !catalog.CanAccessVersion(context.Background(), "public-model", "pub-v1", 0) {
		t.Fatal("public model files should be readable anonymously")
	}
}

func TestDatasetCatalogVisibilityFiltering(t *testing.T) {
	now := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	base := time.Date(2026, 12, 1, 7, 0, 0, 0, time.UTC)
	public := testDataset("pub-ds-v1", "public-ds", "v1", "Parquet", base, map[string]string{
		annotationDisplayName: "Public DS",
		annotationOwnerID:     "7",
	})
	private := testDataset("priv-ds-v1", "private-7-secret-ds", "v1", "Parquet", base, map[string]string{
		annotationDisplayName: "Secret DS",
		annotationOwnerID:     "7",
		annotationVisibility:  VisibilityPrivate,
	})
	source := &fakeSource{datasets: []kube.Dataset{public, private}}
	cfg := &config.Config{DatasetLibraryCacheTTL: 30 * time.Second, DatasetLibraryTimeout: 2 * time.Second}
	catalog := NewDatasetCatalog(cfg, source)
	catalog.now = func() time.Time { return now }

	publicList := catalog.List(context.Background())
	if publicList.Total != 1 || publicList.Datasets[0].Dataset != "public-ds" {
		t.Fatalf("public dataset list = %#v", publicList.Datasets)
	}
	if mine := catalog.ListFor(context.Background(), 7, true); mine.Total != 2 {
		t.Fatalf("mine dataset total = %d, want 2", mine.Total)
	}
	if other := catalog.ListFor(context.Background(), 8, true); other.Total != 0 {
		t.Fatalf("other mine dataset total = %d, want 0", other.Total)
	}
	if _, ok := catalog.DetailFor(context.Background(), "private-7-secret-ds", 7); !ok {
		t.Fatal("owner must be able to read the private dataset detail")
	}
	if _, ok := catalog.DetailFor(context.Background(), "private-7-secret-ds", 8); ok {
		t.Fatal("another user must not read the private dataset detail")
	}
	if !catalog.CanAccessVersion(context.Background(), "private-7-secret-ds", "priv-ds-v1", 7) {
		t.Fatal("owner must be able to browse private dataset files")
	}
	if catalog.CanAccessVersion(context.Background(), "private-7-secret-ds", "priv-ds-v1", 8) {
		t.Fatal("another user must not browse private dataset files")
	}
}
