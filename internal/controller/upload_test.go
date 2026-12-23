package controller

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/suanova/medrouter/internal/config"
	"github.com/suanova/medrouter/internal/middleware"
	"github.com/suanova/medrouter/internal/model"
	"github.com/suanova/medrouter/internal/s3"
	"github.com/suanova/medrouter/internal/service"
)

type fakeUploadStore struct {
	opts       s3.UploadOptions
	body       string
	deletedKey string
}

func (f *fakeUploadStore) PresignGet(_ context.Context, bucket, key string, _ time.Duration) (string, error) {
	return "https://example.test/" + bucket + "/" + key, nil
}

func (f *fakeUploadStore) DeleteObject(_ context.Context, bucket, key string) error {
	f.deletedKey = bucket + "/" + key
	return nil
}

func (f *fakeUploadStore) Upload(_ context.Context, body io.Reader, opts s3.UploadOptions) (s3.UploadResult, error) {
	f.opts = opts
	data, _ := io.ReadAll(body)
	f.body = string(data)
	return s3.UploadResult{Size: int64(len(data)), Parts: 1, ETag: "etag"}, nil
}

func uploadControllerForTest(store service.UploadStore) *UploadController {
	cfg := &config.Config{
		S3Bucket:               "medrouter",
		UploadMultipartSize:    8 << 20,
		UploadMultipartThreads: 8,
		UploadMaxBytes:         1 << 30,
	}
	return NewUploadController(service.NewUploadService(cfg, store), nil)
}

func TestUploadControllerUploadsRawFileWithUserID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{SQLitePath: filepath.Join(t.TempDir(), "uploads.db"), DBMaxOpenConns: 1}
	if err := model.InitDB(cfg); err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	t.Cleanup(func() {
		_ = model.Close()
		model.DB = nil
	})
	store := &fakeUploadStore{}
	controller := uploadControllerForTest(store)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost,
		"/medrouter/api/uploads?kind=model&visibility=private&name=qwen3-8b/v1&path=config.json",
		strings.NewReader(`{"arch":"qwen"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set(middleware.ContextUserKey, &model.User{ID: 42})

	controller.Upload(c)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", recorder.Code, recorder.Body.String())
	}
	var envelope struct {
		Success bool                  `json:"success"`
		Data    service.UploadReceipt `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !envelope.Success || envelope.Data.Kind != "model" || envelope.Data.Size != 15 {
		t.Fatalf("envelope = %#v", envelope)
	}
	if store.opts.Bucket != "medrouter" || store.opts.Key != "models/private/42/qwen3-8b/v1/config.json" {
		t.Fatalf("store options = %#v", store.opts)
	}
	if store.body != `{"arch":"qwen"}` {
		t.Fatalf("body = %q", store.body)
	}
	if store.opts.PartSize != 8<<20 || store.opts.Concurrency != 8 {
		t.Fatalf("multipart = %d/%d", store.opts.PartSize, store.opts.Concurrency)
	}
}

func TestUploadControllerStatusAndDisabled(t *testing.T) {
	gin.SetMode(gin.TestMode)
	controller := uploadControllerForTest(&fakeUploadStore{})
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/medrouter/api/uploads/status", nil)
	controller.Status(c)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"enabled":true`) {
		t.Fatalf("status = %d body = %s", recorder.Code, recorder.Body.String())
	}

	disabled := uploadControllerForTest(nil)
	recorder = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/medrouter/api/uploads?kind=model&visibility=public&name=m&path=f", strings.NewReader("x"))
	c.Set(middleware.ContextUserKey, &model.User{ID: 1})
	disabled.Upload(c)
	if recorder.Code != http.StatusServiceUnavailable || !strings.Contains(recorder.Body.String(), service.UploadDisabled) {
		t.Fatalf("disabled = %d body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestUploadMineDownloadDeleteFlow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{SQLitePath: filepath.Join(t.TempDir(), "uploads.db"), DBMaxOpenConns: 1}
	if err := model.InitDB(cfg); err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	t.Cleanup(func() {
		_ = model.Close()
		model.DB = nil
	})
	user := &model.User{ID: 42}
	store := &fakeUploadStore{}
	controller := uploadControllerForTest(store)

	// Upload one private file; the handler records it for My Uploads.
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost,
		"/medrouter/api/uploads?kind=model&visibility=private&name=qwen3-8b/v1&path=config.json",
		strings.NewReader("abc"))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set(middleware.ContextUserKey, user)
	controller.Upload(c)
	if recorder.Code != http.StatusOK {
		t.Fatalf("upload status = %d body = %s", recorder.Code, recorder.Body.String())
	}

	// Another user sees nothing.
	recorder = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/medrouter/api/uploads/mine", nil)
	c.Set(middleware.ContextUserKey, &model.User{ID: 7})
	controller.Mine(c)
	if !strings.Contains(recorder.Body.String(), `"groups":[]`) {
		t.Fatalf("other user mine = %s", recorder.Body.String())
	}

	// Owner sees one group with one file.
	recorder = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/medrouter/api/uploads/mine", nil)
	c.Set(middleware.ContextUserKey, user)
	controller.Mine(c)
	var mine struct {
		Success bool `json:"success"`
		Data    struct {
			Groups []struct {
				Kind       string `json:"kind"`
				Visibility string `json:"visibility"`
				Name       string `json:"name"`
				FileCount  int    `json:"file_count"`
				Files      []struct {
					ID   uint64 `json:"id"`
					Path string `json:"path"`
				} `json:"files"`
			} `json:"groups"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &mine); err != nil {
		t.Fatalf("decode mine: %v (%s)", err, recorder.Body.String())
	}
	if len(mine.Data.Groups) != 1 || mine.Data.Groups[0].FileCount != 1 || mine.Data.Groups[0].Name != "qwen3-8b/v1" {
		t.Fatalf("mine = %s", recorder.Body.String())
	}
	id := mine.Data.Groups[0].Files[0].ID

	// Download signs the private key for the owner.
	recorder = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/medrouter/api/uploads/items/"+strconv.FormatUint(id, 10)+"/download", nil)
	c.Params = gin.Params{{Key: "id", Value: strconv.FormatUint(id, 10)}}
	c.Set(middleware.ContextUserKey, user)
	controller.Download(c)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "models/private/42/qwen3-8b/v1/config.json") {
		t.Fatalf("download = %d %s", recorder.Code, recorder.Body.String())
	}

	// A different user cannot download or delete it.
	recorder = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodDelete, "/medrouter/api/uploads/items/"+strconv.FormatUint(id, 10), nil)
	c.Params = gin.Params{{Key: "id", Value: strconv.FormatUint(id, 10)}}
	c.Set(middleware.ContextUserKey, &model.User{ID: 7})
	controller.Delete(c)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("foreign delete = %d %s", recorder.Code, recorder.Body.String())
	}

	// Owner deletes the private file: S3 key removed and the history cleared.
	recorder = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodDelete, "/medrouter/api/uploads/items/"+strconv.FormatUint(id, 10), nil)
	c.Params = gin.Params{{Key: "id", Value: strconv.FormatUint(id, 10)}}
	c.Set(middleware.ContextUserKey, user)
	controller.Delete(c)
	if recorder.Code != http.StatusOK {
		t.Fatalf("delete = %d %s", recorder.Code, recorder.Body.String())
	}
	if store.deletedKey != "medrouter/models/private/42/qwen3-8b/v1/config.json" {
		t.Fatalf("deleted key = %q", store.deletedKey)
	}
	rows, err := model.ListUploadsByOwner(42, "", "")
	if err != nil || len(rows) != 0 {
		t.Fatalf("rows after delete = %+v err=%v", rows, err)
	}
}
