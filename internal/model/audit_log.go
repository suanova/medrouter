package model

import "time"

// Audit event kinds. Page views and clicks are reported by the browser, while
// downloads and API calls are recorded server-side from the request itself.
const (
	AuditKindPageView = "page_view"
	AuditKindClick    = "click"
	AuditKindDownload = "download"
	AuditKindAPI      = "api"
)

// AuditLog is one request-level usage record. Username is a snapshot taken at
// event time so the row stays readable after an account is removed or renamed.
// Query strings are never stored because they can carry tokens.
type AuditLog struct {
	ID         uint64    `gorm:"primaryKey" json:"id"`
	Kind       string    `gorm:"size:16;not null;index" json:"kind"`
	UserID     *int64    `gorm:"index" json:"user_id"`
	Username   string    `gorm:"size:32" json:"username"`
	Method     string    `gorm:"size:8" json:"method"`
	Path       string    `gorm:"size:512;not null;index" json:"path"`
	Target     string    `gorm:"size:255" json:"target"`
	Status     int       `json:"status"`
	DurationMs int64     `json:"duration_ms"`
	IP         string    `gorm:"size:64" json:"ip"`
	UserAgent  string    `gorm:"size:255" json:"user_agent"`
	Referrer   string    `gorm:"size:512" json:"referrer"`
	CreatedAt  time.Time `gorm:"index" json:"created_at"`
}

func (AuditLog) TableName() string { return "audit_logs" }
