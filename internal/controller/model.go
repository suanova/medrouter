package controller

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/service"
)

type ModelController struct {
	catalog *service.ModelCatalog
	files   *service.FilesService
}

func NewModelController(catalog *service.ModelCatalog, files *service.FilesService) *ModelController {
	return &ModelController{catalog: catalog, files: files}
}

func (h *ModelController) List(c *gin.Context) {
	mine := c.Query("mine") == "1" || strings.EqualFold(c.Query("mine"), "true")
	common.Success(c, h.catalog.ListFor(c.Request.Context(), viewerUserID(c), mine))
}

func (h *ModelController) Get(c *gin.Context) {
	detail, found := h.catalog.DetailFor(c.Request.Context(), c.Param("name"), viewerUserID(c))
	if detail != nil && !detail.Available {
		// A cluster-side failure is not a missing model: keep the 200 envelope
		// so the page can show a retryable unavailable state.
		common.Success(c, detail)
		return
	}
	if !found {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "MODEL_NOT_FOUND", "Model not found"))
		return
	}
	common.Success(c, detail)
}

// Files lists one directory level of a model version. Browsing is public;
// download (Download) is the authenticated action.
func (h *ModelController) Files(c *gin.Context) {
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
		common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "MODEL_VERSION_NOT_FOUND", "Model version not found"))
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
		common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "MODEL_VERSION_NOT_FOUND", "Model version not found"))
		return
	}
	common.Success(c, files)
}

// Download signs a short-lived GET URL for one model file. The route sits
// behind RequireAuth, so the caller is a signed-in user.
func (h *ModelController) Download(c *gin.Context) {
	if !h.canAccess(c) {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "MODEL_VERSION_NOT_FOUND", "Model version not found"))
		return
	}
	downloadFile(c, h.files, fileNotFound{
		code:    "MODEL_VERSION_NOT_FOUND",
		message: "Model version not found",
	})
}

// Preview describes one model file and, for text, returns its first window.
func (h *ModelController) Preview(c *gin.Context) {
	if !h.canAccess(c) {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "MODEL_VERSION_NOT_FOUND", "Model version not found"))
		return
	}
	previewFile(c, h.files, fileNotFound{
		code:    "MODEL_VERSION_NOT_FOUND",
		message: "Model version not found",
	})
}

// Content streams an image or PDF so the object store stays private.
func (h *ModelController) Content(c *gin.Context) {
	if !h.canAccess(c) {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "MODEL_VERSION_NOT_FOUND", "Model version not found"))
		return
	}
	contentFile(c, h.files, fileNotFound{
		code:    "MODEL_VERSION_NOT_FOUND",
		message: "Model version not found",
	})
}

// canAccess rejects file requests for private versions that belong to another
// user. Public versions are always allowed; an unavailable catalog lets the
// file browser report the catalog error instead of a misleading 404.
func (h *ModelController) canAccess(c *gin.Context) bool {
	if h.catalog == nil {
		return true
	}
	return h.catalog.CanAccessVersion(c.Request.Context(), c.Param("name"), c.Query("ref"), viewerUserID(c))
}
