package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/suanova/medrouter/internal/config"
	"github.com/suanova/medrouter/internal/kube"
	"github.com/suanova/medrouter/internal/model"
)

func TestInvokeSpecFromAnnotations(t *testing.T) {
	annotate := func(value string) map[string]string {
		return map[string]string{NoOpenAIAnnotation: value}
	}
	cases := []struct {
		value      string
		wantAction string
		wantPath   string
	}{
		{`{"action":"ner","path":"/predict"}`, InvokeNer, "/predict"},
		{` {"action":"NER"} `, InvokeNer, "/predict"},
		{`{"action":"zero-shot","path":"/custom/cls"}`, InvokeZeroShot, "/custom/cls"},
		{`{"action":"totalsegmentator"}`, InvokeTotalseg, "/segment"},
		{"ner", InvokeNer, "/predict"},
		{`{"action":"unknown"}`, "", ""},
		{`{"action":"ner","path":"http://evil.example.com/predict"}`, "", ""},
		{`{"action":"ner","path":"/../etc/passwd"}`, "", ""},
		{`{"action":"ner","path":"relative"}`, "", ""},
		{`not json`, "", ""},
		{"true", "", ""},
		{"", "", ""},
	}
	for _, tc := range cases {
		spec, ok := InvokeSpecFromAnnotations(annotate(tc.value))
		if ok != (tc.wantAction != "") || spec.Action != tc.wantAction || spec.Path != tc.wantPath {
			t.Errorf("InvokeSpecFromAnnotations(%q) = %+v ok=%v, want action=%q path=%q",
				tc.value, spec, ok, tc.wantAction, tc.wantPath)
		}
	}
	if _, ok := InvokeSpecFromAnnotations(nil); ok {
		t.Fatal("no annotations must not be runnable")
	}
	if _, ok := InvokeSpecFromAnnotations(map[string]string{"other": `{"action":"ner"}`}); ok {
		t.Fatal("unrelated annotation must not be runnable")
	}
}

func TestInvokeBodyValidatesPerAction(t *testing.T) {
	if _, apiErr := invokeBody(InvokeNer, InvokeRequest{}); apiErr == nil || apiErr.Code != "INVALID_REQUEST" {
		t.Fatalf("empty NER text should be rejected, got %+v", apiErr)
	}
	if _, apiErr := invokeBody(InvokeSegment, InvokeRequest{ImageB64: "aGk="}); apiErr == nil {
		t.Fatal("segmentation without a prompt should be rejected")
	}
	body, apiErr := invokeBody(InvokeRerank, InvokeRequest{
		Query:    "anticoagulation",
		Articles: []string{"  ", "RCT: DOAC vs warfarin"},
	})
	if apiErr != nil {
		t.Fatalf("rerank: %v", apiErr)
	}
	articles, _ := body["articles"].([]string)
	if len(articles) != 1 || articles[0] != "RCT: DOAC vs warfarin" {
		t.Fatalf("blank articles must be dropped: %+v", body)
	}
}

func TestModelInvokerProxiesNativeTask(t *testing.T) {
	db := useWorkspaceTestDB(t)
	if err := db.Create(&model.Workspace{
		OwnerID:    7,
		Kind:       WorkspaceInference,
		SourceName: "openmed-ner",
		Name:       "openmed-ner-u3-svc",
		Namespace:  "medrouter-workspace",
		Phase:      model.WorkspaceRunning,
		InvokeKind: InvokeNer,
		InvokePath: "/predict",
	}).Error; err != nil {
		t.Fatalf("seed workspace: %v", err)
	}

	var gotPath string
	var gotBody map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"entities":[{"entity_group":"DISEASE","word":"肺气肿","score":0.9}]}`))
	}))
	defer upstream.Close()

	cluster := &fakeNotebooks{
		found:             true,
		inferenceReady:    true,
		inferenceEndpoint: strings.TrimPrefix(upstream.URL, "http://"),
	}
	cfg := &config.Config{StudioNamespace: "medrouter-workspace"}
	invoker := NewModelInvoker(cfg, NewWorkspaceService(cfg, cluster, nil))

	result, apiErr := invoker.Invoke(context.Background(), 7, "openmed-ner-u3-svc", InvokeRequest{
		Action: InvokeNer,
		Text:   "胸部 CT 示肺气肿",
	})
	if apiErr != nil {
		t.Fatalf("Invoke: %+v", apiErr)
	}
	if gotPath != "/predict" {
		t.Fatalf("upstream path = %q", gotPath)
	}
	if gotBody["text"] != "胸部 CT 示肺气肿" {
		t.Fatalf("upstream body = %+v", gotBody)
	}
	var decoded struct {
		Entities []map[string]any `json:"entities"`
	}
	if err := json.Unmarshal(result, &decoded); err != nil || len(decoded.Entities) != 1 {
		t.Fatalf("result = %s, err = %v", result, err)
	}
}

func TestModelInvokerRejectsForeignAndWrongAction(t *testing.T) {
	db := useWorkspaceTestDB(t)
	if err := db.Create(&model.Workspace{
		OwnerID:    7,
		Kind:       WorkspaceInference,
		SourceName: "openmed-ner",
		Name:       "openmed-ner-u3-svc",
		Namespace:  "medrouter-workspace",
		Phase:      model.WorkspaceRunning,
		InvokeKind: InvokeNer,
		InvokePath: "/predict",
	}).Error; err != nil {
		t.Fatalf("seed workspace: %v", err)
	}
	cfg := &config.Config{StudioNamespace: "medrouter-workspace"}
	invoker := NewModelInvoker(cfg, NewWorkspaceService(cfg, nil, nil))

	if _, apiErr := invoker.Invoke(context.Background(), 8, "openmed-ner-u3-svc", InvokeRequest{Action: InvokeNer, Text: "x"}); apiErr == nil || apiErr.Code != "MODEL_NOT_RUNNING" {
		t.Fatalf("another account's model must be rejected, got %+v", apiErr)
	}
	if _, apiErr := invoker.Invoke(context.Background(), 7, "openmed-ner-u3-svc", InvokeRequest{Action: InvokeZeroShot}); apiErr == nil || apiErr.Code != "ACTION_MISMATCH" {
		t.Fatalf("wrong action must be rejected, got %+v", apiErr)
	}
}

func TestModelInvokerReadsInvokeKindFromModelVersion(t *testing.T) {
	db := useWorkspaceTestDB(t)
	if err := db.Create(&model.Workspace{
		OwnerID:    7,
		Kind:       WorkspaceInference,
		SourceName: "biomedclip",
		Name:       "biomedclip-u3-svc",
		Namespace:  "medrouter-workspace",
		Phase:      model.WorkspaceRunning,
		Matched:    `{"model_version":"biomedclip-fp32"}`,
	}).Error; err != nil {
		t.Fatalf("seed workspace: %v", err)
	}

	var gotPath string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`{"scores":[0.5]}`))
	}))
	defer upstream.Close()

	cfg := &config.Config{StudioNamespace: "medrouter-workspace"}
	cluster := &fakeNotebooks{
		found:             true,
		inferenceReady:    true,
		inferenceEndpoint: strings.TrimPrefix(upstream.URL, "http://"),
		baseModelVersion: &kube.ModelVersion{
			Metadata: kube.ObjectMeta{
				Name:        "biomedclip-fp32",
				Annotations: map[string]string{NoOpenAIAnnotation: `{"action":"zeroshot","path":"/annotated/cls"}`},
			},
		},
	}
	invoker := NewModelInvoker(cfg, NewWorkspaceService(cfg, cluster, nil))

	if _, apiErr := invoker.Invoke(context.Background(), 7, "biomedclip-u3-svc", InvokeRequest{
		Action:   InvokeZeroShot,
		ImageB64: "aGk=",
		Labels:   []string{"normal"},
	}); apiErr != nil {
		t.Fatalf("annotated version must be runnable: %+v", apiErr)
	}
	if gotPath != "/annotated/cls" {
		t.Fatalf("upstream path = %q", gotPath)
	}
}

func TestModelInvokerRejectsUnannotatedVersion(t *testing.T) {
	db := useWorkspaceTestDB(t)
	if err := db.Create(&model.Workspace{
		OwnerID:    7,
		Kind:       WorkspaceInference,
		SourceName: "biomedclip",
		Name:       "biomedclip-u3-svc",
		Namespace:  "medrouter-workspace",
		Phase:      model.WorkspaceRunning,
		Matched:    `{"model_version":"biomedclip-fp32"}`,
	}).Error; err != nil {
		t.Fatalf("seed workspace: %v", err)
	}
	cfg := &config.Config{StudioNamespace: "medrouter-workspace"}
	cluster := &fakeNotebooks{
		found: true,
		baseModelVersion: &kube.ModelVersion{
			Metadata: kube.ObjectMeta{Name: "biomedclip-fp32"},
		},
	}
	invoker := NewModelInvoker(cfg, NewWorkspaceService(cfg, cluster, nil))

	_, apiErr := invoker.Invoke(context.Background(), 7, "biomedclip-u3-svc", InvokeRequest{
		Action:   InvokeZeroShot,
		ImageB64: "aGk=",
		Labels:   []string{"normal"},
	})
	if apiErr == nil || apiErr.Code != "MODEL_NOT_INVOCABLE" {
		t.Fatalf("unannotated version must be rejected, got %+v", apiErr)
	}
}

func TestUpstreamErrorMessage(t *testing.T) {
	if got := upstreamErrorMessage([]byte(`{"detail":"boom"}`)); got != "boom" {
		t.Fatalf("detail = %q", got)
	}
	if got := upstreamErrorMessage([]byte(strings.Repeat("x", 400))); len(got) != 300 {
		t.Fatalf("long errors must be truncated, got %d chars", len(got))
	}
	if got := upstreamErrorMessage([]byte("not json")); got != "not json" {
		t.Fatalf("plain text = %q", got)
	}
}
