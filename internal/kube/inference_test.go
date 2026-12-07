package kube

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInferenceServiceHasRoute(t *testing.T) {
	cases := []struct {
		name  string
		route string
		want  bool
	}{
		{"absent", ``, false},
		{"null", `null`, false},
		{"empty object", `{}`, false},
		{"empty router", `{"aigatewayRouter":""}`, false},
		{"published", `{"aigatewayRouter":"cubestack-ai-gateway-private"}`, true},
	}
	for _, tc := range cases {
		service := InferenceService{}
		if tc.route != "" {
			if err := json.Unmarshal([]byte(`{"route":`+tc.route+`}`), &service.Spec); err != nil {
				t.Fatalf("%s: unmarshal: %v", tc.name, err)
			}
		}
		if got := service.HasRoute(); got != tc.want {
			t.Errorf("%s: HasRoute() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestUnpublishInferenceServicePatchesRouteAway(t *testing.T) {
	var method, path, contentType string
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path, contentType = r.Method, r.URL.Path, r.Header.Get("Content-Type")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	client := &Client{baseURL: server.URL, httpClient: server.Client(), token: "t"}
	if err := client.UnpublishInferenceService(context.Background(), "ns", "svc"); err != nil {
		t.Fatalf("UnpublishInferenceService: %v", err)
	}
	if method != http.MethodPatch {
		t.Errorf("method = %s", method)
	}
	if path != "/apis/ai.cubestack.io/v1alpha1/namespaces/ns/inferenceservices/svc" {
		t.Errorf("path = %s", path)
	}
	if contentType != "application/merge-patch+json" {
		t.Errorf("content type = %s", contentType)
	}
	spec, _ := body["spec"].(map[string]any)
	if route, present := spec["route"]; !present || route != nil {
		t.Errorf("body = %+v", body)
	}
}
