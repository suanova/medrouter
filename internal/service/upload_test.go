package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/suanova/medrouter/internal/config"
	"github.com/suanova/medrouter/internal/model"
	"github.com/suanova/medrouter/internal/s3"
)

type fakeUploadStore struct {
	opts       s3.UploadOptions
	body       []byte
	err        error
	result     s3.UploadResult
	uploaded   bool
	presignKey string
	deletedKey string
	deleteErr  error
}

func (f *fakeUploadStore) Upload(_ context.Context, body io.Reader, opts s3.UploadOptions) (s3.UploadResult, error) {
	f.uploaded = true
	f.opts = opts
	data, err := io.ReadAll(body)
	if err != nil {
		return s3.UploadResult{}, err
	}
	f.body = data
	if f.err != nil {
		return s3.UploadResult{}, f.err
	}
	return f.result, nil
}

func (f *fakeUploadStore) PresignGet(_ context.Context, bucket, key string, _ time.Duration) (string, error) {
	f.presignKey = bucket + "/" + key
	return "https://example.test/signed", nil
}

func (f *fakeUploadStore) DeleteObject(_ context.Context, bucket, key string) error {
	f.deletedKey = bucket + "/" + key
	return f.deleteErr
}

func uploadTestConfig() *config.Config {
	return &config.Config{
		S3Bucket:               "medrouter",
		UploadMultipartSize:    8 << 20,
		UploadMultipartThreads: 8,
		UploadMaxBytes:         50 << 30,
	}
}

func TestUploadKeyLayout(t *testing.T) {
	cases := []struct {
		kind, visibility string
		userID           int64
		name, path       string
		want             string
	}{
		{"model", "private", 42, "qwen3-8b/v1", "config.json", "models/private/42/qwen3-8b/v1/config.json"},
		{"model", "public", 42, "qwen3-8b/v1", "config.json", "models/qwen3-8b/v1/config.json"},
		{"dataset", "private", 7, "pubmedqa/1.0", "train/a.csv", "datasets/private/7/pubmedqa/1.0/train/a.csv"},
		{"dataset", "public", 7, "pubmedqa/1.0", "train/a.csv", "datasets/pubmedqa/1.0/train/a.csv"},
	}
	for _, tc := range cases {
		got, err := UploadKey(tc.kind, tc.visibility, tc.userID, tc.name, tc.path)
		if err != nil {
			t.Fatalf("UploadKey(%s,%s): %v", tc.kind, tc.visibility, err)
		}
		if got != tc.want {
			t.Fatalf("UploadKey(%s,%s) = %q, want %q", tc.kind, tc.visibility, got, tc.want)
		}
	}
	if _, err := UploadKey("model", "private", 0, "m", "f"); err == nil {
		t.Fatal("private upload without a user id must fail")
	}
}

func TestUploadStoresFileWithConfiguredMultipartSettings(t *testing.T) {
	store := &fakeUploadStore{result: s3.UploadResult{Size: 11, Parts: 2, ETag: "etag-1"}}
	cfg := uploadTestConfig()
	svc := NewUploadService(cfg, store)

	receipt, apiErr := svc.Upload(context.Background(), UploadRequest{
		Kind:        "model",
		Visibility:  "private",
		UserID:      42,
		Name:        "qwen3-8b/v1",
		Path:        "config.json",
		ContentType: "application/json; charset=utf-8",
		Size:        11,
		Body:        strings.NewReader(`{"a":true}`),
	})
	if apiErr != nil {
		t.Fatalf("Upload: %v", apiErr)
	}
	if !store.uploaded {
		t.Fatal("store was not called")
	}
	if store.opts.Bucket != "medrouter" || store.opts.Key != "models/private/42/qwen3-8b/v1/config.json" {
		t.Fatalf("options = %#v", store.opts)
	}
	if store.opts.PartSize != 8<<20 || store.opts.Concurrency != 8 {
		t.Fatalf("multipart settings = part %d concurrency %d", store.opts.PartSize, store.opts.Concurrency)
	}
	if store.opts.ContentType != "application/json" {
		t.Fatalf("content type = %q", store.opts.ContentType)
	}
	if string(store.body) != `{"a":true}` {
		t.Fatalf("body = %q", store.body)
	}
	if receipt.Size != 11 || receipt.Parts != 2 || receipt.Name != "qwen3-8b/v1" || receipt.Path != "config.json" {
		t.Fatalf("receipt = %#v", receipt)
	}
}

func withUploadTestDB(t *testing.T) {
	t.Helper()
	cfg := &config.Config{SQLitePath: filepath.Join(t.TempDir(), "uploads.db"), DBMaxOpenConns: 1}
	if err := model.InitDB(cfg); err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	t.Cleanup(func() {
		_ = model.Close()
		model.DB = nil
	})
}

func TestUploadDatasetPublicLayout(t *testing.T) {
	withUploadTestDB(t)
	store := &fakeUploadStore{}
	svc := NewUploadService(uploadTestConfig(), store)
	receipt, apiErr := svc.Upload(context.Background(), UploadRequest{
		Kind: "dataset", Visibility: "public", UserID: 9, Name: "pubmedqa/1.0", Path: "train.csv", Size: 0, Body: strings.NewReader(""),
	})
	if apiErr != nil {
		t.Fatalf("Upload: %v", apiErr)
	}
	if store.opts.Key != "datasets/pubmedqa/1.0/train.csv" {
		t.Fatalf("key = %q", store.opts.Key)
	}
	if receipt.Visibility != "public" || receipt.Kind != "dataset" {
		t.Fatalf("receipt = %#v", receipt)
	}
}

func TestUploadValidation(t *testing.T) {
	store := &fakeUploadStore{}
	cfg := uploadTestConfig()
	cfg.UploadMaxBytes = 10
	svc := NewUploadService(cfg, store)

	cases := []struct {
		name   string
		req    UploadRequest
		code   string
		status int
	}{
		{"bad kind", UploadRequest{Kind: "other", Visibility: "public", Name: "m", Path: "f"}, UploadInvalid, http.StatusBadRequest},
		{"bad visibility", UploadRequest{Kind: "model", Visibility: "secret", Name: "m", Path: "f"}, UploadInvalid, http.StatusBadRequest},
		{"private without user", UploadRequest{Kind: "model", Visibility: "private", Name: "m", Path: "f"}, "UNAUTHENTICATED", http.StatusUnauthorized},
		{"name traversal", UploadRequest{Kind: "model", Visibility: "public", Name: "../m", Path: "f"}, UploadInvalid, http.StatusBadRequest},
		{"path traversal", UploadRequest{Kind: "model", Visibility: "public", Name: "m", Path: "a/../b"}, UploadInvalid, http.StatusBadRequest},
		{"absolute path", UploadRequest{Kind: "model", Visibility: "public", Name: "m", Path: "/etc/passwd"}, UploadInvalid, http.StatusBadRequest},
		{"backslash", UploadRequest{Kind: "model", Visibility: "public", Name: "m", Path: `a\b`}, UploadInvalid, http.StatusBadRequest},
		{"missing path", UploadRequest{Kind: "model", Visibility: "public", Name: "m", Path: ""}, UploadInvalid, http.StatusBadRequest},
		{"too large", UploadRequest{Kind: "model", Visibility: "public", Name: "m", Path: "f", Size: 11, Body: strings.NewReader("")}, UploadTooLarge, http.StatusRequestEntityTooLarge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.req.Body == nil {
				tc.req.Body = strings.NewReader("x")
			}
			_, apiErr := svc.Upload(context.Background(), tc.req)
			if apiErr == nil || apiErr.Code != tc.code || apiErr.Status != tc.status {
				t.Fatalf("err = %#v, want code %s status %d", apiErr, tc.code, tc.status)
			}
		})
	}
	if store.uploaded {
		t.Fatal("invalid requests must not reach the store")
	}
}

func TestUploadDisabledAndStoreErrors(t *testing.T) {
	withUploadTestDB(t)
	if NewUploadService(uploadTestConfig(), nil).Enabled() {
		t.Fatal("nil store must disable uploads")
	}
	_, apiErr := NewUploadService(uploadTestConfig(), nil).Upload(context.Background(), UploadRequest{Body: strings.NewReader("x")})
	if apiErr == nil || apiErr.Code != UploadDisabled || apiErr.Status != http.StatusServiceUnavailable {
		t.Fatalf("disabled err = %#v", apiErr)
	}

	cfg := uploadTestConfig()
	svc := NewUploadService(cfg, &fakeUploadStore{err: &s3.Error{Reason: s3.ReasonAuth, Op: "upload"}})
	_, apiErr = svc.Upload(context.Background(), UploadRequest{Kind: "model", Visibility: "public", Name: "m", Path: "f", Size: 1, Body: strings.NewReader("x")})
	if apiErr == nil || apiErr.Code != s3.ReasonAuth || apiErr.Status != http.StatusBadGateway {
		t.Fatalf("auth err = %#v", apiErr)
	}
	svc = NewUploadService(cfg, &fakeUploadStore{err: &s3.Error{Reason: s3.ReasonTimeout, Op: "upload"}})
	_, apiErr = svc.Upload(context.Background(), UploadRequest{Kind: "model", Visibility: "public", Name: "m", Path: "f", Size: 1, Body: strings.NewReader("x")})
	if apiErr == nil || apiErr.Status != http.StatusGatewayTimeout {
		t.Fatalf("timeout err = %#v", apiErr)
	}
	svc = NewUploadService(cfg, &fakeUploadStore{err: &http.MaxBytesError{Limit: 10}})
	_, apiErr = svc.Upload(context.Background(), UploadRequest{Kind: "model", Visibility: "public", Name: "m", Path: "f", Size: 1, Body: strings.NewReader("x")})
	if apiErr == nil || apiErr.Code != UploadTooLarge || apiErr.Status != http.StatusRequestEntityTooLarge {
		t.Fatalf("max bytes err = %#v", apiErr)
	}
	svc = NewUploadService(cfg, &fakeUploadStore{err: errors.New("boom")})
	_, apiErr = svc.Upload(context.Background(), UploadRequest{Kind: "model", Visibility: "public", Name: "m", Path: "f", Size: 1, Body: strings.NewReader("x")})
	if apiErr == nil || apiErr.Status != http.StatusBadGateway {
		t.Fatalf("generic err = %#v", apiErr)
	}
}

func TestUploadStatusReportsCaps(t *testing.T) {
	cfg := &config.Config{
		S3Bucket:               "medrouter",
		UploadMultipartSize:    64 << 20, // clamped to 8 MiB
		UploadMultipartThreads: 32,       // clamped to 8
		UploadMaxBytes:         1 << 30,
	}
	svc := NewUploadService(cfg, &fakeUploadStore{})
	status := svc.Status()
	if !status.Enabled || status.MultipartSize != 8<<20 || status.MultipartThreads != 8 || status.MaxBytes != 1<<30 {
		t.Fatalf("status = %#v", status)
	}
}

func TestPresignAndDeleteOwnedUpload(t *testing.T) {
	store := &fakeUploadStore{}
	cfg := uploadTestConfig()
	cfg.S3PresignTTL = 5 * time.Minute
	svc := NewUploadService(cfg, store)
	rec := model.Upload{
		ID:         9,
		OwnerID:    42,
		Kind:       "model",
		Visibility: "private",
		Name:       "qwen3-8b/v1",
		Path:       "config.json",
	}
	url, expires, apiErr := svc.PresignDownload(context.Background(), rec)
	if apiErr != nil || url != "https://example.test/signed" {
		t.Fatalf("PresignDownload: url=%q err=%v", url, apiErr)
	}
	if store.presignKey != "medrouter/models/private/42/qwen3-8b/v1/config.json" {
		t.Fatalf("presign key = %q", store.presignKey)
	}
	if time.Until(expires) < 4*time.Minute {
		t.Fatalf("expires = %v", expires)
	}
	if apiErr := svc.DeleteObject(context.Background(), rec); apiErr != nil {
		t.Fatalf("DeleteObject: %v", apiErr)
	}
	if store.deletedKey != "medrouter/models/private/42/qwen3-8b/v1/config.json" {
		t.Fatalf("deleted key = %q", store.deletedKey)
	}
	public := rec
	public.Visibility = "public"
	if apiErr := svc.DeleteObject(context.Background(), public); apiErr == nil || apiErr.Status != http.StatusForbidden {
		t.Fatalf("public delete err = %#v", apiErr)
	}
}

func TestUploadRejectsReservedPrivateNamespaceInPublicNames(t *testing.T) {
	store := &fakeUploadStore{}
	svc := NewUploadService(uploadTestConfig(), store)
	for _, name := range []string{"private/42/secret", "Private", "private-42-secret/v1"} {
		_, apiErr := svc.Upload(context.Background(), UploadRequest{
			Kind: "model", Visibility: "public", UserID: 9, Name: name, Path: "f.bin", Size: 1, Body: strings.NewReader("x"),
		})
		if apiErr == nil || apiErr.Code != UploadInvalid {
			t.Fatalf("public name %q err = %#v", name, apiErr)
		}
	}
	if store.uploaded {
		t.Fatal("reserved public names must not reach the store")
	}
}

func TestUploadCRNameDistinguishesLongVersions(t *testing.T) {
	long := strings.Repeat("a", 180)
	v1 := uploadCRName(UploadKindModel, long, "v1")
	v2 := uploadCRName(UploadKindModel, long, "v2")
	if v1 == v2 || len(v1) > 200 || len(v2) > 200 {
		t.Fatalf("names = %q / %q", v1, v2)
	}
}
