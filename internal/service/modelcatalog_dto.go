package service

import "time"

// Catalog availability reasons. The frontend translates these; Message is a
// safe English fallback that never contains response bodies or credentials.
const (
	CatalogAvailable    = ""
	CatalogDisabled     = "DISABLED"
	CatalogNoCluster    = "NO_CLUSTER"
	CatalogCRDMissing   = "CRD_MISSING"
	CatalogForbidden    = "FORBIDDEN"
	CatalogUnauthorized = "UNAUTHORIZED"
	CatalogTimeout      = "TIMEOUT"
	CatalogAPIError     = "API_ERROR"
)

// CatalogStatus is shared by the list and detail responses.
type CatalogStatus struct {
	Available         bool      `json:"available"`
	Reason            string    `json:"reason,omitempty"`
	Message           string    `json:"message,omitempty"`
	Retryable         bool      `json:"retryable"`
	Stale             bool      `json:"stale"`
	Warning           string    `json:"warning,omitempty"`
	ProfilesAvailable bool      `json:"profiles_available"`
	GeneratedAt       time.Time `json:"generated_at"`
}

// ModelSummary is one model group (all versions of spec.model).
type ModelSummary struct {
	Model                  string    `json:"model"`
	DisplayName            string    `json:"display_name"`
	Publisher              string    `json:"publisher"`
	PublisherInitials      string    `json:"publisher_initials"`
	Description            string    `json:"description"`
	Architecture           string    `json:"architecture"`
	Quantization           string    `json:"quantization"`
	Task                   string    `json:"task"`
	Department             string    `json:"department"`
	Modality               string    `json:"modality"`
	Evidence               string    `json:"evidence"`
	License                string    `json:"license"`
	Distribution           string    `json:"distribution"`
	Tags                   []string  `json:"tags"`
	Departments            []string  `json:"departments"`
	Modalities             []string  `json:"modalities"`
	Tasks                  []string  `json:"tasks"`
	Distributions          []string  `json:"distributions"`
	UsageBoundary          string    `json:"usage_boundary"`
	StorageStrategy        string    `json:"storage_strategy"`
	LatestVersion          string    `json:"latest_version"`
	VersionCount           int       `json:"version_count"`
	CompatibleProfileCount int       `json:"compatible_profile_count"`
	UsedByCount            int       `json:"used_by_count"`
	Featured               bool      `json:"featured"`
	Runnable               bool      `json:"runnable"`
	Accelerator            string    `json:"accelerator,omitempty"`
	OwnerID                int64     `json:"owner_id,omitempty"`
	Visibility             string    `json:"visibility,omitempty"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`
}

// ModelList is the payload of GET /api/models. Total, VersionTotal and
// ProfileTotal describe the viewer's full scope (public catalog or mine);
// FilteredTotal is the number of entries matching the current search/facets.
type ModelList struct {
	CatalogStatus
	Total         int                     `json:"total"`
	VersionTotal  int                     `json:"version_total"`
	ProfileTotal  int                     `json:"profile_total"`
	FilteredTotal int                     `json:"filtered_total"`
	HasMore       bool                    `json:"has_more"`
	NextCursor    string                  `json:"next_cursor,omitempty"`
	Facets        map[string][]FacetValue `json:"facets,omitempty"`
	Models        []ModelSummary          `json:"models"`
}

// StorageSummary deliberately omits host paths, S3 URIs and credential names.
type StorageSummary struct {
	Strategy       string `json:"strategy"`
	StorageClass   string `json:"storage_class,omitempty"`
	Capacity       string `json:"capacity,omitempty"`
	PathConfigured bool   `json:"path_configured"`
	// URIConfigured reports an S3 location, from storage.s3.uri or from the
	// medrouter.io/prewarm-s3-uri annotation on a prewarmed HostPath version.
	URIConfigured         bool `json:"uri_configured"`
	CredentialsConfigured bool `json:"credentials_configured"`
}

type UsedByRef struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Version   string `json:"version,omitempty"`
}

type EngineSummary struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type ProfileRoleSummary struct {
	Name              string   `json:"name"`
	Vendor            string   `json:"vendor"`
	AcceleratorModels []string `json:"accelerator_models"`
	GPUPerPod         *int     `json:"gpu_per_pod"`
}

type RuntimeProfileSummary struct {
	Name               string               `json:"name"`
	Description        string               `json:"description"`
	Engine             EngineSummary        `json:"engine"`
	Vendor             string               `json:"vendor"`
	AcceleratorModels  []string             `json:"accelerator_models"`
	Architectures      []string             `json:"architectures"`
	Quantizations      []string             `json:"quantizations"`
	ServingMode        string               `json:"serving_mode,omitempty"`
	GPUPerPod          *int                 `json:"gpu_per_pod"`
	Roles              []ProfileRoleSummary `json:"roles"`
	CompatibleVersions []string             `json:"compatible_versions"`
	AssetsResolved     *bool                `json:"assets_resolved"`
	Deprecated         *bool                `json:"deprecated"`
	Drifted            *bool                `json:"drifted"`
	UsedByCount        int                  `json:"used_by_count"`
}

type ModelVersionDetail struct {
	Ref                string         `json:"ref"`
	Version            string         `json:"version"`
	IsLatest           bool           `json:"is_latest"`
	Architecture       string         `json:"architecture"`
	Quantization       string         `json:"quantization"`
	Description        string         `json:"description"`
	Storage            StorageSummary `json:"storage"`
	StorageResolved    *bool          `json:"storage_resolved"`
	InUse              *bool          `json:"in_use"`
	RootPathResolved   bool           `json:"root_path_resolved"`
	UsedBy             []UsedByRef    `json:"used_by"`
	CompatibleProfiles []string       `json:"compatible_profiles"`
	Runnable           bool           `json:"runnable"`
	// FineTunable is true only when this version is runnable and carries a LoRA
	// recipe for at least one known task; the studio hides 微调 otherwise.
	FineTunable bool `json:"fine_tunable"`
	// FineTuneTasks and FineTuneDatasets expose the LoRA recipe so the model
	// page can explain what this version accepts and which datasets it names.
	FineTuneTasks    []string  `json:"finetune_tasks,omitempty"`
	FineTuneDatasets []string  `json:"finetune_datasets,omitempty"`
	Accelerator      string    `json:"accelerator,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
}

// ModelDetail is the payload of GET /api/models/:name.
type ModelDetail struct {
	CatalogStatus
	ModelSummary
	LatestRef          string                  `json:"latest_ref"`
	Versions           []ModelVersionDetail    `json:"versions"`
	CompatibleProfiles []RuntimeProfileSummary `json:"compatible_profiles"`
	UsedBy             []UsedByRef             `json:"used_by"`
	// Overview is the long-form model overview read from a ConfigMap, when one
	// exists and passes model-anchor validation. It is optional: missing or
	// invalid overviews leave this nil and the overview tab shows core fields
	// only. Identity and filter facets are not duplicated here.
	Overview *ModelOverview `json:"overview,omitempty"`
}
