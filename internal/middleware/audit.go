package middleware

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/suanova/medrouter/internal/model"
	"github.com/suanova/medrouter/internal/service"
)

// AuditRequests records one audit row per API request, classifying file
// downloads separately from other API calls. Page views and clicks come from
// the browser beacon. Query strings are never stored, because URLs may carry
// tokens; only the path is kept.
func AuditRequests(sessions *service.SessionService, apiPrefix string, auditor *service.AuditService) gin.HandlerFunc {
	prefix := strings.TrimRight(apiPrefix, "/")
	eventsPath := prefix + "/audit/events"
	return func(c *gin.Context) {
		if auditor == nil {
			c.Next()
			return
		}
		path := c.Request.URL.Path
		method := c.Request.Method
		if method == http.MethodOptions || !isAuditedAPIRequest(path, prefix) {
			c.Next()
			return
		}
		// The browser beacon endpoint turns page views and clicks into rows
		// itself; logging the beacon request as an API call would double count.
		if method == http.MethodPost && path == eventsPath {
			c.Next()
			return
		}

		start := time.Now()
		c.Next()

		user := CurrentUser(c)
		if user == nil && sessions != nil {
			if token, err := c.Cookie(sessions.CookieName()); err == nil {
				if resolved, _, apiErr := sessions.Resolve(token); apiErr == nil {
					user = resolved
				}
			}
		}
		entry := model.AuditLog{
			Kind:       auditKindForRequest(method, path),
			Method:     auditMethod(method),
			Path:       truncateAudit(path, 512),
			Status:     c.Writer.Status(),
			DurationMs: time.Since(start).Milliseconds(),
			IP:         truncateAudit(c.ClientIP(), 64),
			UserAgent:  truncateAudit(c.Request.UserAgent(), 255),
			CreatedAt:  time.Now().UTC(),
		}
		if user != nil {
			id := user.ID
			entry.UserID = &id
			entry.Username = truncateAudit(user.Username, 32)
		}
		auditor.Record(entry)
	}
}

func isAuditedAPIRequest(path, prefix string) bool {
	if prefix == "" {
		return strings.HasPrefix(path, "/")
	}
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

func auditKindForRequest(method, path string) string {
	if method == http.MethodGet && strings.HasSuffix(path, "/download") {
		return model.AuditKindDownload
	}
	return model.AuditKindAPI
}

// auditMethod bounds the stored method to the audit_logs.method column width:
// HTTP allows any token on the request line, and an overlong method would make
// the insert fail.
func auditMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodConnect,
		http.MethodOptions, http.MethodTrace:
		return method
	default:
		return "OTHER"
	}
}

func truncateAudit(raw string, max int) string {
	raw = strings.TrimSpace(raw)
	runes := []rune(raw)
	if len(runes) <= max {
		return raw
	}
	return string(runes[:max])
}
