package controller

import (
	"fmt"
	"log"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/middleware"
	"github.com/suanova/medrouter/internal/model"
	"github.com/suanova/medrouter/internal/service"
)

// uploadDeadline gives one file upload room on a slow link. The server's
// global 30s read timeout and 60s write timeout are tuned for JSON requests.
const uploadDeadline = 2 * time.Hour

// UploadController stores model and dataset files under the fixed S3 layout.
type UploadController struct {
	uploads   *service.UploadService
	registrar *service.UploadRegistrar
}

func NewUploadController(uploads *service.UploadService, registrar *service.UploadRegistrar) *UploadController {
	return &UploadController{uploads: uploads, registrar: registrar}
}

// Status reports whether uploads are enabled and the multipart limits.
func (h *UploadController) Status(c *gin.Context) {
	status := h.uploads.Status()
	common.Success(c, gin.H{
		"enabled":              status.Enabled,
		"direct_upload":        status.DirectUpload,
		"max_bytes":            status.MaxBytes,
		"multipart_size":       status.MultipartSize,
		"multipart_threads":    status.MultipartThreads,
		"private_layout":       status.PrivatePrefix,
		"public_layout":        status.PublicPrefix,
		"registration_enabled": h.registrar != nil && h.registrar.Enabled(),
	})
}

// Upload stores one raw file body. Query parameters:
//
//	kind=model|dataset
//	visibility=private|public
//	name=<destination prefix, e.g. qwen3-8b/v1>
//	path=<path inside the prefix, e.g. config.json>
//
// The request body is the file itself (application/octet-stream), so the
// server streams it into S3 without buffering the whole file in memory.
func (h *UploadController) Upload(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		common.AbortFail(c, common.NewAPIErrorStatus(http.StatusUnauthorized, "UNAUTHENTICATED", "Please sign in"))
		return
	}
	if h.uploads == nil || !h.uploads.Enabled() {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusServiceUnavailable, service.UploadDisabled, "Uploads are disabled"))
		return
	}

	maxBytes := h.uploads.MaxBytes()
	if maxBytes > 0 && c.Request.ContentLength > maxBytes {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusRequestEntityTooLarge, service.UploadTooLarge,
			fmt.Sprintf("A single file can be at most %d MiB", maxBytes>>20)))
		return
	}

	controller := http.NewResponseController(c.Writer)
	_ = controller.SetReadDeadline(time.Now().Add(uploadDeadline))
	_ = controller.SetWriteDeadline(time.Now().Add(uploadDeadline))
	if maxBytes > 0 {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
	}

	contentType := strings.TrimSpace(c.GetHeader("Content-Type"))
	receipt, apiErr := h.uploads.Upload(c.Request.Context(), service.UploadRequest{
		Kind:        c.Query("kind"),
		Visibility:  c.Query("visibility"),
		UserID:      user.ID,
		Name:        c.Query("name"),
		Path:        c.Query("path"),
		ContentType: contentType,
		Size:        c.Request.ContentLength,
		Body:        c.Request.Body,
	})
	if apiErr != nil {
		common.Fail(c, apiErr)
		return
	}
	if recErr := model.RecordUpload(&model.Upload{
		OwnerID:    user.ID,
		Kind:       receipt.Kind,
		Visibility: receipt.Visibility,
		Name:       receipt.Name,
		Path:       receipt.Path,
		Size:       receipt.Size,
		ETag:       receipt.ETag,
	}); recErr != nil {
		log.Printf("WARN upload: record history failed: %v", recErr)
		common.Fail(c, uploadHistoryError())
		return
	}
	common.Success(c, receipt)
}

// DirectInit creates or resumes a browser-direct presigned upload session.
func (h *UploadController) DirectInit(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusUnauthorized, "UNAUTHENTICATED", "Please sign in"))
		return
	}
	if h.uploads == nil || !h.uploads.Enabled() {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusServiceUnavailable, service.UploadDisabled, "Uploads are disabled"))
		return
	}
	var body service.DirectInitRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, service.UploadInvalid, "Invalid upload request"))
		return
	}
	response, apiErr := h.uploads.DirectInit(c.Request.Context(), user.ID, body)
	if apiErr != nil {
		common.Fail(c, apiErr)
		return
	}
	common.Success(c, response)
}

type directPartsBody struct {
	PartNumbers []int32 `json:"part_numbers"`
}

// DirectParts signs presigned URLs for the requested multipart part numbers.
func (h *UploadController) DirectParts(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusUnauthorized, "UNAUTHENTICATED", "Please sign in"))
		return
	}
	if h.uploads == nil || !h.uploads.Enabled() {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusServiceUnavailable, service.UploadDisabled, "Uploads are disabled"))
		return
	}
	sessionID, ok := uploadRecordID(c)
	if !ok {
		return
	}
	var body directPartsBody
	if err := c.ShouldBindJSON(&body); err != nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, service.UploadInvalid, "Invalid part request"))
		return
	}
	parts, apiErr := h.uploads.DirectParts(c.Request.Context(), user.ID, sessionID, body.PartNumbers)
	if apiErr != nil {
		common.Fail(c, apiErr)
		return
	}
	common.Success(c, gin.H{"parts": parts})
}

// DirectComplete finalizes a browser-direct upload and records its history.
func (h *UploadController) DirectComplete(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusUnauthorized, "UNAUTHENTICATED", "Please sign in"))
		return
	}
	if h.uploads == nil || !h.uploads.Enabled() {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusServiceUnavailable, service.UploadDisabled, "Uploads are disabled"))
		return
	}
	sessionID, ok := uploadRecordID(c)
	if !ok {
		return
	}
	receipt, apiErr := h.uploads.DirectComplete(c.Request.Context(), user.ID, sessionID)
	if apiErr != nil {
		common.Fail(c, apiErr)
		return
	}
	if recErr := model.RecordUpload(&model.Upload{
		OwnerID:    user.ID,
		Kind:       receipt.Kind,
		Visibility: receipt.Visibility,
		Name:       receipt.Name,
		Path:       receipt.Path,
		Size:       receipt.Size,
		ETag:       receipt.ETag,
	}); recErr != nil {
		log.Printf("WARN upload: record history failed: %v", recErr)
		common.Fail(c, uploadHistoryError())
		return
	}
	common.Success(c, receipt)
}

// uploadHistoryError reports that the S3 object is stored but its "我的上传"
// history row could not be written. Retrying the upload is safe and converges.
func uploadHistoryError() *common.APIError {
	return common.NewAPIErrorStatus(http.StatusInternalServerError, "UPLOAD_HISTORY_FAILED",
		"The file was stored, but it could not be added to your upload history. Upload it again to retry.")
}

// DirectAbort cancels an unfinished direct upload session.
func (h *UploadController) DirectAbort(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusUnauthorized, "UNAUTHENTICATED", "Please sign in"))
		return
	}
	if h.uploads == nil || !h.uploads.Enabled() {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusServiceUnavailable, service.UploadDisabled, "Uploads are disabled"))
		return
	}
	sessionID, ok := uploadRecordID(c)
	if !ok {
		return
	}
	if apiErr := h.uploads.DirectAbort(c.Request.Context(), user.ID, sessionID); apiErr != nil {
		common.Fail(c, apiErr)
		return
	}
	common.Success(c, gin.H{"aborted": true, "id": sessionID})
}

// uploadFileView is one row in "我的上传".
type uploadFileView struct {
	ID        uint64    `json:"id"`
	Path      string    `json:"path"`
	Size      int64     `json:"size"`
	UpdatedAt time.Time `json:"updated_at"`
}

// uploadGroupView groups the caller's files by kind + visibility + destination.
type uploadGroupView struct {
	Kind       string           `json:"kind"`
	Visibility string           `json:"visibility"`
	Name       string           `json:"name"`
	FileCount  int              `json:"file_count"`
	TotalSize  int64            `json:"total_size"`
	UpdatedAt  time.Time        `json:"updated_at"`
	Files      []uploadFileView `json:"files"`
}

// Mine lists the signed-in user's own upload history, newest first. Private
// uploads only ever appear here (never in the shared catalog) and their
// download/delete routes verify ownership by this same user id.
func (h *UploadController) Mine(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusUnauthorized, "UNAUTHENTICATED", "Please sign in"))
		return
	}
	kind := strings.ToLower(strings.TrimSpace(c.Query("kind")))
	if kind != "" && kind != service.UploadKindModel && kind != service.UploadKindDataset {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, service.UploadInvalid, "kind must be model or dataset"))
		return
	}
	visibility := strings.ToLower(strings.TrimSpace(c.Query("visibility")))
	if visibility != "" && visibility != service.VisibilityPrivate && visibility != service.VisibilityPublic {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, service.UploadInvalid, "visibility must be private or public"))
		return
	}
	rows, err := model.ListUploadsByOwner(user.ID, kind, visibility)
	if err != nil {
		log.Printf("WARN upload: list history failed: %v", err)
		common.Fail(c, common.NewAPIErrorStatus(http.StatusInternalServerError, "UPLOAD_HISTORY_FAILED", "Could not load upload history"))
		return
	}
	groups := make([]uploadGroupView, 0)
	index := map[string]int{}
	for _, row := range rows {
		key := row.Kind + "|" + row.Visibility + "|" + row.Name
		pos, ok := index[key]
		if !ok {
			pos = len(groups)
			index[key] = pos
			groups = append(groups, uploadGroupView{
				Kind:       row.Kind,
				Visibility: row.Visibility,
				Name:       row.Name,
				UpdatedAt:  row.UpdatedAt,
				Files:      []uploadFileView{},
			})
		}
		groups[pos].Files = append(groups[pos].Files, uploadFileView{
			ID:        row.ID,
			Path:      row.Path,
			Size:      row.Size,
			UpdatedAt: row.UpdatedAt,
		})
		groups[pos].FileCount++
		groups[pos].TotalSize += row.Size
		if row.UpdatedAt.After(groups[pos].UpdatedAt) {
			groups[pos].UpdatedAt = row.UpdatedAt
		}
	}
	common.Success(c, gin.H{"groups": groups})
}

func uploadRecordID(c *gin.Context) (uint64, bool) {
	raw := c.Param("id")
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id == 0 {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, service.UploadInvalid, "invalid upload id"))
		return 0, false
	}
	return id, true
}

func (h *UploadController) ownedUpload(c *gin.Context) (*model.Upload, bool) {
	user := middleware.CurrentUser(c)
	if user == nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusUnauthorized, "UNAUTHENTICATED", "Please sign in"))
		return nil, false
	}
	id, ok := uploadRecordID(c)
	if !ok {
		return nil, false
	}
	rec, err := model.GetUploadForOwner(user.ID, id)
	if err != nil {
		log.Printf("WARN upload: lookup failed: %v", err)
		common.Fail(c, common.NewAPIErrorStatus(http.StatusInternalServerError, "UPLOAD_HISTORY_FAILED", "Could not load the upload"))
		return nil, false
	}
	if rec == nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "UPLOAD_NOT_FOUND", "Upload not found"))
		return nil, false
	}
	return rec, true
}

// Download signs a GET URL for one of the caller's own uploaded files.
func (h *UploadController) Download(c *gin.Context) {
	rec, ok := h.ownedUpload(c)
	if !ok {
		return
	}
	url, expiresAt, apiErr := h.uploads.PresignDownload(c.Request.Context(), *rec)
	if apiErr != nil {
		common.Fail(c, apiErr)
		return
	}
	common.Success(c, gin.H{
		"url":        url,
		"expires_at": expiresAt,
		"filename":   path.Base(rec.Path),
		"size":       rec.Size,
	})
}

// Delete removes one private uploaded file from S3 and the history. Public
// files share a destination prefix and are intentionally not deletable here.
func (h *UploadController) Delete(c *gin.Context) {
	rec, ok := h.ownedUpload(c)
	if !ok {
		return
	}
	if apiErr := h.uploads.DeleteObject(c.Request.Context(), *rec); apiErr != nil {
		common.Fail(c, apiErr)
		return
	}
	if err := model.DeleteUpload(rec.ID); err != nil {
		log.Printf("WARN upload: delete history failed: %v", err)
		common.Fail(c, common.NewAPIErrorStatus(http.StatusInternalServerError, "UPLOAD_HISTORY_FAILED", "The file was removed but its history could not be updated"))
		return
	}
	common.Success(c, gin.H{"deleted": true, "id": rec.ID})
}

type registerUploadBody struct {
	Kind         string `json:"kind"`
	Visibility   string `json:"visibility"`
	Name         string `json:"name"`
	DisplayName  string `json:"display_name"`
	Description  string `json:"description"`
	Publisher    string `json:"publisher"`
	License      string `json:"license"`
	Task         string `json:"task"`
	Tags         string `json:"tags"`
	Architecture string `json:"architecture"`
	Quantization string `json:"quantization"`
	Format       string `json:"format"`
	Size         string `json:"size"`
	RecordCount  *int64 `json:"record_count"`
	Overview     string `json:"overview"`
}

// Register creates the ModelVersion / Dataset CR pointing at the uploaded
// prefix. Public entries are shared; private entries stay owner-only.
func (h *UploadController) Register(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusUnauthorized, "UNAUTHENTICATED", "Please sign in"))
		return
	}
	var body registerUploadBody
	if err := c.ShouldBindJSON(&body); err != nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, service.RegisterInvalid, "Invalid registration payload"))
		return
	}
	if h.registrar == nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusServiceUnavailable, service.RegisterDisabled, "Catalog registration is unavailable"))
		return
	}
	// Only register a prefix this user actually uploaded with the same
	// visibility. This keeps the catalog from gaining entries that point at
	// nothing, and prevents promoting another visibility's files.
	visibility := strings.ToLower(strings.TrimSpace(body.Visibility))
	if visibility == "" {
		visibility = service.VisibilityPublic
	}
	if visibility != service.VisibilityPrivate && visibility != service.VisibilityPublic {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, service.RegisterInvalid, "visibility must be private or public"))
		return
	}
	kind := strings.ToLower(strings.TrimSpace(body.Kind))
	if kind == service.UploadKindModel || kind == service.UploadKindDataset {
		rows, err := model.ListUploadsByOwner(user.ID, kind, visibility)
		if err != nil {
			log.Printf("WARN upload: verify registration history failed: %v", err)
			common.Fail(c, common.NewAPIErrorStatus(http.StatusInternalServerError, "UPLOAD_HISTORY_FAILED", "Could not verify uploaded files"))
			return
		}
		targetName, normErr := service.NormalizeUploadName(body.Name)
		if normErr != nil {
			common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, service.RegisterInvalid, "invalid name: "+normErr.Error()))
			return
		}
		uploaded := false
		for _, row := range rows {
			rowName, err := service.NormalizeUploadName(row.Name)
			if err == nil && rowName == targetName {
				uploaded = true
				break
			}
		}
		if !uploaded {
			common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, service.RegisterInvalid, "Upload files to this destination before registering"))
			return
		}
	}
	receipt, apiErr := h.registrar.Register(c.Request.Context(), service.RegisterRequest{
		Kind:         body.Kind,
		Visibility:   visibility,
		Name:         body.Name,
		UserID:       user.ID,
		DisplayName:  body.DisplayName,
		Description:  body.Description,
		Publisher:    body.Publisher,
		License:      body.License,
		Task:         body.Task,
		Tags:         body.Tags,
		Architecture: body.Architecture,
		Quantization: body.Quantization,
		Format:       body.Format,
		Size:         body.Size,
		RecordCount:  body.RecordCount,
		Overview:     body.Overview,
	})
	if apiErr != nil {
		common.Fail(c, apiErr)
		return
	}
	common.Success(c, receipt)
}
