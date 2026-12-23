package service

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/config"
	"github.com/suanova/medrouter/internal/kube"
)

// Upload registration creates a ModelVersion or Dataset CR pointing at an
// uploaded prefix so the entry appears in the library. Public entries are
// visible to everyone; private entries carry the owner annotation and are only
// exposed to their uploader through the "mine" views.
const (
	RegisterDisabled      = "REGISTRATION_UNAVAILABLE"
	RegisterInvalid       = "INVALID_REGISTRATION"
	RegisterPrivateDenied = "PRIVATE_UPLOAD_NOT_REGISTERED"
	RegisterExists        = "ALREADY_REGISTERED"
	RegisterForbidden     = "REGISTRATION_FORBIDDEN"
)

const (
	annotationVisibility = "medrouter.io/visibility"
	annotationOwnerID    = "medrouter.io/owner-id"
	annotationSource     = "medrouter.io/source"
)

// CatalogRegistrar is the Kubernetes write subset used to publish uploads.
// kube.Client implements it; tests use a fake.
type CatalogRegistrar interface {
	CreateModelVersion(ctx context.Context, name string, labels, annotations map[string]string, spec map[string]any) error
	ModelVersionExists(ctx context.Context, name string) (bool, error)
	CreateDataset(ctx context.Context, name string, labels, annotations map[string]string, spec map[string]any) error
	DatasetExists(ctx context.Context, name string) (bool, error)
	ListOverviewConfigMaps(ctx context.Context) ([]kube.OverviewConfigMap, error)
	CreateOverviewConfigMap(ctx context.Context, name string, labels map[string]string, data map[string]string) error
}

// UploadRegistrar publishes public uploads into the CubeStack catalogs.
type UploadRegistrar struct {
	cluster        CatalogRegistrar
	modelCluster   CatalogRegistrar
	datasetCluster CatalogRegistrar
	bucket         string
	invalidators   []func()
}

func NewUploadRegistrar(cfg *config.Config, cluster CatalogRegistrar) *UploadRegistrar {
	return NewUploadRegistrarWithClusters(cfg, cluster, cluster)
}

// NewUploadRegistrarWithClusters lets model and dataset registrations use the
// API endpoint configured for their respective library. Either may be nil.
func NewUploadRegistrarWithClusters(cfg *config.Config, modelCluster, datasetCluster CatalogRegistrar) *UploadRegistrar {
	if cfg == nil || (modelCluster == nil && datasetCluster == nil) {
		return &UploadRegistrar{}
	}
	bucket := strings.TrimSpace(cfg.S3Bucket)
	if bucket == "" {
		bucket = "medrouter"
	}
	return &UploadRegistrar{
		cluster:        modelCluster,
		modelCluster:   modelCluster,
		datasetCluster: datasetCluster,
		bucket:         bucket,
	}
}

// WithDatasetCluster overrides the client used for dataset registration.
func (r *UploadRegistrar) WithDatasetCluster(cluster CatalogRegistrar) *UploadRegistrar {
	if r != nil && cluster != nil {
		r.datasetCluster = cluster
		if r.cluster == nil {
			r.cluster = cluster
		}
	}
	return r
}

func (r *UploadRegistrar) clusterFor(kind string) CatalogRegistrar {
	if r == nil {
		return nil
	}
	if kind == UploadKindDataset {
		if r.datasetCluster != nil {
			return r.datasetCluster
		}
		return r.cluster
	}
	if r.modelCluster != nil {
		return r.modelCluster
	}
	return r.cluster
}

func (r *UploadRegistrar) Enabled() bool {
	return r != nil && (r.modelCluster != nil || r.datasetCluster != nil || r.cluster != nil)
}

// WithInvalidators registers callbacks that drop catalog caches after a
// successful registration, so the new entry is visible on the next request.
func (r *UploadRegistrar) WithInvalidators(fns ...func()) *UploadRegistrar {
	if r != nil {
		r.invalidators = append(r.invalidators, fns...)
	}
	return r
}

// RegisterRequest describes the catalog metadata entered after uploading.
// Only Name and Kind group the files; the rest are catalog display fields.
type RegisterRequest struct {
	Kind        string
	Visibility  string
	Name        string
	UserID      int64
	DisplayName string
	Description string
	Publisher   string
	License     string
	Task        string
	Tags        string

	// Model fields.
	Architecture string
	Quantization string

	// Dataset fields.
	Format      string
	Size        string
	RecordCount *int64

	// Overview is optional long-form content (usually a README) written to the
	// overview ConfigMap alongside the summary fields.
	Overview string
}

// RegisterReceipt is returned once the CR is created.
type RegisterReceipt struct {
	Kind               string `json:"kind"`
	CatalogName        string `json:"catalog_name"`
	Ref                string `json:"ref,omitempty"`
	Version            string `json:"version"`
	CRName             string `json:"cr_name"`
	Destination        string `json:"destination"`
	OverviewConfigured bool   `json:"overview_configured"`
	Message            string `json:"message,omitempty"`
}

// Register validates metadata and creates the catalog CR. Creation is
// idempotent only in the sense that an existing CR returns 409, so a repeated
// click never overwrites curation done on the cluster.
func (r *UploadRegistrar) Register(ctx context.Context, req RegisterRequest) (*RegisterReceipt, *common.APIError) {
	if !r.Enabled() {
		return nil, common.NewAPIErrorStatus(http.StatusServiceUnavailable, RegisterDisabled,
			"Catalog registration is unavailable: no Kubernetes API is configured")
	}
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	var kindDir string
	switch kind {
	case UploadKindModel:
		kindDir = "models"
	case UploadKindDataset:
		kindDir = "datasets"
	default:
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, RegisterInvalid, "kind must be model or dataset")
	}
	visibility := strings.ToLower(strings.TrimSpace(req.Visibility))
	if visibility == "" {
		visibility = VisibilityPublic
	}
	if visibility != VisibilityPrivate && visibility != VisibilityPublic {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, RegisterInvalid, "visibility must be private or public")
	}
	if visibility == VisibilityPrivate && req.UserID <= 0 {
		return nil, common.NewAPIErrorStatus(http.StatusUnauthorized, "UNAUTHENTICATED", "Private registrations require a signed-in user")
	}
	name, err := NormalizeUploadName(req.Name)
	if err != nil {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, RegisterInvalid, "invalid name: "+err.Error())
	}
	if err := validatePublicStorageName(name, visibility); err != nil {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, RegisterInvalid, err.Error())
	}

	catalogName, version := splitUploadName(name)
	// Private entries live in their uploader's own namespace so two users can
	// use the same display name without leaking or merging into each other.
	resourceName := catalogName
	if visibility == VisibilityPrivate {
		resourceName = fmt.Sprintf("private-%d-%s", req.UserID, catalogName)
	} else if privateResourcePrefix.MatchString(catalogName) {
		// Public names may not impersonate a private owner-scoped resource name.
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, RegisterInvalid, "name uses a reserved private namespace")
	}
	if r.clusterFor(kind) == nil {
		return nil, common.NewAPIErrorStatus(http.StatusServiceUnavailable, RegisterDisabled,
			"Catalog registration is unavailable: no Kubernetes API is configured")
	}
	crName := uploadCRName(kind, resourceName, version)
	if crName == "" {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, RegisterInvalid, "name cannot be converted into a Kubernetes resource name")
	}

	overview := strings.TrimSpace(req.Overview)
	if len(overview) > 64*1024 {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, RegisterInvalid, "overview is too long")
	}
	description := strings.TrimSpace(req.Description)
	if description == "" && overview != "" {
		description = overviewSummary(overview)
	}

	annotations := map[string]string{
		annotationVisibility: visibility,
		annotationSource:     "upload",
	}
	if req.UserID > 0 {
		annotations[annotationOwnerID] = strconv.FormatInt(req.UserID, 10)
	}
	setAnnotation(annotations, annotationDisplayName, req.DisplayName, 200)
	setAnnotation(annotations, annotationPublisher, req.Publisher, 120)
	setAnnotation(annotations, annotationDescription, description, maxDescription)
	setAnnotation(annotations, annotationTask, req.Task, 80)
	setAnnotation(annotations, annotationLicense, req.License, 80)
	if tags := normalizeUploadTags(req.Tags); tags != "" {
		annotations[annotationTags] = tags
	}
	labels := map[string]string{
		"app.kubernetes.io/managed-by": "medrouter",
		"medrouter.io/uploaded":        "true",
	}
	s3URI := fmt.Sprintf("s3://%s/%s/%s", r.bucket, kindDir, name)
	if visibility == VisibilityPrivate {
		s3URI = fmt.Sprintf("s3://%s/%s/private/%d/%s", r.bucket, kindDir, req.UserID, name)
	}

	switch kind {
	case UploadKindModel:
		architecture := strings.TrimSpace(req.Architecture)
		quantization := strings.TrimSpace(req.Quantization)
		if architecture == "" || len(architecture) > 64 {
			return nil, common.NewAPIErrorStatus(http.StatusBadRequest, RegisterInvalid, "architecture is required for a model")
		}
		if quantization == "" || len(quantization) > 64 {
			return nil, common.NewAPIErrorStatus(http.StatusBadRequest, RegisterInvalid, "quantization is required for a model")
		}
		spec := map[string]any{
			"model":        resourceName,
			"version":      version,
			"architecture": architecture,
			"quantization": quantization,
			"storage": map[string]any{
				"strategy": "S3",
				"s3":       map[string]any{"uri": s3URI},
			},
		}
		if err := r.clusterFor(kind).CreateModelVersion(ctx, crName, labels, annotations, spec); err != nil {
			return nil, registerAPIError(err)
		}
	case UploadKindDataset:
		format := strings.TrimSpace(req.Format)
		if format == "" || len(format) > 40 {
			return nil, common.NewAPIErrorStatus(http.StatusBadRequest, RegisterInvalid, "format is required for a dataset")
		}
		spec := map[string]any{
			"dataset": resourceName,
			"version": version,
			"format":  format,
			"storage": map[string]any{
				"strategy": "S3",
				"s3":       map[string]any{"uri": s3URI},
			},
		}
		if size := strings.TrimSpace(req.Size); size != "" {
			if len(size) > 32 {
				return nil, common.NewAPIErrorStatus(http.StatusBadRequest, RegisterInvalid, "size is too long")
			}
			spec["size"] = size
		}
		if req.RecordCount != nil && *req.RecordCount > 0 {
			spec["recordCount"] = *req.RecordCount
		}
		if err := r.clusterFor(kind).CreateDataset(ctx, crName, labels, annotations, spec); err != nil {
			return nil, registerAPIError(err)
		}
	}

	overviewConfigured := r.ensureOverview(ctx, kind, resourceName, req.DisplayName, description, overview)
	for _, fn := range r.invalidators {
		if fn != nil {
			fn()
		}
	}

	return &RegisterReceipt{
		Kind:               kind,
		CatalogName:        catalogName,
		Ref:                resourceName,
		Version:            version,
		CRName:             crName,
		Destination:        fmt.Sprintf("%s/%s", kindDir, name),
		OverviewConfigured: overviewConfigured,
		Message:            "Registered in the catalog",
	}, nil
}

// overviewSummary derives a short catalog description from a README when the
// uploader left the summary field empty. Headings and fenced code are skipped.
func overviewSummary(readme string) string {
	inFence := false
	for _, raw := range strings.Split(readme, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimLeft(line, "-*#> ")
		if line == "" {
			continue
		}
		if runes := []rune(line); len(runes) > 280 {
			line = string(runes[:280])
		}
		return line
	}
	return ""
}

// ensureOverview writes the matching overview ConfigMap on first registration.
// An existing overview anchored to the same model/dataset is left untouched so
// curated prose is never overwritten by a later upload.
func (r *UploadRegistrar) ensureOverview(ctx context.Context, kind, anchor, displayName, description, readme string) bool {
	cluster := r.clusterFor(kind)
	if cluster == nil {
		return false
	}
	existing, err := cluster.ListOverviewConfigMaps(ctx)
	if err != nil {
		log.Printf("WARN upload: list overview configmaps failed: %v", err)
		return false
	}
	for _, cm := range existing {
		body, ok := cm.OverviewBody()
		if !ok {
			continue
		}
		if kind == UploadKindModel {
			var probe struct {
				Model string `yaml:"model"`
			}
			if yaml.Unmarshal([]byte(body), &probe) == nil && probe.Model == anchor {
				return true
			}
		} else {
			var probe struct {
				Dataset string `yaml:"dataset"`
			}
			if yaml.Unmarshal([]byte(body), &probe) == nil && probe.Dataset == anchor {
				return true
			}
		}
	}

	text := strings.TrimSpace(description)
	if text == "" {
		text = strings.TrimSpace(displayName)
	}
	if text == "" {
		text = anchor
	}
	var body []byte
	if kind == UploadKindModel {
		body, err = yaml.Marshal(ModelOverview{Model: anchor, Description: text, Readme: readme})
	} else {
		body, err = yaml.Marshal(DatasetOverview{Dataset: anchor, Description: text, Readme: readme})
	}
	if err != nil {
		log.Printf("WARN upload: marshal overview failed: %v", err)
		return false
	}
	name := overviewConfigMapName(kind, anchor)
	if name == "" {
		return false
	}
	labels := map[string]string{
		"app.kubernetes.io/managed-by": "medrouter",
		"medrouter.io/overview":        "true",
	}
	if err := cluster.CreateOverviewConfigMap(ctx, name, labels, map[string]string{
		kube.OverviewOverviewKey: string(body),
	}); err != nil {
		var status *kube.StatusError
		if errors.As(err, &status) && status.Status == http.StatusConflict {
			log.Printf("WARN upload: overview configmap name %s is already used by an unrelated configmap", name)
			return false
		}
		log.Printf("WARN upload: create overview configmap failed: %v", err)
		return false
	}
	return true
}

func overviewConfigMapName(kind, catalogName string) string {
	base := dnsSlugFull(catalogName)
	if base == "" {
		return ""
	}
	prefix := "overview-model-"
	if kind == UploadKindDataset {
		prefix = "overview-dataset-"
	}
	// Always suffix with a hash of the original name: "foo.bar" and "foo-bar"
	// slug identically and must not share one overview ConfigMap.
	sum := sha1.Sum([]byte(catalogName))
	suffix := hex.EncodeToString(sum[:4])
	maxBase := 200 - len(prefix) - len(suffix) - 1
	if len(base) > maxBase {
		base = strings.TrimRight(base[:maxBase], "-")
	}
	return prefix + base + "-" + suffix
}

func setAnnotation(dst map[string]string, key, value string, max int) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	if runes := []rune(value); len(runes) > max {
		value = string(runes[:max])
	}
	dst[key] = value
}

var uploadTagSeparator = regexp.MustCompile(`[,，\s]+`)

func normalizeUploadTags(raw string) string {
	parts := uploadTagSeparator.Split(strings.TrimSpace(raw), -1)
	seen := map[string]bool{}
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" || seen[strings.ToLower(part)] {
			continue
		}
		if runes := []rune(part); len(runes) > maxTagLength {
			part = string(runes[:maxTagLength])
		}
		seen[strings.ToLower(part)] = true
		out = append(out, part)
		if len(out) == maxTagCount {
			break
		}
	}
	return strings.Join(out, ",")
}

// splitUploadName derives (catalogName, version) from the upload destination.
// "qwen3-8b/v1" becomes ("qwen3-8b", "v1"); a single segment uses v1.0.0.
func splitUploadName(name string) (string, string) {
	segments := strings.Split(name, "/")
	if len(segments) == 1 {
		return name, "v1.0.0"
	}
	version := segments[len(segments)-1]
	catalogName := strings.Join(segments[:len(segments)-1], "-")
	if strings.TrimSpace(catalogName) == "" {
		catalogName = name
	}
	if strings.TrimSpace(version) == "" {
		version = "v1.0.0"
	}
	return catalogName, version
}

var dnsInvalidChars = regexp.MustCompile(`[^a-z0-9-]+`)

func uploadCRName(kind, catalogName, version string) string {
	raw := catalogName + "-" + version
	base := dnsSlugFull(raw)
	if base == "" {
		return ""
	}
	prefix := "model-"
	if kind == UploadKindDataset {
		prefix = "dataset-"
	}
	if len(prefix)+len(base) <= 200 {
		return prefix + base
	}
	// Hash the full catalog name and version before truncating, otherwise two
	// long names that share a prefix collapse onto the same CR name.
	sum := sha1.Sum([]byte(raw))
	suffix := hex.EncodeToString(sum[:4])
	maxBase := 200 - len(prefix) - len(suffix) - 1
	if len(base) > maxBase {
		base = strings.TrimRight(base[:maxBase], "-")
	}
	return prefix + base + "-" + suffix
}

func dnsSlugFull(raw string) string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	slug := dnsInvalidChars.ReplaceAllString(lower, "-")
	for strings.Contains(slug, "--") {
		slug = strings.ReplaceAll(slug, "--", "-")
	}
	return strings.Trim(slug, "-")
}

func dnsSlug(raw string) string {
	slug := dnsSlugFull(raw)
	if len(slug) > 180 {
		slug = strings.TrimRight(slug[:180], "-")
	}
	return slug
}

var privateResourcePrefix = regexp.MustCompile(`(?i)^private-[0-9]+-`)

func registerAPIError(err error) *common.APIError {
	var status *kube.StatusError
	if errors.As(err, &status) {
		switch status.Status {
		case http.StatusConflict:
			return common.NewAPIErrorStatus(http.StatusConflict, RegisterExists, "This version is already registered")
		case http.StatusForbidden:
			return common.NewAPIErrorStatus(http.StatusForbidden, RegisterForbidden, "The cluster refused permission to create catalog entries")
		case http.StatusUnauthorized:
			return common.NewAPIErrorStatus(http.StatusBadGateway, CatalogUnauthorized, "The cluster rejected the service account")
		case http.StatusNotFound:
			return common.NewAPIErrorStatus(http.StatusServiceUnavailable, CatalogCRDMissing, "The CubeStack CRD is not installed")
		}
		if status.Retryable {
			return common.NewAPIErrorStatus(http.StatusServiceUnavailable, "CLUSTER_UNAVAILABLE", "The cluster API is unavailable")
		}
	}
	return common.NewAPIErrorStatus(http.StatusBadGateway, "REGISTRATION_FAILED", "The catalog entry could not be created")
}
