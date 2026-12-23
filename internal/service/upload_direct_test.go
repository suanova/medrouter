package service

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/suanova/medrouter/internal/config"
	"github.com/suanova/medrouter/internal/model"
	"github.com/suanova/medrouter/internal/s3"
)

type fakeDirectStore struct {
	fakeUploadStore
	presignURL     string
	uploadID       string
	createdKey     string
	createdType    string
	partURLs       []int32
	listedParts    []s3.UploadPart
	completedParts []s3.UploadPart
	completedKey   string
	aborted        bool
	abortedKey     string
	headObject     s3.Object
}

func (f *fakeDirectStore) PresignPutObject(_ context.Context, bucket, key, _ string, _ time.Duration) (string, time.Time, error) {
	f.presignKey = bucket + "/" + key
	if f.presignURL == "" {
		return "https://example.test/put", time.Now().Add(time.Minute), nil
	}
	return f.presignURL, time.Now().Add(time.Minute), nil
}

func (f *fakeDirectStore) CreateMultipartUpload(_ context.Context, bucket, key, contentType string) (string, error) {
	f.createdKey = bucket + "/" + key
	f.createdType = contentType
	if f.uploadID == "" {
		return "upload-1", nil
	}
	return f.uploadID, nil
}

func (f *fakeDirectStore) PresignUploadPart(_ context.Context, bucket, key, uploadID string, partNumber int32, _ time.Duration) (string, time.Time, error) {
	f.partURLs = append(f.partURLs, partNumber)
	return "https://example.test/part/" + uploadID + "/" + key + "?part=" + string(rune('0'+partNumber)), time.Now().Add(time.Minute), nil
}

func (f *fakeDirectStore) ListMultipartParts(_ context.Context, _, _ string, _ string) ([]s3.UploadPart, error) {
	return append([]s3.UploadPart(nil), f.listedParts...), nil
}

func (f *fakeDirectStore) CompleteMultipartUpload(_ context.Context, bucket, key, _ string, parts []s3.UploadPart) (string, error) {
	f.completedKey = bucket + "/" + key
	f.completedParts = append([]s3.UploadPart(nil), parts...)
	return `"etag-complete"`, nil
}

func (f *fakeDirectStore) AbortMultipartUpload(_ context.Context, bucket, key, _ string) error {
	f.aborted = true
	f.abortedKey = bucket + "/" + key
	return nil
}

func (f *fakeDirectStore) Head(_ context.Context, bucket, key string) (s3.Object, error) {
	if f.headObject.Key == "" {
		return s3.Object{}, &s3.Error{Reason: s3.ReasonNotFound, Op: "head"}
	}
	return f.headObject, nil
}

func directTestService(t *testing.T, store *fakeDirectStore) *UploadService {
	t.Helper()
	cfg := &config.Config{SQLitePath: filepath.Join(t.TempDir(), "direct.db"), DBMaxOpenConns: 1}
	if err := model.InitDB(cfg); err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	t.Cleanup(func() {
		_ = model.Close()
		model.DB = nil
	})
	uploadCfg := uploadTestConfig()
	uploadCfg.UploadMaxBytes = 0
	return NewUploadService(uploadCfg, store)
}

func TestDirectUploadSingleFile(t *testing.T) {
	store := &fakeDirectStore{}
	svc := directTestService(t, store)
	if !svc.DirectEnabled() {
		t.Fatal("direct upload should be enabled")
	}
	init, apiErr := svc.DirectInit(context.Background(), 42, DirectInitRequest{
		Kind: "model", Visibility: "private", Name: "qwen3/v1", Path: "config.json", Size: 11,
		ContentType: "application/json", Fingerprint: "f1",
	})
	if apiErr != nil {
		t.Fatalf("DirectInit: %v", apiErr)
	}
	if init.Mode != model.UploadSessionModeSingle || init.URL == "" || init.SessionID == 0 {
		t.Fatalf("init = %#v", init)
	}
	if store.presignKey != "medrouter/models/private/42/qwen3/v1/config.json" {
		t.Fatalf("presign key = %q", store.presignKey)
	}
	store.headObject = s3.Object{Key: "models/private/42/qwen3/v1/config.json", Size: 11, ETag: "etag-single"}
	receipt, apiErr := svc.DirectComplete(context.Background(), 42, init.SessionID)
	if apiErr != nil {
		t.Fatalf("DirectComplete: %v", apiErr)
	}
	if receipt.Size != 11 || receipt.Parts != 1 || receipt.ETag != "etag-single" {
		t.Fatalf("receipt = %#v", receipt)
	}
	if session, _ := model.GetUploadSessionForOwner(42, init.SessionID); session != nil {
		t.Fatal("completed session should be removed")
	}
}

func TestDirectUploadMultipartAndResume(t *testing.T) {
	store := &fakeDirectStore{uploadID: "upload-9"}
	svc := directTestService(t, store)
	size := int64(9 << 20)
	req := DirectInitRequest{
		Kind: "dataset", Visibility: "public", Name: "pubmed/1.0", Path: "train.bin",
		Size: size, ContentType: "application/octet-stream", Fingerprint: "fp-mp",
	}
	init, apiErr := svc.DirectInit(context.Background(), 7, req)
	if apiErr != nil {
		t.Fatalf("DirectInit: %v", apiErr)
	}
	if init.Mode != model.UploadSessionModeMultipart || init.PartCount != 2 || init.PartSize != 8<<20 {
		t.Fatalf("init = %#v", init)
	}
	if store.createdKey != "medrouter/datasets/pubmed/1.0/train.bin" {
		t.Fatalf("created key = %q", store.createdKey)
	}
	parts, apiErr := svc.DirectParts(context.Background(), 7, init.SessionID, []int32{1, 2})
	if apiErr != nil || len(parts) != 2 || len(store.partURLs) != 2 {
		t.Fatalf("DirectParts = %#v err=%v signed=%v", parts, apiErr, store.partURLs)
	}

	// Only part 1 reached S3: completing now must be rejected.
	store.listedParts = []s3.UploadPart{{PartNumber: 1, ETag: "e1", Size: 8 << 20}}
	if _, apiErr := svc.DirectComplete(context.Background(), 7, init.SessionID); apiErr == nil || apiErr.Code != uploadIncomplete {
		t.Fatalf("incomplete err = %#v", apiErr)
	}

	// Re-initialising with the same fingerprint resumes instead of starting a new upload.
	store.listedParts = []s3.UploadPart{{PartNumber: 1, ETag: "e1", Size: 8 << 20}}
	resumed, apiErr := svc.DirectInit(context.Background(), 7, req)
	if apiErr != nil {
		t.Fatalf("resume DirectInit: %v", apiErr)
	}
	if resumed.SessionID != init.SessionID || len(resumed.UploadedParts) != 1 || resumed.UploadedParts[0].PartNumber != 1 {
		t.Fatalf("resume = %#v", resumed)
	}

	store.listedParts = []s3.UploadPart{
		{PartNumber: 1, ETag: "e1", Size: 8 << 20},
		{PartNumber: 2, ETag: "e2", Size: size - (8 << 20)},
	}
	receipt, apiErr := svc.DirectComplete(context.Background(), 7, init.SessionID)
	if apiErr != nil {
		t.Fatalf("DirectComplete: %v", apiErr)
	}
	if receipt.Parts != 2 || receipt.Size != size || receipt.ETag != "etag-complete" {
		t.Fatalf("receipt = %#v", receipt)
	}
	if store.completedKey != "medrouter/datasets/pubmed/1.0/train.bin" || len(store.completedParts) != 2 {
		t.Fatalf("completed = key %q parts %d", store.completedKey, len(store.completedParts))
	}
	if session, _ := model.GetUploadSessionForOwner(7, init.SessionID); session != nil {
		t.Fatal("completed session should be removed")
	}
}

func TestDirectUploadAbortAndOwnership(t *testing.T) {
	store := &fakeDirectStore{uploadID: "upload-2"}
	svc := directTestService(t, store)
	init, apiErr := svc.DirectInit(context.Background(), 5, DirectInitRequest{
		Kind: "model", Visibility: "private", Name: "m", Path: "f.bin", Size: 9 << 20, Fingerprint: "x",
	})
	if apiErr != nil {
		t.Fatalf("DirectInit: %v", apiErr)
	}
	if _, apiErr := svc.DirectParts(context.Background(), 6, init.SessionID, []int32{1}); apiErr == nil || apiErr.Status != 404 {
		t.Fatalf("other owner parts err = %#v", apiErr)
	}
	if apiErr := svc.DirectAbort(context.Background(), 5, init.SessionID); apiErr != nil {
		t.Fatalf("DirectAbort: %v", apiErr)
	}
	if !store.aborted || store.abortedKey != "medrouter/models/private/5/m/f.bin" {
		t.Fatalf("abort = %v key=%q", store.aborted, store.abortedKey)
	}
	if session, _ := model.GetUploadSessionForOwner(5, init.SessionID); session != nil {
		t.Fatal("aborted session should be removed")
	}
}
