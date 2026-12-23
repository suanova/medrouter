package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/model"
	"github.com/suanova/medrouter/internal/s3"
)

const (
	uploadSessionTTL      = 24 * time.Hour
	uploadMaxParts        = 10000
	uploadMaxPartBatch    = 64
	uploadSessionExpired  = "UPLOAD_SESSION_EXPIRED"
	uploadSessionNotFound = "UPLOAD_SESSION_NOT_FOUND"
	uploadIncomplete      = "UPLOAD_INCOMPLETE"
	uploadNotFinished     = "UPLOAD_NOT_FINISHED"
	uploadSessionFailed   = "UPLOAD_SESSION_FAILED"
)

type uploadDirectStore interface {
	PresignPutObject(ctx context.Context, bucket, key, contentType string, ttl time.Duration) (string, time.Time, error)
	CreateMultipartUpload(ctx context.Context, bucket, key, contentType string) (string, error)
	PresignUploadPart(ctx context.Context, bucket, key, uploadID string, partNumber int32, ttl time.Duration) (string, time.Time, error)
	ListMultipartParts(ctx context.Context, bucket, key, uploadID string) ([]s3.UploadPart, error)
	CompleteMultipartUpload(ctx context.Context, bucket, key, uploadID string, parts []s3.UploadPart) (string, error)
	AbortMultipartUpload(ctx context.Context, bucket, key, uploadID string) error
	Head(ctx context.Context, bucket, key string) (s3.Object, error)
}

type DirectInitRequest struct {
	Kind        string `json:"kind"`
	Visibility  string `json:"visibility"`
	Name        string `json:"name"`
	Path        string `json:"path"`
	Size        int64  `json:"size"`
	ContentType string `json:"content_type"`
	Fingerprint string `json:"fingerprint"`
}

type DirectUploadedPart struct {
	PartNumber int32 `json:"part_number"`
	Size       int64 `json:"size,omitempty"`
}

type DirectInitResponse struct {
	Mode          string               `json:"mode"`
	SessionID     uint64               `json:"session_id"`
	ContentType   string               `json:"content_type"`
	Size          int64                `json:"size"`
	PartSize      int64                `json:"part_size,omitempty"`
	PartCount     int32                `json:"part_count,omitempty"`
	URL           string               `json:"url,omitempty"`
	ExpiresAt     string               `json:"expires_at,omitempty"`
	UploadedParts []DirectUploadedPart `json:"uploaded_parts,omitempty"`
}

type DirectPartURL struct {
	PartNumber int32  `json:"part_number"`
	URL        string `json:"url"`
	ExpiresAt  string `json:"expires_at"`
}

type directTarget struct {
	kind        string
	visibility  string
	name        string
	path        string
	size        int64
	contentType string
	key         string
}

// DirectEnabled reports whether the S3 client supports browser-direct
// presigned uploads.
func (s *UploadService) DirectEnabled() bool {
	if !s.Enabled() {
		return false
	}
	_, ok := s.store.(uploadDirectStore)
	return ok
}

func (s *UploadService) directStore() (uploadDirectStore, *common.APIError) {
	if !s.Enabled() {
		return nil, common.NewAPIErrorStatus(http.StatusServiceUnavailable, UploadDisabled, "Uploads are disabled")
	}
	store, ok := s.store.(uploadDirectStore)
	if !ok {
		return nil, common.NewAPIErrorStatus(http.StatusServiceUnavailable, UploadDisabled, "Direct uploads are not available")
	}
	return store, nil
}

func (s *UploadService) prepareDirectTarget(kind, visibility string, userID int64, name, rawPath string, size int64, contentType string) (*directTarget, *common.APIError) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	visibility = strings.ToLower(strings.TrimSpace(visibility))
	if _, err := uploadDir(kind); err != nil {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, UploadInvalid, err.Error())
	}
	if visibility != VisibilityPrivate && visibility != VisibilityPublic {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, UploadInvalid, "visibility must be private or public")
	}
	if visibility == VisibilityPrivate && userID <= 0 {
		return nil, common.NewAPIErrorStatus(http.StatusUnauthorized, "UNAUTHENTICATED", "Please sign in")
	}
	normalizedName, err := NormalizeUploadName(name)
	if err != nil {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, UploadInvalid, "invalid name: "+err.Error())
	}
	if err := validatePublicStorageName(normalizedName, visibility); err != nil {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, UploadInvalid, err.Error())
	}
	filePath, err := NormalizeFilePath(rawPath)
	if err != nil {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, UploadInvalid, "invalid path: "+err.Error())
	}
	if len(filePath) > 1024 {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, UploadInvalid, "path is too long")
	}
	if size < 0 {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, UploadInvalid, "file size is required")
	}
	if s.maxBytes > 0 && size > s.maxBytes {
		return nil, common.NewAPIErrorStatus(http.StatusRequestEntityTooLarge, UploadTooLarge,
			fmt.Sprintf("A single file can be at most %d MiB", s.maxBytes>>20))
	}
	if limit := s.partSize * uploadMaxParts; limit > 0 && size > limit {
		return nil, common.NewAPIErrorStatus(http.StatusRequestEntityTooLarge, UploadTooLarge,
			fmt.Sprintf("A single file can be at most %d GiB with the configured multipart part size", limit>>30))
	}
	key, err := UploadKey(kind, visibility, userID, normalizedName, filePath)
	if err != nil {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, UploadInvalid, err.Error())
	}
	return &directTarget{
		kind:        kind,
		visibility:  visibility,
		name:        normalizedName,
		path:        filePath,
		size:        size,
		contentType: sanitizeUploadContentType(contentType, filePath),
		key:         key,
	}, nil
}

// DirectInit creates (or resumes) a direct-to-S3 upload session. Small files
// get one presigned PUT; larger files get a presigned multipart session whose
// already uploaded parts are returned so a retry can continue where it stopped.
func (s *UploadService) DirectInit(ctx context.Context, userID int64, req DirectInitRequest) (*DirectInitResponse, *common.APIError) {
	store, apiErr := s.directStore()
	if apiErr != nil {
		return nil, apiErr
	}
	target, apiErr := s.prepareDirectTarget(req.Kind, req.Visibility, userID, req.Name, req.Path, req.Size, req.ContentType)
	if apiErr != nil {
		return nil, apiErr
	}
	if apiErr := s.authorizePublicWrite(ctx, target.kind, target.visibility, target.name, target.path, userID); apiErr != nil {
		return nil, apiErr
	}
	now := time.Now().UTC()
	s.cleanupExpiredSessions(ctx, store, now)
	fingerprint := strings.TrimSpace(req.Fingerprint)
	if len(fingerprint) > 200 {
		fingerprint = fingerprint[:200]
	}

	if target.size <= s.partSize {
		url, expiresAt, err := store.PresignPutObject(ctx, s.bucket, target.key, target.contentType, s.presignTTL)
		if err != nil {
			return nil, uploadAPIError(err)
		}
		session := &model.UploadSession{
			OwnerID:     userID,
			Kind:        target.kind,
			Visibility:  target.visibility,
			Name:        target.name,
			Path:        target.path,
			Size:        target.size,
			ContentType: target.contentType,
			Fingerprint: fingerprint,
			Mode:        model.UploadSessionModeSingle,
			ObjectKey:   target.key,
			ExpiresAt:   now.Add(uploadSessionTTL),
		}
		if err := model.CreateUploadSession(session); err != nil {
			log.Printf("WARN upload: create session failed: %v", err)
			return nil, common.NewAPIErrorStatus(http.StatusInternalServerError, uploadSessionFailed, "Could not start the upload")
		}
		return &DirectInitResponse{
			Mode:        model.UploadSessionModeSingle,
			SessionID:   session.ID,
			ContentType: target.contentType,
			Size:        target.size,
			URL:         url,
			ExpiresAt:   expiresAt.UTC().Format(time.RFC3339),
		}, nil
	}

	partCount64 := (target.size + s.partSize - 1) / s.partSize
	if partCount64 <= 0 || partCount64 > uploadMaxParts {
		return nil, common.NewAPIErrorStatus(http.StatusRequestEntityTooLarge, UploadTooLarge,
			"The file is too large for the configured multipart part size")
	}
	partCount := int32(partCount64)

	if session, err := model.FindReusableUploadSession(userID, target.kind, target.visibility, target.name, target.path, fingerprint, target.size); err != nil {
		log.Printf("WARN upload: find reusable session failed: %v", err)
	} else if session != nil {
		parts, listErr := store.ListMultipartParts(ctx, s.bucket, session.ObjectKey, session.S3UploadID)
		if listErr == nil {
			_ = model.TouchUploadSession(session.ID, now.Add(uploadSessionTTL))
			uploaded := make([]DirectUploadedPart, 0, len(parts))
			for _, part := range parts {
				uploaded = append(uploaded, DirectUploadedPart{PartNumber: part.PartNumber, Size: part.Size})
			}
			return &DirectInitResponse{
				Mode:          model.UploadSessionModeMultipart,
				SessionID:     session.ID,
				ContentType:   session.ContentType,
				Size:          session.Size,
				PartSize:      session.PartSize,
				PartCount:     session.PartCount,
				UploadedParts: uploaded,
			}, nil
		}
		var s3Err *s3.Error
		if errors.As(listErr, &s3Err) && s3Err.Reason == s3.ReasonNotFound {
			_ = model.DeleteUploadSession(session.ID)
		} else {
			return nil, uploadAPIError(listErr)
		}
	}

	uploadID, err := store.CreateMultipartUpload(ctx, s.bucket, target.key, target.contentType)
	if err != nil {
		return nil, uploadAPIError(err)
	}
	session := &model.UploadSession{
		OwnerID:     userID,
		Kind:        target.kind,
		Visibility:  target.visibility,
		Name:        target.name,
		Path:        target.path,
		Size:        target.size,
		ContentType: target.contentType,
		Fingerprint: fingerprint,
		Mode:        model.UploadSessionModeMultipart,
		ObjectKey:   target.key,
		S3UploadID:  uploadID,
		PartSize:    s.partSize,
		PartCount:   partCount,
		ExpiresAt:   now.Add(uploadSessionTTL),
	}
	if err := model.CreateUploadSession(session); err != nil {
		_ = store.AbortMultipartUpload(context.Background(), s.bucket, target.key, uploadID)
		log.Printf("WARN upload: create session failed: %v", err)
		return nil, common.NewAPIErrorStatus(http.StatusInternalServerError, uploadSessionFailed, "Could not start the upload")
	}
	return &DirectInitResponse{
		Mode:        model.UploadSessionModeMultipart,
		SessionID:   session.ID,
		ContentType: target.contentType,
		Size:        target.size,
		PartSize:    s.partSize,
		PartCount:   partCount,
	}, nil
}

// DirectParts signs presigned UploadPart URLs for the requested part numbers.
func (s *UploadService) DirectParts(ctx context.Context, userID int64, sessionID uint64, partNumbers []int32) ([]DirectPartURL, *common.APIError) {
	store, apiErr := s.directStore()
	if apiErr != nil {
		return nil, apiErr
	}
	session, apiErr := s.ownedSession(userID, sessionID)
	if apiErr != nil {
		return nil, apiErr
	}
	if session.Mode != model.UploadSessionModeMultipart {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, UploadInvalid, "This upload does not use multipart")
	}
	if time.Now().UTC().After(session.ExpiresAt) {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, uploadSessionExpired, "The upload session has expired")
	}
	if len(partNumbers) == 0 || len(partNumbers) > uploadMaxPartBatch {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, UploadInvalid, "Invalid part list")
	}
	seen := make(map[int32]struct{}, len(partNumbers))
	urls := make([]DirectPartURL, 0, len(partNumbers))
	for _, partNumber := range partNumbers {
		if partNumber < 1 || partNumber > session.PartCount {
			return nil, common.NewAPIErrorStatus(http.StatusBadRequest, UploadInvalid, "Invalid part number")
		}
		if _, duplicate := seen[partNumber]; duplicate {
			continue
		}
		seen[partNumber] = struct{}{}
		url, expiresAt, err := store.PresignUploadPart(ctx, s.bucket, session.ObjectKey, session.S3UploadID, partNumber, s.presignTTL)
		if err != nil {
			return nil, uploadAPIError(err)
		}
		urls = append(urls, DirectPartURL{
			PartNumber: partNumber,
			URL:        url,
			ExpiresAt:  expiresAt.UTC().Format(time.RFC3339),
		})
	}
	_ = model.TouchUploadSession(session.ID, time.Now().UTC().Add(uploadSessionTTL))
	return urls, nil
}

// DirectComplete finalizes an upload after the browser has written its part(s)
// directly to S3 and records the upload history in the same table as the
// streaming uploader.
func (s *UploadService) DirectComplete(ctx context.Context, userID int64, sessionID uint64) (*UploadReceipt, *common.APIError) {
	store, apiErr := s.directStore()
	if apiErr != nil {
		return nil, apiErr
	}
	session, apiErr := s.ownedSession(userID, sessionID)
	if apiErr != nil {
		return nil, apiErr
	}
	if time.Now().UTC().After(session.ExpiresAt) {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, uploadSessionExpired, "The upload session has expired")
	}

	if session.Mode == model.UploadSessionModeSingle {
		obj, err := store.Head(ctx, s.bucket, session.ObjectKey)
		if err != nil {
			var s3Err *s3.Error
			if errors.As(err, &s3Err) && s3Err.Reason == s3.ReasonNotFound {
				return nil, common.NewAPIErrorStatus(http.StatusBadRequest, uploadNotFinished, "Upload has not finished")
			}
			return nil, uploadAPIError(err)
		}
		if obj.Size != session.Size {
			return nil, common.NewAPIErrorStatus(http.StatusBadRequest, uploadNotFinished, "Uploaded size does not match")
		}
		_ = model.DeleteUploadSession(session.ID)
		return &UploadReceipt{
			Kind:       session.Kind,
			Visibility: session.Visibility,
			Name:       session.Name,
			Path:       session.Path,
			Size:       obj.Size,
			Parts:      1,
			ETag:       obj.ETag,
		}, nil
	}

	parts, err := store.ListMultipartParts(ctx, s.bucket, session.ObjectKey, session.S3UploadID)
	if err != nil {
		var s3Err *s3.Error
		if errors.As(err, &s3Err) && s3Err.Reason == s3.ReasonNotFound {
			_ = model.DeleteUploadSession(session.ID)
			return nil, common.NewAPIErrorStatus(http.StatusBadRequest, uploadSessionExpired, "The upload session no longer exists")
		}
		return nil, uploadAPIError(err)
	}
	byNumber := make(map[int32]s3.UploadPart, len(parts))
	var total int64
	for _, part := range parts {
		byNumber[part.PartNumber] = part
		total += part.Size
	}
	for partNumber := int32(1); partNumber <= session.PartCount; partNumber++ {
		if _, ok := byNumber[partNumber]; !ok {
			return nil, common.NewAPIErrorStatus(http.StatusBadRequest, uploadIncomplete, "Upload is incomplete; upload the remaining parts first")
		}
	}
	if total != session.Size {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, uploadIncomplete, "Uploaded size does not match")
	}
	etag, err := store.CompleteMultipartUpload(ctx, s.bucket, session.ObjectKey, session.S3UploadID, parts)
	if err != nil {
		var s3Err *s3.Error
		if errors.As(err, &s3Err) && s3Err.Reason == s3.ReasonNotFound {
			_ = model.DeleteUploadSession(session.ID)
			return nil, common.NewAPIErrorStatus(http.StatusBadRequest, uploadSessionExpired, "The upload session no longer exists")
		}
		return nil, uploadAPIError(err)
	}
	_ = model.DeleteUploadSession(session.ID)
	return &UploadReceipt{
		Kind:       session.Kind,
		Visibility: session.Visibility,
		Name:       session.Name,
		Path:       session.Path,
		Size:       session.Size,
		Parts:      len(parts),
		ETag:       strings.Trim(etag, `"`),
	}, nil
}

// DirectAbort cancels an unfinished direct upload and removes the session.
func (s *UploadService) DirectAbort(ctx context.Context, userID int64, sessionID uint64) *common.APIError {
	store, apiErr := s.directStore()
	if apiErr != nil {
		return apiErr
	}
	session, apiErr := s.ownedSession(userID, sessionID)
	if apiErr != nil {
		return apiErr
	}
	if session.Mode == model.UploadSessionModeMultipart && session.S3UploadID != "" {
		if err := store.AbortMultipartUpload(ctx, s.bucket, session.ObjectKey, session.S3UploadID); err != nil {
			var s3Err *s3.Error
			if !errors.As(err, &s3Err) || s3Err.Reason != s3.ReasonNotFound {
				return uploadAPIError(err)
			}
		}
	}
	_ = model.DeleteUploadSession(session.ID)
	return nil
}

func (s *UploadService) ownedSession(userID int64, sessionID uint64) (*model.UploadSession, *common.APIError) {
	if sessionID == 0 {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, UploadInvalid, "Invalid upload session")
	}
	session, err := model.GetUploadSessionForOwner(userID, sessionID)
	if err != nil {
		log.Printf("WARN upload: lookup session failed: %v", err)
		return nil, common.NewAPIErrorStatus(http.StatusInternalServerError, uploadSessionFailed, "Could not load the upload session")
	}
	if session == nil {
		return nil, common.NewAPIErrorStatus(http.StatusNotFound, uploadSessionNotFound, "Upload session not found")
	}
	return session, nil
}

func (s *UploadService) cleanupExpiredSessions(ctx context.Context, store uploadDirectStore, now time.Time) {
	rows, err := model.ListExpiredUploadSessions(now, 20)
	if err != nil {
		return
	}
	for _, row := range rows {
		if row.Mode == model.UploadSessionModeMultipart && row.S3UploadID != "" {
			if err := store.AbortMultipartUpload(ctx, s.bucket, row.ObjectKey, row.S3UploadID); err != nil {
				var s3Err *s3.Error
				if !errors.As(err, &s3Err) || s3Err.Reason != s3.ReasonNotFound {
					continue
				}
			}
		}
		_ = model.DeleteUploadSession(row.ID)
	}
}
