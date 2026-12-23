package middleware

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/suanova/medrouter/internal/config"
	"github.com/suanova/medrouter/internal/model"
	"github.com/suanova/medrouter/internal/service"
)

func auditTestDB(t *testing.T) {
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

func TestAuditRequestsRecordsAPIAndDownload(t *testing.T) {
	auditTestDB(t)
	gin.SetMode(gin.TestMode)
	auditor := service.NewAuditService()
	engine := gin.New()
	engine.Use(AuditRequests(nil, "/api", auditor))
	engine.GET("/api/status", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
	engine.GET("/api/models/esm2/files/download", func(c *gin.Context) {
		c.Set(ContextUserKey, &model.User{ID: 3, Username: "bob"})
		c.Status(http.StatusOK)
	})
	engine.POST("/api/audit/events", func(c *gin.Context) { c.Status(http.StatusOK) })
	engine.GET("/healthz", func(c *gin.Context) { c.Status(http.StatusOK) })

	requests := []*http.Request{
		httptest.NewRequest(http.MethodGet, "/api/status?token=secret", nil),
		httptest.NewRequest(http.MethodGet, "/api/models/esm2/files/download?token=secret", nil),
		httptest.NewRequest(http.MethodPost, "/api/audit/events", strings.NewReader(`{"events":[]}`)),
		httptest.NewRequest(http.MethodOptions, "/api/status", nil),
		httptest.NewRequest(http.MethodGet, "/healthz", nil),
	}
	for _, req := range requests {
		rec := httptest.NewRecorder()
		req.Header.Set("User-Agent", "test-agent")
		engine.ServeHTTP(rec, req)
	}
	auditor.Close()

	var rows []model.AuditLog
	if err := model.DB.Order("id ASC").Find(&rows).Error; err != nil {
		t.Fatalf("query audit logs: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %+v", rows)
	}

	api := rows[0]
	if api.Kind != model.AuditKindAPI || api.Method != http.MethodGet || api.Path != "/api/status" || api.Status != 200 {
		t.Fatalf("api row = %+v", api)
	}
	if api.UserID != nil || api.UserAgent != "test-agent" {
		t.Fatalf("api attribution = %+v", api)
	}
	if strings.Contains(api.Path, "secret") {
		t.Fatalf("query string leaked into path: %q", api.Path)
	}

	download := rows[1]
	if download.Kind != model.AuditKindDownload || download.Path != "/api/models/esm2/files/download" {
		t.Fatalf("download row = %+v", download)
	}
	if download.UserID == nil || *download.UserID != 3 || download.Username != "bob" {
		t.Fatalf("download attribution = %+v", download)
	}
}

func TestAuditKindClassification(t *testing.T) {
	cases := []struct {
		method, path, want string
	}{
		{http.MethodGet, "/api/models/esm2/files/download", model.AuditKindDownload},
		{http.MethodGet, "/api/uploads/items/9/download", model.AuditKindDownload},
		{http.MethodGet, "/api/models/esm2/files", model.AuditKindAPI},
		{http.MethodPost, "/api/models/esm2/files/download", model.AuditKindAPI},
	}
	for _, tc := range cases {
		if got := auditKindForRequest(tc.method, tc.path); got != tc.want {
			t.Fatalf("auditKindForRequest(%s %s) = %q, want %q", tc.method, tc.path, got, tc.want)
		}
	}
}

func TestAuditMethodIsBounded(t *testing.T) {
	cases := map[string]string{
		http.MethodGet:       http.MethodGet,
		http.MethodPost:      http.MethodPost,
		"PROPPATCH":          "OTHER",
		"PROPPATCH-TOO-LONG": "OTHER",
		"":                   "OTHER",
	}
	for method, want := range cases {
		if got := auditMethod(method); got != want {
			t.Fatalf("auditMethod(%q) = %q, want %q", method, got, want)
		}
		if len(auditMethod(method)) > 8 {
			t.Fatalf("auditMethod(%q) = %q exceeds column width", method, auditMethod(method))
		}
	}
}
