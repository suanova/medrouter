package controller

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/suanova/medrouter/internal/kube"
)

type pageSource struct {
	mvs      []kube.ModelVersion
	profiles []kube.RuntimeProfile
	datasets []kube.Dataset
}

func (s pageSource) ListModelVersions(context.Context) ([]kube.ModelVersion, error) {
	return s.mvs, nil
}
func (s pageSource) ListRuntimeProfiles(context.Context) ([]kube.RuntimeProfile, error) {
	return s.profiles, nil
}
func (s pageSource) ListDatasets(context.Context) ([]kube.Dataset, error) {
	return s.datasets, nil
}

func pageControllerSource() pageSource {
	base := time.Date(2026, 12, 1, 7, 0, 0, 0, time.UTC)
	mv := func(i int, task string) kube.ModelVersion {
		name := fmt.Sprintf("model-%d", i)
		return kube.ModelVersion{
			Metadata: kube.ObjectMeta{
				Name:              name + "-v1",
				CreationTimestamp: base.Add(time.Duration(i) * time.Minute),
				Annotations: map[string]string{
					"medrouter.io/display-name":   fmt.Sprintf("Model %d", i),
					"medrouter.io/task":           task,
					"ai.cubestack.io/tasks":       task,
					"ai.cubestack.io/departments": "内科",
					"medrouter.io/license":        "MIT",
					"medrouter.io/featured":       "false",
				},
			},
			Spec: kube.ModelVersionSpec{
				Model:        name,
				Version:      "v1",
				Architecture: "qwen2",
				Quantization: "bf16",
				Storage:      kube.ModelStorage{Strategy: "S3"},
			},
		}
	}
	ds := func(i int, task, format string) kube.Dataset {
		name := fmt.Sprintf("dataset-%d", i)
		return kube.Dataset{
			Metadata: kube.ObjectMeta{
				Name:              name + "-v1",
				CreationTimestamp: base.Add(time.Duration(i) * time.Minute),
				Annotations: map[string]string{
					"medrouter.io/display-name": fmt.Sprintf("Dataset %d", i),
					"medrouter.io/task":         task,
					"medrouter.io/license":      "MIT",
					"medrouter.io/featured":     "false",
				},
			},
			Spec: kube.DatasetSpec{
				Dataset: name,
				Version: "v1",
				Format:  format,
				Storage: kube.ModelStorage{Strategy: "S3"},
			},
		}
	}
	return pageSource{
		mvs:      []kube.ModelVersion{mv(1, "segmentation"), mv(2, "classification"), mv(3, "segmentation")},
		datasets: []kube.Dataset{ds(1, "segmentation", "Parquet"), ds(2, "classification", "NIfTI"), ds(3, "segmentation", "Parquet")},
	}
}

func TestModelListPaged(t *testing.T) {
	engine := modelRouter(pageControllerSource())

	status, body := doRequest(t, engine, "/models?limit=2")
	if status != http.StatusOK || body["success"] != true {
		t.Fatalf("status=%d body=%v", status, body)
	}
	data := body["data"].(map[string]any)
	if data["total"].(float64) != 3 || data["filtered_total"].(float64) != 3 {
		t.Fatalf("totals = %v", data)
	}
	models := data["models"].([]any)
	if len(models) != 2 || data["has_more"] != true {
		t.Fatalf("first page = %v", data)
	}
	cursor, _ := data["next_cursor"].(string)
	if cursor == "" {
		t.Fatalf("next_cursor missing: %v", data)
	}
	if facets, ok := data["facets"].(map[string]any); !ok || len(facets) == 0 {
		t.Fatalf("facets = %v", data["facets"])
	}

	status, body = doRequest(t, engine, "/models?limit=2&cursor="+cursor)
	if status != http.StatusOK {
		t.Fatalf("status = %d body=%v", status, body)
	}
	data = body["data"].(map[string]any)
	if len(data["models"].([]any)) != 1 || data["has_more"] != false {
		t.Fatalf("second page = %v", data)
	}
	if _, exists := data["next_cursor"]; exists {
		t.Fatalf("last page must not return next_cursor: %v", data)
	}

	// No limit keeps the legacy full response.
	_, body = doRequest(t, engine, "/models")
	data = body["data"].(map[string]any)
	if len(data["models"].([]any)) != 3 || data["has_more"] != false {
		t.Fatalf("legacy list = %v", data)
	}
}

func TestModelListPagedFiltersAndErrors(t *testing.T) {
	engine := modelRouter(pageControllerSource())

	status, body := doRequest(t, engine, "/models?limit=10&task=segmentation")
	if status != http.StatusOK {
		t.Fatalf("status=%d body=%v", status, body)
	}
	data := body["data"].(map[string]any)
	if data["total"].(float64) != 3 || data["filtered_total"].(float64) != 2 || len(data["models"].([]any)) != 2 {
		t.Fatalf("filtered page = %v", data)
	}

	status, body = doRequest(t, engine, "/models?limit=abc")
	if status != http.StatusBadRequest || body["code"] != "INVALID_LIMIT" {
		t.Fatalf("invalid limit: status=%d body=%v", status, body)
	}
	status, body = doRequest(t, engine, "/models?limit=2&cursor=bogus")
	if status != http.StatusBadRequest || body["code"] != "INVALID_CURSOR" {
		t.Fatalf("invalid cursor: status=%d body=%v", status, body)
	}

	// A cursor issued for one sort cannot be reused with another.
	_, body = doRequest(t, engine, "/models?limit=2&sort=featured")
	cursor := body["data"].(map[string]any)["next_cursor"].(string)
	status, body = doRequest(t, engine, "/models?limit=2&sort=name&cursor="+cursor)
	if status != http.StatusBadRequest || body["code"] != "INVALID_CURSOR" {
		t.Fatalf("sort mismatch: status=%d body=%v", status, body)
	}
}

func TestDatasetListPaged(t *testing.T) {
	engine := datasetRouter(pageControllerSource())

	status, body := doRequest(t, engine, "/datasets?limit=2")
	if status != http.StatusOK || body["success"] != true {
		t.Fatalf("status=%d body=%v", status, body)
	}
	data := body["data"].(map[string]any)
	if data["total"].(float64) != 3 || data["filtered_total"].(float64) != 3 || data["format_total"].(float64) != 2 {
		t.Fatalf("totals = %v", data)
	}
	datasets := data["datasets"].([]any)
	if len(datasets) != 2 || data["has_more"] != true {
		t.Fatalf("first page = %v", data)
	}
	cursor := data["next_cursor"].(string)

	status, body = doRequest(t, engine, "/datasets?limit=2&cursor="+cursor)
	data = body["data"].(map[string]any)
	if status != http.StatusOK || len(data["datasets"].([]any)) != 1 || data["has_more"] != false {
		t.Fatalf("second page: status=%d data=%v", status, data)
	}

	_, body = doRequest(t, engine, "/datasets?limit=10&task=segmentation")
	data = body["data"].(map[string]any)
	if data["filtered_total"].(float64) != 2 || data["total"].(float64) != 3 {
		t.Fatalf("task filter = %v", data)
	}

	status, body = doRequest(t, engine, "/datasets?limit=1&cursor=bogus")
	if status != http.StatusBadRequest || body["code"] != "INVALID_CURSOR" {
		t.Fatalf("invalid cursor: status=%d body=%v", status, body)
	}
	status, body = doRequest(t, engine, "/datasets?limit=0")
	if status != http.StatusBadRequest || body["code"] != "INVALID_LIMIT" {
		t.Fatalf("invalid limit: status=%d body=%v", status, body)
	}
}
