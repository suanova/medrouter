package model

import "time"

// WorkspacePhase mirrors the coarse state of the underlying CubeStack resource.
// The resource remains the source of truth; this column is a projection that
// the list endpoint can serve without hitting the API server.
const (
	WorkspaceCreating  = "creating"
	WorkspaceRunning   = "running"
	WorkspaceStopped   = "stopped"
	WorkspaceFailed    = "failed"
	WorkspaceSucceeded = "succeeded"
	// A fine-tune moves through merging (adapter folded into the base) before
	// its ModelVersion is registered.
	WorkspaceMerging = "merging"
	WorkspaceReady   = "ready"
)

// Workspace is one launched environment derived from a favorite. Regular users
// may hold at most one workspace per kind (notebook, finetune); deployments
// are the exception and are tracked per model version. Workspaces started by
// administrators set AdminExempt=true so the partial unique index on
// (owner_id, kind) does not apply to them.
type Workspace struct {
	ID           int64  `gorm:"primaryKey" json:"id"`
	OwnerID      int64  `gorm:"not null" json:"-"`
	Kind         string `gorm:"size:16;not null" json:"kind"`
	SourceKind   string `gorm:"size:16;not null" json:"source_kind"`
	SourceName   string `gorm:"size:128;not null" json:"source_name"`
	Name         string `gorm:"size:128;not null" json:"name"`
	Namespace    string `gorm:"size:128;not null" json:"namespace"`
	Phase        string `gorm:"size:16;not null" json:"phase"`
	Reason       string `gorm:"size:255" json:"reason,omitempty"`
	Endpoint     string `gorm:"size:512" json:"endpoint,omitempty"`
	Matched      string `gorm:"size:1024" json:"matched"`
	ModelVersion string `gorm:"size:128" json:"model_version,omitempty"` // JSON: resources the backend chose
	Spec         string `gorm:"size:8192" json:"-"`                      // JSON: the CR spec that was requested
	// InvokeKind/InvokePath mirror the ModelVersion's medrouter.io/no-openai
	// annotation. Together they decide whether the deployment appears in
	// 模型试用, which task form it gets, and which upstream path is called; the
	// reconciler keeps them in sync.
	InvokeKind string `gorm:"size:16" json:"-"`
	InvokePath string `gorm:"size:256" json:"-"`
	// AdminExempt marks a row outside the one-per-kind rule. It is set for
	// workspaces started by administrators; the partial unique index only
	// covers rows where it is false.
	AdminExempt bool      `gorm:"not null;default:false" json:"-"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (Workspace) TableName() string { return "workspaces" }
