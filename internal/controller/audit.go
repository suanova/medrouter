package controller

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/middleware"
	"github.com/suanova/medrouter/internal/model"
	"github.com/suanova/medrouter/internal/service"
)

// AuditController accepts browser-reported page view and click events and
// exposes the recorded audit trail to administrators.
type AuditController struct {
	audit *service.AuditService
}

func NewAuditController(audit *service.AuditService) *AuditController {
	return &AuditController{audit: audit}
}

const maxAuditEventsPerRequest = 100

type auditEventRequest struct {
	Kind   string `json:"kind"`
	Path   string `json:"path"`
	Target string `json:"target"`
}

type auditEventsRequest struct {
	Events []auditEventRequest `json:"events"`
}

// RecordEvents stores page views and clicks reported by the browser. It is
// public with optional auth so signed-out browsing is still audited, and it
// only accepts the two browser-side kinds; downloads and API calls are
// recorded on the server from the actual request.
func (h *AuditController) RecordEvents(c *gin.Context) {
	var req auditEventsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_REQUEST", "Invalid request body"))
		return
	}
	if len(req.Events) > maxAuditEventsPerRequest {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_REQUEST", "Too many events"))
		return
	}

	user := middleware.CurrentUser(c)
	ip := truncateAuditValue(c.ClientIP(), 64)
	userAgent := truncateAuditValue(c.Request.UserAgent(), 255)
	referrer := truncateAuditValue(stripAuditQuery(c.Request.Referer()), 512)
	now := time.Now().UTC()
	recorded := 0
	for _, event := range req.Events {
		if event.Kind != model.AuditKindPageView && event.Kind != model.AuditKindClick {
			continue
		}
		path := truncateAuditValue(stripAuditQuery(event.Path), 512)
		if path == "" || !strings.HasPrefix(path, "/") {
			continue
		}
		target := truncateAuditValue(event.Target, 255)
		if event.Kind == model.AuditKindClick && target == "" {
			continue
		}
		entry := model.AuditLog{
			Kind:      event.Kind,
			Path:      path,
			Target:    target,
			IP:        ip,
			UserAgent: userAgent,
			Referrer:  referrer,
			CreatedAt: now,
		}
		if user != nil {
			id := user.ID
			entry.UserID = &id
			entry.Username = truncateAuditValue(user.Username, 32)
		}
		h.audit.Record(entry)
		recorded++
	}
	common.Success(c, gin.H{"recorded": recorded})
}

// List returns the audit trail. Only administrators may read it.
func (h *AuditController) List(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil || !user.IsRoot() {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusForbidden, "FORBIDDEN", "Administrator access required"))
		return
	}

	filter := service.AuditFilter{
		Kind:     c.Query("kind"),
		Query:    c.Query("q"),
		Page:     parseAuditPage(c.Query("page"), 1),
		PageSize: parseAuditPage(c.Query("page_size"), 50),
	}
	if filter.PageSize > 200 {
		filter.PageSize = 200
	}
	if filter.Kind != "" && filter.Kind != model.AuditKindPageView &&
		filter.Kind != model.AuditKindClick && filter.Kind != model.AuditKindDownload &&
		filter.Kind != model.AuditKindAPI {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_REQUEST", "Unknown audit kind"))
		return
	}
	if raw := c.Query("user_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_REQUEST", "Invalid user_id"))
			return
		}
		filter.UserID = &id
	}
	if raw := c.Query("from"); raw != "" {
		parsed, ok := parseAuditTime(raw, false)
		if !ok {
			common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_REQUEST", "Invalid from time"))
			return
		}
		filter.From = &parsed
	}
	if raw := c.Query("to"); raw != "" {
		parsed, ok := parseAuditTime(raw, true)
		if !ok {
			common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_REQUEST", "Invalid to time"))
			return
		}
		filter.To = &parsed
	}

	items, total, err := h.audit.ListAudit(filter)
	if err != nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load audit logs"))
		return
	}
	common.Success(c, gin.H{
		"items":     items,
		"total":     total,
		"page":      filter.Page,
		"page_size": filter.PageSize,
	})
}

func parseAuditPage(raw string, fallback int) int {
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}

// parseAuditTime accepts RFC3339 timestamps and plain YYYY-MM-DD dates. A
// date-only "to" is made exclusive of the following day so the whole day is
// included.
func parseAuditTime(raw string, endOfDay bool) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		return parsed.UTC(), true
	}
	parsed, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return time.Time{}, false
	}
	if endOfDay {
		parsed = parsed.Add(24 * time.Hour)
	}
	return parsed.UTC(), true
}

// stripAuditQuery drops the query string and fragment so tokens or search
// terms never reach the audit table.
func stripAuditQuery(raw string) string {
	if cut := strings.IndexAny(raw, "?#"); cut >= 0 {
		raw = raw[:cut]
	}
	return strings.TrimSpace(raw)
}

func truncateAuditValue(raw string, max int) string {
	raw = strings.TrimSpace(raw)
	runes := []rune(raw)
	if len(runes) <= max {
		return raw
	}
	return string(runes[:max])
}
