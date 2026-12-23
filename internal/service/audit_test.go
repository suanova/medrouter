package service

import (
	"testing"
	"time"

	"github.com/suanova/medrouter/internal/model"
)

func TestAuditServiceRecordsAndLists(t *testing.T) {
	favoriteTestDB(t)
	svc := NewAuditService()
	uid := int64(7)
	base := time.Date(2026, 12, 17, 8, 0, 0, 0, time.UTC)

	svc.Record(model.AuditLog{Kind: model.AuditKindPageView, UserID: &uid, Username: "alice", Path: "/models", CreatedAt: base})
	svc.Record(model.AuditLog{Kind: model.AuditKindClick, UserID: &uid, Username: "alice", Path: "/models", Target: "Star", CreatedAt: base.Add(time.Second)})
	svc.Record(model.AuditLog{Kind: model.AuditKindDownload, UserID: &uid, Username: "alice", Method: "GET", Path: "/api/models/esm2/files/download", Status: 200, CreatedAt: base.Add(2 * time.Second)})
	svc.Close()

	items, total, err := svc.ListAudit(AuditFilter{UserID: &uid})
	if err != nil {
		t.Fatalf("ListAudit: %v", err)
	}
	if total != 3 || len(items) != 3 {
		t.Fatalf("total=%d items=%+v", total, items)
	}
	// Newest first.
	if items[0].Kind != model.AuditKindDownload || items[2].Kind != model.AuditKindPageView {
		t.Fatalf("order = %+v", items)
	}

	downloads, total, err := svc.ListAudit(AuditFilter{Kind: model.AuditKindDownload})
	if err != nil {
		t.Fatalf("ListAudit kind: %v", err)
	}
	if total != 1 || len(downloads) != 1 || downloads[0].Status != 200 {
		t.Fatalf("downloads = %+v", downloads)
	}

	clicks, total, err := svc.ListAudit(AuditFilter{Query: "star"})
	if err != nil {
		t.Fatalf("ListAudit query: %v", err)
	}
	if total != 1 || len(clicks) != 1 || clicks[0].Target != "Star" {
		t.Fatalf("clicks = %+v", clicks)
	}

	// Another user sees nothing.
	other := int64(8)
	_, total, err = svc.ListAudit(AuditFilter{UserID: &other})
	if err != nil {
		t.Fatalf("ListAudit other: %v", err)
	}
	if total != 0 {
		t.Fatalf("other total = %d", total)
	}
}

func TestAuditServiceFiltersTimeAndPaginates(t *testing.T) {
	favoriteTestDB(t)
	svc := NewAuditService()
	base := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 5; i++ {
		svc.Record(model.AuditLog{
			Kind:      model.AuditKindPageView,
			Path:      "/models",
			CreatedAt: base.Add(time.Duration(i) * time.Hour),
		})
	}
	svc.Close()

	from := base.Add(2 * time.Hour)
	to := base.Add(4 * time.Hour)
	items, total, err := svc.ListAudit(AuditFilter{From: &from, To: &to, Page: 1, PageSize: 1})
	if err != nil {
		t.Fatalf("ListAudit: %v", err)
	}
	if total != 2 || len(items) != 1 {
		t.Fatalf("total=%d items=%+v", total, items)
	}
	if !items[0].CreatedAt.Equal(base.Add(3 * time.Hour)) {
		t.Fatalf("first page item = %v", items[0].CreatedAt)
	}
	second, _, err := svc.ListAudit(AuditFilter{From: &from, To: &to, Page: 2, PageSize: 1})
	if err != nil {
		t.Fatalf("ListAudit page 2: %v", err)
	}
	if len(second) != 1 || !second[0].CreatedAt.Equal(base.Add(2*time.Hour)) {
		t.Fatalf("second page = %+v", second)
	}
}

func TestAuditServiceSanitizesFields(t *testing.T) {
	favoriteTestDB(t)
	svc := NewAuditService()
	svc.Record(model.AuditLog{
		Kind:      model.AuditKindClick,
		Path:      "/models\x00esm2",
		Target:    "bad\x00target",
		Method:    "PROPPATCH-TOO-LONG",
		UserAgent: string([]byte{'a', 0xff, 'b'}),
	})
	svc.Record(model.AuditLog{Kind: model.AuditKindAPI, Path: "/api/status"})
	svc.Close()

	var rows []model.AuditLog
	if err := model.DB.Order("id ASC").Find(&rows).Error; err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %+v", rows)
	}
	first := rows[0]
	if first.Path != "/modelsesm2" || first.Target != "badtarget" {
		t.Fatalf("NUL not stripped: %+v", first)
	}
	if first.Method != "PROPPATC" {
		t.Fatalf("method not bounded: %q", first.Method)
	}
	if first.UserAgent != "ab" {
		t.Fatalf("invalid UTF-8 not dropped: %q", first.UserAgent)
	}
}

func TestAuditServiceNilIsSafe(t *testing.T) {
	var svc *AuditService
	svc.Record(model.AuditLog{Kind: model.AuditKindAPI, Path: "/api/status"})
	svc.Close()
	items, total, err := svc.ListAudit(AuditFilter{})
	if err != nil || total != 0 || len(items) != 0 {
		t.Fatalf("items=%+v total=%d err=%v", items, total, err)
	}
}
