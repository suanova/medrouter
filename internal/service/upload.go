package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/config"
	"github.com/suanova/medrouter/internal/model"
	"github.com/suanova/medrouter/internal/s3"
)

// Stable upload codes. The frontend owns the localized text.
const (
	UploadDisabled = "UPLOAD_DISABLED"
	UploadInvalid  = "INVALID_UPLOAD"
	UploadTooLarge = "FILE_TOO_LARGE"
)

const (
	UploadKindModel   = "model"
	UploadKindDataset = "dataset"

	VisibilityPrivate = "private"
	VisibilityPublic  = "public"
)

// UploadStore is the S3 subset the upload service needs. An interface keeps
// handler and service tests free of a real object store.
type UploadStore interface {
	Upload(ctx context.Context, body io.Reader, opts s3.UploadOptions) (s3.UploadResult, error)
}

// The optional capabilities below are provided by the real S3 client and used
// by "我的上传" for download links and private-file deletion.
type uploadPresignStore interface {
	PresignGet(ctx context.Context, bucket, key string, ttl time.Duration) (string, error)
}

type uploadDeleteStore interface {
	DeleteObject(ctx context.Context, bucket, key string) error
}

type uploadHeadStore interface {
	Head(ctx context.Context, bucket, key string) (s3.Object, error)
}

// PublicDestinationGuard reports whether a public destination name already
// exists in the catalog and whether it belongs to userID. It lets uploads
// refuse to overwrite versions registered by another account or curated
// outside MedRouter.
type PublicDestinationGuard func(ctx context.Context, kind, name string, userID int64) (exists bool, owned bool)

// UploadStatus is the payload of GET /api/uploads/status.
type UploadStatus struct {
	Enabled          bool   `json:"enabled"`
	DirectUpload     bool   `json:"direct_upload"`
	MaxBytes         int64  `json:"max_bytes"`
	MultipartSize    int64  `json:"multipart_size"`
	MultipartThreads int    `json:"multipart_threads"`
	PrivatePrefix    string `json:"private_layout"`
	PublicPrefix     string `json:"public_layout"`
}

// UploadRequest describes one file upload. Path is the path inside the model
// or dataset directory; Name is that directory's relative prefix.
type UploadRequest struct {
	Kind        string
	Visibility  string
	UserID      int64
	Name        string
	Path        string
	ContentType string
	Size        int64
	Body        io.Reader
}

// UploadReceipt is returned after one stored object. Bucket and full S3 key
// stay server-side, matching the file browser's convention.
type UploadReceipt struct {
	Kind       string `json:"kind"`
	Visibility string `json:"visibility"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	Size       int64  `json:"size"`
	Parts      int    `json:"parts"`
	ETag       string `json:"etag,omitempty"`
}

// UploadService streams uploads into S3 with bounded multipart parallelism.
// A nil store reports UPLOAD_DISABLED.
type UploadService struct {
	store       UploadStore
	bucket      string
	partSize    int64
	threads     int
	maxBytes    int64
	presignTTL  time.Duration
	publicGuard PublicDestinationGuard
}

// NewUploadService builds the upload service from configuration. It shares the
// S3 client with the file browser; when S3 is disabled the store is nil.
func NewUploadService(cfg *config.Config, store UploadStore) *UploadService {
	if store == nil || cfg == nil {
		return &UploadService{}
	}
	partSize := cfg.UploadMultipartSize
	if partSize <= 0 {
		partSize = s3.MaxUploadPartSize
	}
	if partSize < s3.MinUploadPartSize {
		partSize = s3.MinUploadPartSize
	}
	if partSize > s3.MaxUploadPartSize {
		partSize = s3.MaxUploadPartSize
	}
	threads := cfg.UploadMultipartThreads
	if threads <= 0 {
		threads = s3.MaxUploadThreads
	}
	if threads > s3.MaxUploadThreads {
		threads = s3.MaxUploadThreads
	}
	bucket := strings.TrimSpace(cfg.S3Bucket)
	if bucket == "" {
		bucket = "medrouter"
	}
	presignTTL := cfg.S3PresignTTL
	if presignTTL <= 0 {
		presignTTL = 10 * time.Minute
	}
	return &UploadService{
		store:      store,
		bucket:     bucket,
		partSize:   partSize,
		threads:    threads,
		maxBytes:   cfg.UploadMaxBytes,
		presignTTL: presignTTL,
	}
}

// WithPublicDestinationGuard installs the catalog ownership check used before
// writing to a public destination.
func (s *UploadService) WithPublicDestinationGuard(guard PublicDestinationGuard) *UploadService {
	if s != nil {
		s.publicGuard = guard
	}
	return s
}

// Enabled reports whether uploads can be stored.
func (s *UploadService) Enabled() bool { return s != nil && s.store != nil }

// Status reports the upload limits to the UI.
func (s *UploadService) Status() UploadStatus {
	if !s.Enabled() {
		return UploadStatus{Enabled: false}
	}
	return UploadStatus{
		Enabled:          true,
		DirectUpload:     s.DirectEnabled(),
		MaxBytes:         s.maxBytes,
		MultipartSize:    s.partSize,
		MultipartThreads: s.threads,
		PrivatePrefix:    "<models|datasets>/private/<userId>/<name>/<path>",
		PublicPrefix:     "<models|datasets>/<name>/<path>",
	}
}

// MaxBytes is the per-file upload ceiling; 0 means unlimited.
func (s *UploadService) MaxBytes() int64 {
	if s == nil {
		return 0
	}
	return s.maxBytes
}

// NormalizeUploadName validates and normalizes the destination name shared by
// uploads, direct uploads and registration.
func NormalizeUploadName(raw string) (string, error) {
	if strings.HasSuffix(strings.TrimSpace(raw), "/") {
		return "", errors.New("invalid name")
	}
	name, err := normalizeRelative(raw, false)
	if err != nil {
		return "", err
	}
	if len(name) > 512 {
		return "", errors.New("name is too long")
	}
	return name, nil
}

func validatePublicStorageName(name, visibility string) error {
	if visibility != VisibilityPublic {
		return nil
	}
	first := name
	if idx := strings.Index(name, "/"); idx >= 0 {
		first = name[:idx]
	}
	if strings.EqualFold(first, "private") || privateResourcePrefix.MatchString(first) {
		return errors.New("public uploads cannot use the reserved private namespace")
	}
	return nil
}

// UploadKey builds the S3 key for one file. Private uploads are namespaced by
// the caller's numeric user id so one account can never overwrite another's.
func UploadKey(kind, visibility string, userID int64, name, filePath string) (string, error) {
	dir, err := uploadDir(kind)
	if err != nil {
		return "", err
	}
	if strings.EqualFold(strings.TrimSpace(visibility), VisibilityPrivate) {
		if userID <= 0 {
			return "", errors.New("a private upload needs a signed-in user")
		}
		return fmt.Sprintf("%s/private/%d/%s/%s", dir, userID, name, filePath), nil
	}
	if strings.EqualFold(strings.TrimSpace(visibility), VisibilityPublic) {
		if err := validatePublicStorageName(name, VisibilityPublic); err != nil {
			return "", err
		}
		return fmt.Sprintf("%s/%s/%s", dir, name, filePath), nil
	}
	return "", errors.New("visibility must be private or public")
}

func uploadDir(kind string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case UploadKindModel:
		return "models", nil
	case UploadKindDataset:
		return "datasets", nil
	default:
		return "", errors.New("kind must be model or dataset")
	}
}

// Upload validates the request, builds the destination key and stores the
// object. Validation errors are 400/413; object-store failures are mapped onto
// the same stable reasons the download path uses.
func (s *UploadService) Upload(ctx context.Context, req UploadRequest) (*UploadReceipt, *common.APIError) {
	if !s.Enabled() {
		return nil, common.NewAPIErrorStatus(http.StatusServiceUnavailable, UploadDisabled, "Uploads are disabled")
	}
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	visibility := strings.ToLower(strings.TrimSpace(req.Visibility))
	if _, err := uploadDir(kind); err != nil {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, UploadInvalid, err.Error())
	}
	if visibility != VisibilityPrivate && visibility != VisibilityPublic {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, UploadInvalid, "visibility must be private or public")
	}
	if visibility == VisibilityPrivate && req.UserID <= 0 {
		return nil, common.NewAPIErrorStatus(http.StatusUnauthorized, "UNAUTHENTICATED", "Please sign in")
	}
	name, err := NormalizeUploadName(req.Name)
	if err != nil {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, UploadInvalid, "invalid name: "+err.Error())
	}
	if err := validatePublicStorageName(name, visibility); err != nil {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, UploadInvalid, err.Error())
	}
	filePath, err := NormalizeFilePath(req.Path)
	if err != nil {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, UploadInvalid, "invalid path: "+err.Error())
	}
	if len(filePath) > 1024 {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, UploadInvalid, "path is too long")
	}
	if req.Size < 0 {
		req.Size = -1
	}
	if s.maxBytes > 0 && req.Size > s.maxBytes {
		return nil, common.NewAPIErrorStatus(http.StatusRequestEntityTooLarge, UploadTooLarge,
			fmt.Sprintf("A single file can be at most %d MiB", s.maxBytes>>20))
	}
	if limit := s.partSize * uploadMaxParts; req.Size > 0 && limit > 0 && req.Size > limit {
		return nil, common.NewAPIErrorStatus(http.StatusRequestEntityTooLarge, UploadTooLarge,
			fmt.Sprintf("A single file can be at most %d GiB with the configured multipart part size", limit>>30))
	}
	if req.Body == nil {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, UploadInvalid, "file body is required")
	}
	key, err := UploadKey(kind, visibility, req.UserID, name, filePath)
	if err != nil {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, UploadInvalid, err.Error())
	}
	if apiErr := s.authorizePublicWrite(ctx, kind, visibility, name, filePath, req.UserID); apiErr != nil {
		return nil, apiErr
	}
	contentType := sanitizeUploadContentType(req.ContentType, filePath)
	result, err := s.store.Upload(ctx, req.Body, s3.UploadOptions{
		Bucket:      s.bucket,
		Key:         key,
		ContentType: contentType,
		Size:        req.Size,
		PartSize:    s.partSize,
		Concurrency: s.threads,
	})
	if err != nil {
		return nil, uploadAPIError(err)
	}
	return &UploadReceipt{
		Kind:       kind,
		Visibility: visibility,
		Name:       name,
		Path:       filePath,
		Size:       result.Size,
		Parts:      result.Parts,
		ETag:       result.ETag,
	}, nil
}

func sanitizeUploadContentType(raw, filePath string) string {
	raw = strings.TrimSpace(raw)
	if raw != "" && len(raw) <= 200 {
		if parsed, _, err := mime.ParseMediaType(raw); err == nil && strings.Contains(parsed, "/") {
			return parsed
		}
	}
	if inferred := mime.TypeByExtension(path.Ext(filePath)); inferred != "" {
		return inferred
	}
	return "application/octet-stream"
}

// KeyForRecord rebuilds the object key of a stored upload record. The caller
// must already have checked that the record belongs to the signed-in user.
func (s *UploadService) KeyForRecord(rec model.Upload) (string, error) {
	name, err := normalizeRelative(rec.Name, false)
	if err != nil {
		return "", err
	}
	filePath, err := NormalizeFilePath(rec.Path)
	if err != nil {
		return "", err
	}
	return UploadKey(rec.Kind, rec.Visibility, rec.OwnerID, name, filePath)
}

// PresignDownload signs a short-lived GET URL for one of the user's own
// uploads. It mirrors the file browser's presign download mode.
func (s *UploadService) PresignDownload(ctx context.Context, rec model.Upload) (string, time.Time, *common.APIError) {
	if !s.Enabled() {
		return "", time.Time{}, common.NewAPIErrorStatus(http.StatusServiceUnavailable, UploadDisabled, "Uploads are disabled")
	}
	store, ok := s.store.(uploadPresignStore)
	if !ok {
		return "", time.Time{}, common.NewAPIErrorStatus(http.StatusServiceUnavailable, UploadDisabled, "Downloads are not available")
	}
	key, err := s.KeyForRecord(rec)
	if err != nil {
		return "", time.Time{}, common.NewAPIErrorStatus(http.StatusBadRequest, UploadInvalid, "Invalid upload record")
	}
	url, err := store.PresignGet(ctx, s.bucket, key, s.presignTTL)
	if err != nil {
		return "", time.Time{}, uploadAPIError(err)
	}
	return url, time.Now().UTC().Add(s.presignTTL), nil
}

// DeleteObject removes the stored object for a private upload. Public objects
// are shared by destination path and are never deleted from "我的上传".
func (s *UploadService) DeleteObject(ctx context.Context, rec model.Upload) *common.APIError {
	if !s.Enabled() {
		return common.NewAPIErrorStatus(http.StatusServiceUnavailable, UploadDisabled, "Uploads are disabled")
	}
	if rec.Visibility != VisibilityPrivate {
		return common.NewAPIErrorStatus(http.StatusForbidden, "UPLOAD_PUBLIC_SHARED", "Only private uploads can be deleted")
	}
	store, ok := s.store.(uploadDeleteStore)
	if !ok {
		return common.NewAPIErrorStatus(http.StatusServiceUnavailable, UploadDisabled, "Deletion is not available")
	}
	key, err := s.KeyForRecord(rec)
	if err != nil {
		return common.NewAPIErrorStatus(http.StatusBadRequest, UploadInvalid, "Invalid upload record")
	}
	if err := store.DeleteObject(ctx, s.bucket, key); err != nil {
		return uploadAPIError(err)
	}
	return nil
}

// authorizePublicWrite claims a public destination atomically and rejects
// overwrites of catalog entries or existing objects owned by another account.
// Private destinations are already isolated by the caller's user-id prefix.
func (s *UploadService) authorizePublicWrite(ctx context.Context, kind, visibility, name, filePath string, userID int64) *common.APIError {
	if visibility != VisibilityPublic {
		return nil
	}
	if s.publicGuard != nil {
		exists, owned := s.publicGuard(ctx, kind, name, userID)
		if exists && !owned {
			return common.NewAPIErrorStatus(http.StatusForbidden, "UPLOAD_FORBIDDEN", "This public destination belongs to another account")
		}
	}
	owner, created, err := model.ClaimUploadDestination(userID, kind, visibility, name)
	if err != nil {
		return common.NewAPIErrorStatus(http.StatusInternalServerError, "UPLOAD_FAILED", "Could not start the upload")
	}
	if owner != userID {
		return common.NewAPIErrorStatus(http.StatusForbidden, "UPLOAD_FORBIDDEN", "This public destination belongs to another account")
	}
	if created {
		if head, ok := s.store.(uploadHeadStore); ok {
			key, keyErr := UploadKey(kind, visibility, userID, name, filePath)
			if keyErr == nil {
				if _, headErr := head.Head(ctx, s.bucket, key); headErr == nil {
					_ = model.DeleteUploadDestination(userID, kind, visibility, name)
					return common.NewAPIErrorStatus(http.StatusForbidden, "UPLOAD_FORBIDDEN", "This public file already exists")
				} else {
					var s3Err *s3.Error
					if !errors.As(headErr, &s3Err) || s3Err.Reason != s3.ReasonNotFound {
						_ = model.DeleteUploadDestination(userID, kind, visibility, name)
						return uploadAPIError(headErr)
					}
				}
			}
		}
	}
	return nil
}

func uploadAPIError(err error) *common.APIError {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return common.NewAPIErrorStatus(http.StatusRequestEntityTooLarge, UploadTooLarge, "The file exceeds the upload limit")
	}
	var s3Err *s3.Error
	if errors.As(err, &s3Err) {
		switch s3Err.Reason {
		case s3.ReasonTooLarge:
			return common.NewAPIErrorStatus(http.StatusRequestEntityTooLarge, UploadTooLarge, "The file exceeds the maximum number of upload parts")
		case s3.ReasonAuth:
			return common.NewAPIErrorStatus(http.StatusBadGateway, s3Err.Reason, "The object store rejected the upload credentials")
		case s3.ReasonTimeout:
			return common.NewAPIErrorStatus(http.StatusGatewayTimeout, s3Err.Reason, "The upload timed out")
		default:
			return common.NewAPIErrorStatus(http.StatusServiceUnavailable, s3.ReasonUnavailable, "The object store is unavailable")
		}
	}
	return common.NewAPIErrorStatus(http.StatusBadGateway, "UPLOAD_FAILED", "The upload could not be completed")
}
