package controller

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/suanova/medrouter/internal/config"
	"github.com/suanova/medrouter/internal/middleware"
	"github.com/suanova/medrouter/internal/model"
	"github.com/suanova/medrouter/internal/service"
)

func auditControllerTestDB(t *testing.T) {
	t.Helper()
	cfg := &config.Config{
		SQLitePath:     filepath.Join(t.TempDir(), "audit.db"),
		DBMaxOpenConns: 1,
	}
	if err := model.InitDB(cfg); err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	t.Cleanup(func() {
		_ = model.Close()
		model.DB = nil
	})
}

func auditRouter(controller *AuditController) *gin.Engine {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.POST("/audit/events", func(c *gin.Context) {
		if c.GetHeader("X-User") == "1" {
			c.Set(middleware.ContextUserKey, &model.User{ID: 1, Username: "alice"})
		}
		controller.RecordEvents(c)
	})
	engine.GET("/audit-logs", func(c *gin.Context) {
		role, _ := strconv.Atoi(c.GetHeader("X-Role"))
		c.Set(middleware.ContextUserKey, &model.User{ID: 1, Username: "alice", Role: role})
		controller.List(c)
	})
	return engine
}

func TestRecordAuditEventsStoresBrowserKinds(t *testing.T) {
	auditControllerTestDB(t)
	auditor := service.NewAuditService()
	engine := auditRouter(NewAuditController(auditor))

	body := `{"events":[
		{"kind":"page_view","path":"/models/esm2?token=secret"},
		{"kind":"click","path":"/models","target":"  Star  "},
		{"kind":"api","path":"/api/status"},
		{"kind":"page_view","path":"relative"}
	]}`
	req := httptest.NewRequest(http.MethodPost, "/audit/events", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-User", "1")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	var envelope struct {
		Success bool `json:"success"`
		Data    struct {
			Recorded int `json:"recorded"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	if !envelope.Success || envelope.Data.Recorded != 2 {
		t.Fatalf("response = %s", rec.Body.String())
	}
	auditor.Close()

	var rows []model.AuditLog
	if err := model.DB.Order("id ASC").Find(&rows).Error; err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %+v", rows)
	}
	view := rows[0]
	if view.Kind != model.AuditKindPageView || view.Path != "/models/esm2" {
		t.Fatalf("page view = %+v", view)
	}
	if view.UserID == nil || *view.UserID != 1 || view.Username != "alice" {
		t.Fatalf("page view attribution = %+v", view)
	}
	click := rows[1]
	if click.Kind != model.AuditKindClick || click.Target != "Star" || click.Path != "/models" {
		t.Fatalf("click = %+v", click)
	}
}

func TestListAuditLogsRequiresAdministrator(t *testing.T) {
	auditControllerTestDB(t)
	auditor := service.NewAuditService()
	uid := int64(1)
	auditor.Record(model.AuditLog{Kind: model.AuditKindAPI, UserID: &uid, Username: "alice", Path: "/api/models", Method: "GET", Status: 200})
	auditor.Close()
	engine := auditRouter(NewAuditController(auditor))

	req := httptest.NewRequest(http.MethodGet, "/audit-logs", nil)
	req.Header.Set("X-Role", "1")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("member status = %d body=%s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/audit-logs?kind=api&user_id=1&q=models&page=1&page_size=10", nil)
	req.Header.Set("X-Role", "100")
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin status = %d body=%s", rec.Code, rec.Body.String())
	}
	var envelope struct {
		Success bool `json:"success"`
		Data    struct {
			Items []model.AuditLog `json:"items"`
			Total int64            `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	if !envelope.Success || envelope.Data.Total != 1 || len(envelope.Data.Items) != 1 {
		t.Fatalf("response = %s", rec.Body.String())
	}
	if envelope.Data.Items[0].Path != "/api/models" {
		t.Fatalf("item = %+v", envelope.Data.Items[0])
	}

	req = httptest.NewRequest(http.MethodGet, "/audit-logs?kind=bogus", nil)
	req.Header.Set("X-Role", "100")
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid kind status = %d body=%s", rec.Code, rec.Body.String())
	}
}
