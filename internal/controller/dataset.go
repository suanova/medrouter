package controller

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/service"
)

type DatasetController struct {
	catalog *service.DatasetCatalog
	files   *service.FilesService
}

func NewDatasetController(catalog *service.DatasetCatalog, files *service.FilesService) *DatasetController {
	return &DatasetController{catalog: catalog, files: files}
}

func (h *DatasetController) List(c *gin.Context) {
	mine := c.Query("mine") == "1" || strings.EqualFold(c.Query("mine"), "true")
	viewerID := viewerUserID(c)
	if !catalogPageRequested(c) {
		common.Success(c, h.catalog.ListFor(c.Request.Context(), viewerID, mine))
		return
	}

	limit, ok := parseCatalogLimit(c, service.DefaultDatasetPageLimit)
	if !ok {
		return
	}
	page, err := h.catalog.PageFor(c.Request.Context(), viewerID, service.DatasetQuery{
		Q:      c.Query("q"),
		Task:   c.Query("task"),
		Sort:   c.Query("sort"),
		Mine:   mine,
		Limit:  limit,
		Cursor: c.Query("cursor"),
	})
	if err != nil {
		if errors.Is(err, service.ErrInvalidCursor) {
			failInvalidCursor(c)
			return
		}
		common.Fail(c, common.NewAPIErrorStatus(http.StatusInternalServerError, "INTERNAL_ERROR", "Internal server error"))
		return
	}
	common.Success(c, page)
}

func (h *DatasetController) Get(c *gin.Context) {
	detail, found := h.catalog.DetailFor(c.Request.Context(), c.Param("name"), viewerUserID(c))
	if detail != nil && !detail.Available {
		// A cluster-side failure is not a missing dataset: keep the 200 envelope
		// so the page can show a retryable unavailable state.
		common.Success(c, detail)
		return
	}
	if !found {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "DATASET_NOT_FOUND", "Dataset not found"))
		return
	}
	common.Success(c, detail)
}

// Files lists one directory level of a dataset version. Browsing is public;
// download (Download) is the authenticated action.
func (h *DatasetController) Files(c *gin.Context) {
	if h.files == nil {
		common.Success(c, &service.FileListing{
			FilesStatus: service.FilesStatus{
				Available:   false,
				Reason:      service.FilesDisabled,
				Message:     "File browsing is disabled for this deployment.",
				Retryable:   false,
				GeneratedAt: time.Now().UTC(),
			},
			Entries: []service.FileEntry{},
		})
		return
	}

	if !h.canAccess(c) {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "DATASET_VERSION_NOT_FOUND", "Dataset version not found"))
		return
	}
	limit := 0
	if raw := c.Query("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			limit = parsed
		}
	}
	ctx := service.WithViewerID(c.Request.Context(), viewerUserID(c))
	files, found := h.files.List(ctx, c.Param("name"), c.Query("ref"), c.Query("prefix"), c.Query("cursor"), limit)
	if !found {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "DATASET_VERSION_NOT_FOUND", "Dataset version not found"))
		return
	}
	common.Success(c, files)
}

// Download signs a short-lived GET URL for one file. The route sits behind
// RequireAuth, so the caller is a signed-in user.
func (h *DatasetController) Download(c *gin.Context) {
	if !h.canAccess(c) {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "DATASET_VERSION_NOT_FOUND", "Dataset version not found"))
		return
	}
	downloadFile(c, h.files, fileNotFound{
		code:    "DATASET_VERSION_NOT_FOUND",
		message: "Dataset version not found",
	})
}

// Preview describes one dataset file and, for text, returns its first window.
func (h *DatasetController) Preview(c *gin.Context) {
	if !h.canAccess(c) {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "DATASET_VERSION_NOT_FOUND", "Dataset version not found"))
		return
	}
	previewFile(c, h.files, fileNotFound{
		code:    "DATASET_VERSION_NOT_FOUND",
		message: "Dataset version not found",
	})
}

// Content streams an image or PDF so the object store stays private.
func (h *DatasetController) Content(c *gin.Context) {
	if !h.canAccess(c) {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "DATASET_VERSION_NOT_FOUND", "Dataset version not found"))
		return
	}
	contentFile(c, h.files, fileNotFound{
		code:    "DATASET_VERSION_NOT_FOUND",
		message: "Dataset version not found",
	})
}

// downloadErrorStatus maps a stable file reason onto an appropriate HTTP
// status. Object-store failures are upstream (5xx), not client errors.
func downloadErrorStatus(reason string) (int, string) {
	switch reason {
	case service.FilesInvalidPath:
		return http.StatusBadRequest, service.FilesInvalidPath
	case service.FilesNotFound:
		return http.StatusNotFound, "FILE_NOT_FOUND"
	case service.FilesTooLarge:
		return http.StatusRequestEntityTooLarge, service.FilesTooLarge
	case service.FilesQuotaExceeded:
		return http.StatusTooManyRequests, service.FilesQuotaExceeded
	case service.FilesDisabled, service.FilesUnsupportedStorage, service.FilesURIMissing:
		return http.StatusServiceUnavailable, reason
	case service.FilesAuth:
		return http.StatusBadGateway, reason
	case service.FilesUnavailable:
		return http.StatusServiceUnavailable, reason
	case service.FilesTimeout:
		return http.StatusGatewayTimeout, reason
	default:
		// Catalog reasons (DISABLED, NO_CLUSTER, CRD_MISSING, ...) mean the
		// version could not be resolved at all.
		return http.StatusServiceUnavailable, reason
	}
}

// canAccess rejects file requests for private dataset versions owned by another
// user. Public versions are always allowed; an unavailable catalog lets the
// file browser report the catalog error instead of a misleading 404.
func (h *DatasetController) canAccess(c *gin.Context) bool {
	if h.catalog == nil {
		return true
	}
	return h.catalog.CanAccessVersion(c.Request.Context(), c.Param("name"), c.Query("ref"), viewerUserID(c))
}
