package service

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/suanova/medrouter/internal/config"
	"github.com/suanova/medrouter/internal/kube"
	"gopkg.in/yaml.v3"
)

const (
	defaultCatalogTTL     = 30 * time.Second
	defaultCatalogTimeout = 5 * time.Second
	negativeCatalogTTL    = 10 * time.Second
	crdMissingCatalogTTL  = 60 * time.Second
	minCatalogTTL         = time.Second

	// prewarmS3Annotation records where the prewarmer copied this version's
	// artifacts from. HostPath versions still serve from the node, but the
	// annotation gives the portal an S3 location to browse and download.
	prewarmS3Annotation = "medrouter.io/prewarm-s3-uri"
)

func prewarmS3URI(annotations map[string]string) string {
	return strings.TrimSpace(annotations[prewarmS3Annotation])
}

// catalogSnapshot is an immutable view of one refresh attempt.
type catalogSnapshot struct {
	list      *ModelList
	mvs       []kube.ModelVersion
	profiles  []kube.RuntimeProfile
	overviews map[string]*ModelOverview // model -> parsed, validated overview
	fetchedAt time.Time
	expiresAt time.Time
	available bool
}

// ModelCatalog caches raw CubeStack resources and projects them per request.
// The cache is process-local: several MedRouter replicas each read the API
// independently, which is cheap because the CRDs are small.
type ModelCatalog struct {
	source  kube.Source
	ttl     time.Duration
	timeout time.Duration
	now     func() time.Time

	mu       sync.Mutex
	current  *catalogSnapshot
	lastGood *catalogSnapshot

	refreshMu sync.Mutex
	lastLog   string
}

func NewModelCatalog(cfg *config.Config, source kube.Source) *ModelCatalog {
	ttl := cfg.ModelLibraryCacheTTL
	if ttl < minCatalogTTL {
		ttl = defaultCatalogTTL
	}
	timeout := cfg.ModelLibraryTimeout
	if timeout <= 0 {
		timeout = defaultCatalogTimeout
	}
	return &ModelCatalog{
		source:  source,
		ttl:     ttl,
		timeout: timeout,
		now:     time.Now,
	}
}

// Invalidate drops the cached snapshot so the next read observes recent
// cluster writes (for example a model registered right after upload).
func (c *ModelCatalog) Invalidate() {
	c.refreshMu.Lock()
	defer c.refreshMu.Unlock()
	c.mu.Lock()
	c.current = nil
	c.mu.Unlock()
}

// List returns the public catalog, refreshing it when the TTL expires.
func (c *ModelCatalog) List(ctx context.Context) *ModelList {
	return c.ListFor(ctx, 0, false)
}

// ListFor projects the catalog for one viewer. The shared catalog hides
// private entries; mine returns only entries owned by viewerID, including
// private uploads.
func (c *ModelCatalog) ListFor(ctx context.Context, viewerID int64, mine bool) *ModelList {
	snap := c.snapshot(ctx)
	if !snap.available {
		return snap.list
	}
	return filterModelList(snap.list, snap.mvs, snap.profiles, viewerID, mine)
}

// Detail returns the expanded public model and whether ref exists.
func (c *ModelCatalog) Detail(ctx context.Context, ref string) (*ModelDetail, bool) {
	return c.DetailFor(ctx, ref, 0)
}

// DetailFor expands a model visible to viewerID: public entries plus that
// viewer's private entries. When the catalog is unavailable the returned detail
// carries the availability status and found is false.
func (c *ModelCatalog) DetailFor(ctx context.Context, ref string, viewerID int64) (*ModelDetail, bool) {
	snap := c.snapshot(ctx)
	if !snap.available {
		return &ModelDetail{CatalogStatus: snap.list.CatalogStatus}, false
	}
	mvs := filterModelVersionsForViewer(snap.mvs, viewerID)
	base := &ModelList{CatalogStatus: snap.list.CatalogStatus}
	detail, ok := BuildModelDetail(base, mvs, snap.profiles, ref)
	if !ok {
		return nil, false
	}
	if ov := snap.overviews[detail.Model]; ov != nil && ov.Valid {
		detail.Overview = ov
	}
	return detail, true
}

// CanAccessVersion reports whether viewerID may browse a model version's
// files. An unavailable catalog returns true so the file browser can surface
// the catalog availability error instead of a misleading 404.
func (c *ModelCatalog) CanAccessVersion(ctx context.Context, name, versionRef string, viewerID int64) bool {
	snap := c.snapshot(ctx)
	if !snap.available {
		return true
	}
	group, ok := findGroup(groupModelVersions(filterModelVersionsForViewer(snap.mvs, viewerID)), name)
	if !ok {
		return false
	}
	if ref := strings.TrimSpace(versionRef); ref != "" {
		for _, version := range group.versions {
			if version.Metadata.Name == ref || version.Spec.Version == ref {
				return true
			}
		}
		return false
	}
	return true
}

// ResolveVersionStorage resolves one ModelVersion for the file browser. It
// returns the raw storage block (only inside the API process; it is never
// serialized), whether the version exists, and the catalog status so the caller
// can tell a missing model from an unavailable catalog.
//
// versionRef may be a ModelVersion metadata.name, a spec.version, or empty for
// the latest version of the group.
func (c *ModelCatalog) ResolveVersionStorage(ctx context.Context, name, versionRef string) (VersionStorage, bool, StorageStatus) {
	return c.ResolveVersionStorageFor(ctx, name, versionRef, 0)
}

// ResolveVersionStorageFor resolves a version from the same viewer-filtered
// version set used by the catalog list/detail. This guarantees the file browser
// can never fall back to a private version that happens to be newest.
func (c *ModelCatalog) ResolveVersionStorageFor(ctx context.Context, name, versionRef string, viewerID int64) (VersionStorage, bool, StorageStatus) {
	snap := c.snapshot(ctx)
	status := StorageStatus{
		Available: snap.list.Available,
		Reason:    snap.list.Reason,
		Message:   snap.list.Message,
		Retryable: snap.list.Retryable,
	}
	if !snap.available {
		return VersionStorage{}, false, status
	}

	group, ok := findGroup(groupModelVersions(filterModelVersionsForViewer(snap.mvs, viewerID)), name)
	if !ok {
		return VersionStorage{}, false, status
	}

	chosen := group.versions[0]
	if ref := strings.TrimSpace(versionRef); ref != "" {
		found := false
		for _, version := range group.versions {
			if version.Metadata.Name == ref || version.Spec.Version == ref {
				chosen = version
				found = true
				break
			}
		}
		if !found {
			return VersionStorage{}, false, status
		}
	}

	// A prewarmed HostPath version points at S3 through the annotation. When
	// both are present, the annotation wins: it is the copy the prewarmer
	// actually populated, so it is the authoritative browsable location.
	uri := s3URI(chosen.Spec.Storage.S3)
	if prewarm := prewarmS3URI(chosen.Metadata.Annotations); prewarm != "" {
		uri = prewarm
	}

	return VersionStorage{
		Ref:      chosen.Metadata.Name,
		Version:  chosen.Spec.Version,
		Strategy: chosen.Spec.Storage.Strategy,
		S3URI:    uri,
		Private:  catalogVisibility(chosen.Metadata.Annotations) == VisibilityPrivate,
	}, true, status
}

// PublicDestinationOwner reports whether a public upload destination already
// exists as a catalog version and whether it belongs to userID.
func (c *ModelCatalog) PublicDestinationOwner(ctx context.Context, name string, userID int64) (bool, bool) {
	snap := c.snapshot(ctx)
	if !snap.available {
		return false, false
	}
	catalogName, version := splitUploadName(name)
	for _, mv := range snap.mvs {
		if catalogVisibility(mv.Metadata.Annotations) != VisibilityPublic {
			continue
		}
		if strings.EqualFold(mv.Spec.Model, catalogName) && mv.Spec.Version == version {
			owner := catalogOwnerID(mv.Metadata.Annotations)
			return true, owner > 0 && owner == userID
		}
	}
	return false, false
}

// ModelArtifact is the identifying information the studio needs to deploy or
// derive from one model version.
type ModelArtifact struct {
	Name         string
	Model        string
	Architecture string
	Quantization string
	Storage      kube.ModelStorage
	// Adapter is the LoRA adapter directory relative to Storage, when this
	// version is a fine-tune rather than a standalone model.
	Adapter string
	// Runnable gates one-click deploy and fine-tune. It comes from the
	// medrouter.io/runnable annotation on the chosen ModelVersion.
	Runnable    bool
	Accelerator string
	// Annotations are the ModelVersion's metadata annotations, used to decide
	// whether the deployed version is offered in 模型试用.
	Annotations map[string]string
}

// Artifact resolves a model or a specific ModelVersion name. When given a model
// name it picks the newest version.
func (c *ModelCatalog) Artifact(ctx context.Context, ref string) (ModelArtifact, bool) {
	snap := c.snapshot(ctx)
	if !snap.available {
		return ModelArtifact{}, false
	}
	var match *kube.ModelVersion
	for i := range snap.mvs {
		if snap.mvs[i].Metadata.Name == ref {
			match = &snap.mvs[i]
			break
		}
	}
	if match == nil {
		for i := range snap.mvs {
			version := &snap.mvs[i]
			if version.Spec.Model != ref {
				continue
			}
			if match == nil || version.Metadata.CreationTimestamp.After(match.Metadata.CreationTimestamp) {
				match = version
			}
		}
	}
	if match == nil {
		return ModelArtifact{}, false
	}
	return ModelArtifact{
		Name:         match.Metadata.Name,
		Model:        match.Spec.Model,
		Architecture: match.Spec.Architecture,
		Quantization: match.Spec.Quantization,
		Storage:      match.Spec.Storage,
		Adapter:      match.Metadata.Annotations["medrouter.io/lora-adapter"],
		Runnable:     annotationBool(match.Metadata.Annotations, annotationRunnable),
		Accelerator:  annotationText(match.Metadata.Annotations, annotationAccelerator, 40),
		Annotations:  match.Metadata.Annotations,
	}, true
}

// Profiles returns the runtime profiles, newest snapshot first, for matching a
// model against an engine.
func (c *ModelCatalog) Profiles(ctx context.Context) []kube.RuntimeProfile {
	snap := c.snapshot(ctx)
	if !snap.available {
		return nil
	}
	return snap.profiles
}

// StorageOf returns the storage block of the first version representing a
// model. The studio uses it to mount base weights for fine-tuning; it is not
// part of the public API shape.
func (c *ModelCatalog) StorageOf(ctx context.Context, model string) (kube.ModelStorage, bool) {
	snap := c.snapshot(ctx)
	if !snap.available {
		return kube.ModelStorage{}, false
	}
	for _, version := range snap.mvs {
		if version.Spec.Model == model || version.Metadata.Name == model {
			return version.Spec.Storage, true
		}
	}
	return kube.ModelStorage{}, false
}

func (c *ModelCatalog) snapshot(ctx context.Context) *catalogSnapshot {
	now := c.now()
	c.mu.Lock()
	current := c.current
	c.mu.Unlock()
	if current != nil && now.Before(current.expiresAt) {
		return current
	}

	// One refresh at a time; readers that missed the double-check wait for the
	// result instead of stampeding the API.
	c.refreshMu.Lock()
	defer c.refreshMu.Unlock()

	now = c.now()
	c.mu.Lock()
	current = c.current
	c.mu.Unlock()
	if current != nil && now.Before(current.expiresAt) {
		return current
	}

	fresh := c.fetch(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()

	if fresh.available {
		c.current = fresh
		c.lastGood = fresh
		c.logState("", "")
		return fresh
	}

	reason := fresh.list.Reason
	if c.lastGood != nil && now.Sub(c.lastGood.fetchedAt) <= c.staleWindow() {
		stale := *c.lastGood
		stale.list = copyList(c.lastGood.list)
		stale.list.Stale = true
		stale.list.Warning = catalogMessage(reason)
		stale.list.GeneratedAt = c.lastGood.list.GeneratedAt
		stale.available = true
		stale.expiresAt = now.Add(c.negativeTTL(reason))
		c.current = &stale
		c.logState(reason, catalogMessage(reason))
		return &stale
	}

	c.current = fresh
	c.logState(reason, catalogMessage(reason))
	return fresh
}

func (c *ModelCatalog) fetch(ctx context.Context) *catalogSnapshot {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	var (
		mvs      []kube.ModelVersion
		profiles []kube.RuntimeProfile
		ovModels []kube.OverviewConfigMap
		mvErr    error
		profErr  error
		ovErr    error
		wg       sync.WaitGroup
	)
	wg.Add(3)
	go func() {
		defer wg.Done()
		mvs, mvErr = c.source.ListModelVersions(ctx)
	}()
	go func() {
		defer wg.Done()
		profiles, profErr = c.source.ListRuntimeProfiles(ctx)
	}()
	go func() {
		defer wg.Done()
		if os, ok := c.source.(kube.OverviewSource); ok {
			ovModels, ovErr = os.ListOverviewConfigMaps(ctx)
		}
	}()
	wg.Wait()

	now := c.now()
	if mvErr != nil {
		reason, retryable := statusFromError(mvErr)
		status := CatalogStatus{
			Available:         false,
			Reason:            reason,
			Message:           catalogMessage(reason),
			Retryable:         retryable,
			ProfilesAvailable: false,
			GeneratedAt:       now.UTC(),
		}
		return &catalogSnapshot{
			list: &ModelList{
				CatalogStatus: status,
				Models:        []ModelSummary{},
			},
			fetchedAt: now,
			expiresAt: now.Add(c.negativeTTL(reason)),
		}
	}

	list := BuildCatalogList(mvs, profiles, profErr, now)
	return &catalogSnapshot{
		list:      list,
		mvs:       mvs,
		profiles:  profiles,
		overviews: buildOverviews(ovModels, mvs, ovErr, now),
		fetchedAt: now,
		expiresAt: now.Add(c.ttl),
		available: true,
	}
}

// buildOverviews indexes overview ConfigMaps by ModelVersion spec.model, keeping
// only those that match an existing model and pass anchor validation. The
// matching must be exact (model strong-validation). Overview errors are not
// fatal; at worst overviews is empty and the overview tab shows core fields.
func buildOverviews(cms []kube.OverviewConfigMap, mvs []kube.ModelVersion, ovErr error, now time.Time) map[string]*ModelOverview {
	out := map[string]*ModelOverview{}
	if ovErr != nil {
		return out
	}
	modelSet := map[string]struct{}{}
	for _, mv := range mvs {
		modelSet[mv.Spec.Model] = struct{}{}
	}
	for _, cm := range cms {
		body, ok := cm.OverviewBody()
		if !ok {
			continue
		}
		// The model anchor is unknown until parsed; we still need the model name
		// to index. Parse returns the anchored ModelOverview, so synthesize a
		// candidate by attempting parse with each known model would be wrong.
		// Instead, the body's own model field decides the key; if it matches a
		// known model we accept, otherwise it is dropped (INVALID_MODEL_OVERVIEW).
		var probe struct {
			Model string `yaml:"model"`
		}
		_ = yaml.Unmarshal([]byte(body), &probe)
		if probe.Model == "" {
			continue
		}
		if _, known := modelSet[probe.Model]; !known {
			continue
		}
		ov, err := ParseModelOverview(body, probe.Model)
		if err != nil || !ov.Valid {
			continue
		}
		out[probe.Model] = ov
	}
	return out
}

func (c *ModelCatalog) staleWindow() time.Duration {
	window := 5 * c.ttl
	if window < time.Minute {
		window = time.Minute
	}
	return window
}

func (c *ModelCatalog) negativeTTL(reason string) time.Duration {
	if reason == CatalogCRDMissing {
		return crdMissingCatalogTTL
	}
	if c.ttl < negativeCatalogTTL {
		return c.ttl
	}
	return negativeCatalogTTL
}

func (c *ModelCatalog) logState(reason, message string) {
	key := reason + "|" + message
	if key == c.lastLog {
		return
	}
	c.lastLog = key
	if reason == "" {
		log.Printf("model catalog: available")
		return
	}
	log.Printf("WARN model catalog unavailable reason=%s message=%q", reason, message)
}

func copyList(in *ModelList) *ModelList {
	if in == nil {
		return &ModelList{Models: []ModelSummary{}}
	}
	out := *in
	out.Models = append([]ModelSummary(nil), in.Models...)
	return &out
}
