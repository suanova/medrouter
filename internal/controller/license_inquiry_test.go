package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/suanova/medrouter/internal/config"
	"github.com/suanova/medrouter/internal/kube"
	"github.com/suanova/medrouter/internal/middleware"
	"github.com/suanova/medrouter/internal/model"
	"github.com/suanova/medrouter/internal/service"
)

type licenseInquirySource struct {
	versions []kube.ModelVersion
	datasets []kube.Dataset
}

func (s licenseInquirySource) ListModelVersions(context.Context) ([]kube.ModelVersion, error) {
	return s.versions, nil
}
func (s licenseInquirySource) ListRuntimeProfiles(context.Context) ([]kube.RuntimeProfile, error) {
	return []kube.RuntimeProfile{}, nil
}
func (s licenseInquirySource) ListDatasets(context.Context) ([]kube.Dataset, error) {
	return s.datasets, nil
}

func licenseInquiryTestEngine(t *testing.T, user *model.User) *gin.Engine {
	t.Helper()
	cfg := &config.Config{
		SQLitePath:           filepath.Join(t.TempDir(), "inquiry.db"),
		DBMaxOpenConns:       1,
		SystemName:           "MedRouter",
		ModelLibraryCacheTTL: time.Minute,
		ModelLibraryTimeout:  time.Second,
	}
	if err := model.InitDB(cfg); err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	t.Cleanup(func() {
		_ = model.Close()
		model.DB = nil
	})

	versions := []kube.ModelVersion{
		{
			Metadata: kube.ObjectMeta{
				Name:        "dipath-2d-unet-fp16",
				Annotations: map[string]string{"medrouter.io/license": "商业化授权", "ai.cubestack.io/publisher": "Dipath", "medrouter.io/display-name": "组织分割模型"},
			},
			Spec: kube.ModelVersionSpec{Model: "dipath-2d-unet", Version: "fp16", Architecture: "unet", Quantization: "fp16"},
		},
		{
			Metadata: kube.ObjectMeta{
				Name:        "biomedbert-base",
				Annotations: map[string]string{"medrouter.io/license": "Apache-2.0"},
			},
			Spec: kube.ModelVersionSpec{Model: "biomedbert", Version: "base", Architecture: "bert", Quantization: "fp16"},
		},
	}
	datasets := []kube.Dataset{
		{
			Metadata: kube.ObjectMeta{
				Name: "commercial-dataset-v1",
				Annotations: map[string]string{
					"ai.cubestack.io/license":   "商业化授权",
					"ai.cubestack.io/publisher": "InfiX.ai",
					"medrouter.io/display-name": "商业数据集",
				},
			},
			Spec: kube.DatasetSpec{Dataset: "commercial-dataset", Version: "v1", Format: "jsonl"},
		},
		{
			Metadata: kube.ObjectMeta{
				Name:        "open-dataset-v1",
				Annotations: map[string]string{"medrouter.io/license": "CC-BY-4.0", "ai.cubestack.io/publisher": "OpenLab"},
			},
			Spec: kube.DatasetSpec{Dataset: "open-dataset", Version: "v1", Format: "jsonl"},
		},
	}
	source := licenseInquirySource{versions: versions, datasets: datasets}
	catalog := service.NewModelCatalog(cfg, source)
	datasetCatalog := service.NewDatasetCatalog(cfg, source)
	svc := service.NewLicenseInquiryService(cfg, nil)
	controller := NewLicenseInquiryController(svc, catalog, datasetCatalog)

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		if user != nil {
			c.Set(middleware.ContextUserKey, user)
		}
		c.Next()
	})
	engine.POST("/models/:name/license-inquiries", controller.CreateModel)
	engine.POST("/datasets/:name/license-inquiries", controller.CreateDataset)
	engine.GET("/admin/license-inquiries", controller.List)
	return engine
}

func postInquiry(t *testing.T, engine *gin.Engine, name string, body any) (int, map[string]any) {
	t.Helper()
	return postInquiryPath(t, engine, "/models/"+name+"/license-inquiries", body)
}

func postDatasetInquiry(t *testing.T, engine *gin.Engine, name string, body any) (int, map[string]any) {
	t.Helper()
	return postInquiryPath(t, engine, "/datasets/"+name+"/license-inquiries", body)
}

func postInquiryPath(t *testing.T, engine *gin.Engine, path string, body any) (int, map[string]any) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	engine.ServeHTTP(rec, req)
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	return rec.Code, out
}

func TestLicenseInquiryCreateForCommercialModel(t *testing.T) {
	user := &model.User{ID: 5, Username: "alice", DisplayName: "Alice", Role: model.RoleCommon, Status: model.StatusEnabled}
	engine := licenseInquiryTestEngine(t, user)

	status, body := postInquiry(t, engine, "dipath-2d-unet", map[string]string{
		"publisher":    "Dipath",
		"organization": "西安某医院",
		"contact":      "alice@example.com",
		"purpose":      "病理辅助诊断试点",
	})
	if status != http.StatusOK || body["success"] != true {
		t.Fatalf("status=%d body=%v", status, body)
	}
	data := body["data"].(map[string]any)
	if data["name"] != "dipath-2d-unet" || data["resource_type"] != "model" || data["publisher"] != "Dipath" {
		t.Fatalf("data = %v", data)
	}
	if data["contact"] != "alice@example.com" {
		t.Fatalf("contact = %v", data["contact"])
	}
}

func TestLicenseInquiryCreateForCommercialDataset(t *testing.T) {
	user := &model.User{ID: 5, Username: "alice", DisplayName: "Alice", Role: model.RoleCommon, Status: model.StatusEnabled}
	engine := licenseInquiryTestEngine(t, user)

	status, body := postDatasetInquiry(t, engine, "commercial-dataset", map[string]string{
		"publisher":    "InfiX.ai",
		"organization": "西安某医院",
		"contact":      "alice@example.com",
		"purpose":      "数据集微调试点",
	})
	if status != http.StatusOK || body["success"] != true {
		t.Fatalf("status=%d body=%v", status, body)
	}
	data := body["data"].(map[string]any)
	if data["name"] != "commercial-dataset" || data["resource_type"] != "dataset" || data["publisher"] != "InfiX.ai" {
		t.Fatalf("data = %v", data)
	}
}

func TestLicenseInquiryRejectsNonCommercialDataset(t *testing.T) {
	user := &model.User{ID: 5, Username: "alice", Role: model.RoleCommon, Status: model.StatusEnabled}
	engine := licenseInquiryTestEngine(t, user)

	_, body := postDatasetInquiry(t, engine, "open-dataset", map[string]string{
		"publisher": "OpenLab",
		"contact":   "alice@example.com",
		"purpose":   "试点",
	})
	if body["success"] != false || body["code"] != "DATASET_NOT_COMMERCIAL" {
		t.Fatalf("body = %v", body)
	}
}

func TestLicenseInquiryRejectsNonCommercialModel(t *testing.T) {
	user := &model.User{ID: 5, Username: "alice", Role: model.RoleCommon, Status: model.StatusEnabled}
	engine := licenseInquiryTestEngine(t, user)

	_, body := postInquiry(t, engine, "biomedbert", map[string]string{
		"publisher": "",
		"contact":   "alice@example.com",
		"purpose":   "试点",
	})
	if body["success"] != false || body["code"] != "MODEL_NOT_COMMERCIAL" {
		t.Fatalf("body = %v", body)
	}
}

func TestLicenseInquiryRequiresSignIn(t *testing.T) {
	engine := licenseInquiryTestEngine(t, nil)
	status, body := postInquiry(t, engine, "dipath-2d-unet", map[string]string{
		"publisher": "Dipath",
		"contact":   "alice@example.com",
		"purpose":   "试点",
	})
	if status != http.StatusUnauthorized || body["code"] != "UNAUTHENTICATED" {
		t.Fatalf("status=%d body=%v", status, body)
	}
}

func TestLicenseInquiryAdminList(t *testing.T) {
	user := &model.User{ID: 5, Username: "alice", Role: model.RoleCommon, Status: model.StatusEnabled}
	engine := licenseInquiryTestEngine(t, user)
	postInquiry(t, engine, "dipath-2d-unet", map[string]string{
		"publisher": "Dipath",
		"contact":   "alice@example.com",
		"purpose":   "试点",
	})

	// Regular users cannot read leads.
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/license-inquiries", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("regular user status = %d", rec.Code)
	}

	// Administrators see the stored lead.
	adminEngine := licenseInquiryTestEngine(t, &model.User{ID: 1, Username: "root", Role: model.RoleRoot, Status: model.StatusEnabled})
	postInquiry(t, adminEngine, "dipath-2d-unet", map[string]string{
		"publisher": "Dipath",
		"contact":   "bob@example.com",
		"purpose":   "试点",
	})
	postDatasetInquiry(t, adminEngine, "commercial-dataset", map[string]string{
		"publisher": "InfiX.ai",
		"contact":   "bob@example.com",
		"purpose":   "数据集试点",
	})
	rec = httptest.NewRecorder()
	adminEngine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/license-inquiries", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("admin status = %d body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		Success bool `json:"success"`
		Data    struct {
			Total     int `json:"total"`
			Inquiries []struct {
				Contact      string `json:"contact"`
				ResourceType string `json:"resource_type"`
				Name         string `json:"name"`
			} `json:"inquiries"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !out.Success || out.Data.Total != 2 || len(out.Data.Inquiries) != 2 {
		t.Fatalf("out = %+v", out)
	}
	first := out.Data.Inquiries[0]
	if first.ResourceType != "dataset" || first.Name != "commercial-dataset" || first.Contact != "bob@example.com" {
		t.Fatalf("first = %+v", first)
	}
	if out.Data.Inquiries[1].ResourceType != "model" || out.Data.Inquiries[1].Name != "dipath-2d-unet" {
		t.Fatalf("second = %+v", out.Data.Inquiries[1])
	}
}

func TestLicenseInquiryRejectsChangedPublisher(t *testing.T) {
	user := &model.User{ID: 5, Username: "alice", Role: model.RoleCommon, Status: model.StatusEnabled}
	engine := licenseInquiryTestEngine(t, user)

	_, body := postInquiry(t, engine, "dipath-2d-unet", map[string]string{
		"publisher": "SomeoneElse",
		"contact":   "alice@example.com",
		"purpose":   "试点",
	})
	if body["success"] != false || body["code"] != "CATALOG_CHANGED" {
		t.Fatalf("body = %v", body)
	}
}
