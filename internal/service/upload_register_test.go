package service

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/suanova/medrouter/internal/config"
	"github.com/suanova/medrouter/internal/kube"
)

type fakeRegistrar struct {
	modelExists   bool
	datasetExists bool
	existsErr     error
	createErr     error

	modelName        string
	modelLabels      map[string]string
	modelAnnotations map[string]string
	modelSpec        map[string]any

	datasetName        string
	datasetLabels      map[string]string
	datasetAnnotations map[string]string
	datasetSpec        map[string]any
	overviews          []kube.OverviewConfigMap
	overviewErr        error
	overviewCreateErr  error
	overviewName       string
	overviewLabels     map[string]string
	overviewData       map[string]string
}

func (f *fakeRegistrar) CreateModelVersion(_ context.Context, name string, labels, annotations map[string]string, spec map[string]any) error {
	f.modelName, f.modelLabels, f.modelAnnotations, f.modelSpec = name, labels, annotations, spec
	return f.createErr
}

func (f *fakeRegistrar) ModelVersionExists(context.Context, string) (bool, error) {
	return f.modelExists, f.existsErr
}

func (f *fakeRegistrar) CreateDataset(_ context.Context, name string, labels, annotations map[string]string, spec map[string]any) error {
	f.datasetName, f.datasetLabels, f.datasetAnnotations, f.datasetSpec = name, labels, annotations, spec
	return f.createErr
}

func (f *fakeRegistrar) DatasetExists(context.Context, string) (bool, error) {
	return f.datasetExists, f.existsErr
}

func (f *fakeRegistrar) ListOverviewConfigMaps(context.Context) ([]kube.OverviewConfigMap, error) {
	return f.overviews, f.overviewErr
}

func (f *fakeRegistrar) CreateOverviewConfigMap(_ context.Context, name string, labels map[string]string, data map[string]string) error {
	f.overviewName, f.overviewLabels, f.overviewData = name, labels, data
	return f.overviewCreateErr
}

func registerConfig() *config.Config {
	return &config.Config{S3Bucket: "medrouter"}
}

func TestRegisterPublicModelCreatesModelVersion(t *testing.T) {
	fake := &fakeRegistrar{}
	svc := NewUploadRegistrar(registerConfig(), fake)
	receipt, apiErr := svc.Register(context.Background(), RegisterRequest{
		Kind:         "model",
		Visibility:   "public",
		Name:         "Qwen3-8B/v1.0",
		UserID:       42,
		DisplayName:  "Qwen3 8B",
		Description:  "Uploaded model",
		Publisher:    "MedRouter",
		License:      "Apache-2.0",
		Task:         "chat",
		Tags:         "qwen, chat, qwen",
		Architecture: "qwen3",
		Quantization: "bf16",
	})
	if apiErr != nil {
		t.Fatalf("Register: %v", apiErr)
	}
	if receipt.Kind != "model" || receipt.CatalogName != "Qwen3-8B" || receipt.Version != "v1.0" || receipt.CRName != "model-qwen3-8b-v1-0" {
		t.Fatalf("receipt = %#v", receipt)
	}
	if fake.modelName != "model-qwen3-8b-v1-0" {
		t.Fatalf("cr name = %q", fake.modelName)
	}
	if fake.modelSpec["model"] != "Qwen3-8B" || fake.modelSpec["version"] != "v1.0" ||
		fake.modelSpec["architecture"] != "qwen3" || fake.modelSpec["quantization"] != "bf16" {
		t.Fatalf("spec = %#v", fake.modelSpec)
	}
	storage, _ := fake.modelSpec["storage"].(map[string]any)
	s3Block, _ := storage["s3"].(map[string]any)
	if storage["strategy"] != "S3" || s3Block["uri"] != "s3://medrouter/models/Qwen3-8B/v1.0" {
		t.Fatalf("storage = %#v", fake.modelSpec["storage"])
	}
	wantAnn := map[string]string{
		annotationVisibility:  "public",
		annotationSource:      "upload",
		annotationOwnerID:     "42",
		annotationDisplayName: "Qwen3 8B",
		annotationDescription: "Uploaded model",
		annotationPublisher:   "MedRouter",
		annotationLicense:     "Apache-2.0",
		annotationTask:        "chat",
		annotationTags:        "qwen,chat",
	}
	if !reflect.DeepEqual(fake.modelAnnotations, wantAnn) {
		t.Fatalf("annotations = %#v, want %#v", fake.modelAnnotations, wantAnn)
	}
	if fake.modelLabels["medrouter.io/uploaded"] != "true" {
		t.Fatalf("labels = %#v", fake.modelLabels)
	}
	if fake.overviewName != "overview-model-qwen3-8b-4708c704" || fake.overviewLabels["medrouter.io/overview"] != "true" {
		t.Fatalf("overview = %q %#v", fake.overviewName, fake.overviewLabels)
	}
	if body := fake.overviewData[kube.OverviewOverviewKey]; !strings.Contains(body, "model: Qwen3-8B") || !strings.Contains(body, "description: Uploaded model") {
		t.Fatalf("overview body = %q", body)
	}
	if !receipt.OverviewConfigured {
		t.Fatalf("overview configured = false")
	}
}

func TestRegisterPublicDatasetCreatesDataset(t *testing.T) {
	fake := &fakeRegistrar{}
	svc := NewUploadRegistrar(registerConfig(), fake)
	records := int64(120000)
	receipt, apiErr := svc.Register(context.Background(), RegisterRequest{
		Kind:        "dataset",
		Visibility:  "public",
		Name:        "pubmedqa/1.0",
		UserID:      7,
		Format:      "Parquet",
		Size:        "1.2Gi",
		RecordCount: &records,
		Task:        "sft",
	})
	if apiErr != nil {
		t.Fatalf("Register: %v", apiErr)
	}
	if receipt.CRName != "dataset-pubmedqa-1-0" || receipt.CatalogName != "pubmedqa" || receipt.Version != "1.0" {
		t.Fatalf("receipt = %#v", receipt)
	}
	if fake.datasetSpec["dataset"] != "pubmedqa" || fake.datasetSpec["format"] != "Parquet" ||
		fake.datasetSpec["size"] != "1.2Gi" || fake.datasetSpec["recordCount"] != int64(120000) {
		t.Fatalf("spec = %#v", fake.datasetSpec)
	}
	storage, _ := fake.datasetSpec["storage"].(map[string]any)
	s3Block, _ := storage["s3"].(map[string]any)
	if s3Block["uri"] != "s3://medrouter/datasets/pubmedqa/1.0" {
		t.Fatalf("uri = %#v", s3Block)
	}
	if fake.overviewName != "overview-dataset-pubmedqa-1311b1e3" {
		t.Fatalf("overview name = %q", fake.overviewName)
	}
	if body := fake.overviewData[kube.OverviewOverviewKey]; !strings.Contains(body, "dataset: pubmedqa") {
		t.Fatalf("overview body = %q", body)
	}
}

func TestRegisterPrivateModelCreatesOwnerScopedEntry(t *testing.T) {
	fake := &fakeRegistrar{}
	svc := NewUploadRegistrar(registerConfig(), fake)
	receipt, apiErr := svc.Register(context.Background(), RegisterRequest{
		Kind:         "model",
		Visibility:   "private",
		Name:         "qwen3-8b/v1",
		UserID:       42,
		DisplayName:  "My Qwen",
		Description:  "Private model",
		Architecture: "qwen3",
		Quantization: "bf16",
	})
	if apiErr != nil {
		t.Fatalf("Register: %v", apiErr)
	}
	if receipt.CatalogName != "qwen3-8b" || receipt.Ref != "private-42-qwen3-8b" ||
		receipt.CRName != "model-private-42-qwen3-8b-v1" {
		t.Fatalf("receipt = %#v", receipt)
	}
	if fake.modelSpec["model"] != "private-42-qwen3-8b" {
		t.Fatalf("model spec = %#v", fake.modelSpec)
	}
	storage, _ := fake.modelSpec["storage"].(map[string]any)
	s3Block, _ := storage["s3"].(map[string]any)
	if s3Block["uri"] != "s3://medrouter/models/private/42/qwen3-8b/v1" {
		t.Fatalf("storage = %#v", s3Block)
	}
	if fake.modelAnnotations[annotationVisibility] != "private" || fake.modelAnnotations[annotationOwnerID] != "42" {
		t.Fatalf("annotations = %#v", fake.modelAnnotations)
	}
	if fake.overviewName != "overview-model-private-42-qwen3-8b-d0ed2604" {
		t.Fatalf("overview name = %q", fake.overviewName)
	}
	if body := fake.overviewData[kube.OverviewOverviewKey]; !strings.Contains(body, "model: private-42-qwen3-8b") {
		t.Fatalf("overview body = %q", body)
	}
}

func TestRegisterRejectsInvalidMetadata(t *testing.T) {
	fake := &fakeRegistrar{}
	svc := NewUploadRegistrar(registerConfig(), fake)

	cases := []struct {
		name   string
		req    RegisterRequest
		code   string
		status int
	}{
		{"private without user", RegisterRequest{Kind: "model", Visibility: "private", Name: "m/v1", Architecture: "qwen2", Quantization: "bf16"}, "UNAUTHENTICATED", http.StatusUnauthorized},
		{"invalid visibility", RegisterRequest{Kind: "model", Visibility: "team", Name: "m/v1", Architecture: "qwen2", Quantization: "bf16"}, RegisterInvalid, http.StatusBadRequest},
		{"bad kind", RegisterRequest{Kind: "other", Visibility: "public", Name: "m/v1"}, RegisterInvalid, http.StatusBadRequest},
		{"traversal", RegisterRequest{Kind: "model", Visibility: "public", Name: "../m/v1", Architecture: "qwen2", Quantization: "bf16"}, RegisterInvalid, http.StatusBadRequest},
		{"missing arch", RegisterRequest{Kind: "model", Visibility: "public", Name: "m/v1", Quantization: "bf16"}, RegisterInvalid, http.StatusBadRequest},
		{"missing quant", RegisterRequest{Kind: "model", Visibility: "public", Name: "m/v1", Architecture: "qwen2"}, RegisterInvalid, http.StatusBadRequest},
		{"missing format", RegisterRequest{Kind: "dataset", Visibility: "public", Name: "d/v1"}, RegisterInvalid, http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, apiErr := svc.Register(context.Background(), tc.req)
			if apiErr == nil || apiErr.Code != tc.code || apiErr.Status != tc.status {
				t.Fatalf("err = %#v", apiErr)
			}
		})
	}
	if fake.modelName != "" || fake.datasetName != "" {
		t.Fatal("invalid requests must not create CRs")
	}
}

func TestRegisterConflictAndClusterErrors(t *testing.T) {
	exists := &fakeRegistrar{createErr: &kube.StatusError{Status: http.StatusConflict, Reason: "AlreadyExists"}}
	svc := NewUploadRegistrar(registerConfig(), exists)
	_, apiErr := svc.Register(context.Background(), RegisterRequest{Kind: "model", Visibility: "public", Name: "m/v1", Architecture: "qwen2", Quantization: "bf16"})
	if apiErr == nil || apiErr.Code != RegisterExists || apiErr.Status != http.StatusConflict {
		t.Fatalf("exists err = %#v", apiErr)
	}

	forbidden := &fakeRegistrar{createErr: &kube.StatusError{Status: http.StatusForbidden, Reason: "FORBIDDEN"}}
	svc = NewUploadRegistrar(registerConfig(), forbidden)
	_, apiErr = svc.Register(context.Background(), RegisterRequest{Kind: "dataset", Visibility: "public", Name: "d/v1", Format: "Parquet"})
	if apiErr == nil || apiErr.Code != RegisterForbidden || apiErr.Status != http.StatusForbidden {
		t.Fatalf("forbidden err = %#v", apiErr)
	}

	broken := &fakeRegistrar{createErr: errors.New("boom")}
	svc = NewUploadRegistrar(registerConfig(), broken)
	_, apiErr = svc.Register(context.Background(), RegisterRequest{Kind: "dataset", Visibility: "public", Name: "d/v1", Format: "Parquet"})
	if apiErr == nil || apiErr.Status != http.StatusBadGateway {
		t.Fatalf("generic err = %#v", apiErr)
	}

	disabled := NewUploadRegistrar(registerConfig(), nil)
	if disabled.Enabled() {
		t.Fatal("nil registrar must be disabled")
	}
	_, apiErr = disabled.Register(context.Background(), RegisterRequest{Kind: "dataset", Visibility: "public", Name: "d/v1", Format: "Parquet"})
	if apiErr == nil || apiErr.Code != RegisterDisabled || apiErr.Status != http.StatusServiceUnavailable {
		t.Fatalf("disabled err = %#v", apiErr)
	}
}

func TestRegisterWritesOverviewReadmeAndDerivesDescription(t *testing.T) {
	fake := &fakeRegistrar{}
	svc := NewUploadRegistrar(registerConfig(), fake)
	readme := "# Demo Model\n\n用于医学问答辅助的示例模型。\n\n## 局限性\n- 仅供研究"
	receipt, apiErr := svc.Register(context.Background(), RegisterRequest{
		Kind:         "model",
		Visibility:   "public",
		Name:         "demo/v1",
		UserID:       7,
		DisplayName:  "Demo",
		Architecture: "qwen2",
		Quantization: "bf16",
		Overview:     readme,
	})
	if apiErr != nil {
		t.Fatalf("Register: %v", apiErr)
	}
	if !receipt.OverviewConfigured {
		t.Fatal("overview should be configured")
	}
	if fake.modelAnnotations[annotationDescription] != "用于医学问答辅助的示例模型。" {
		t.Fatalf("derived description = %q", fake.modelAnnotations[annotationDescription])
	}
	body := fake.overviewData[kube.OverviewOverviewKey]
	ov, err := ParseModelOverview(body, "demo")
	if err != nil {
		t.Fatalf("parse overview: %v\n%s", err, body)
	}
	if ov.Readme != readme || ov.Description != "用于医学问答辅助的示例模型。" {
		t.Fatalf("overview = %#v", ov)
	}
}
