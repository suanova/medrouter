package controller

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/middleware"
	"github.com/suanova/medrouter/internal/service"
)

// DiscussionController serves the "交流反馈" tab on model and dataset detail
// pages. Reads are public (subject to the target being visible to the caller);
// writes require a signed-in user.
type DiscussionController struct {
	discussions *service.DiscussionService
	models      *service.ModelCatalog
	datasets    *service.DatasetCatalog
}

func NewDiscussionController(discussions *service.DiscussionService, models *service.ModelCatalog, datasets *service.DatasetCatalog) *DiscussionController {
	return &DiscussionController{discussions: discussions, models: models, datasets: datasets}
}

func (h *DiscussionController) requireUser(c *gin.Context) (*int64, bool) {
	user := middleware.CurrentUser(c)
	if user == nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusUnauthorized, "UNAUTHENTICATED", "Please sign in"))
		return nil, false
	}
	return &user.ID, true
}

func (h *DiscussionController) isRoot(c *gin.Context) bool {
	user := middleware.CurrentUser(c)
	return user != nil && user.IsRoot()
}

// canViewTarget hides discussions for private targets the caller cannot see
// and reports unknown targets as not found. When the matching catalog is
// unavailable it returns false so the caller gets a clear not-found rather
// than an empty discussion list for an unknown target.
func (h *DiscussionController) canViewTarget(c *gin.Context, kind string) bool {
	name := c.Param("name")
	switch kind {
	case service.DiscussionKindModel:
		if h.models == nil {
			return true
		}
		_, found := h.models.DetailFor(c.Request.Context(), name, viewerUserID(c))
		return found
	case service.DiscussionKindDataset:
		if h.datasets == nil {
			return true
		}
		_, found := h.datasets.DetailFor(c.Request.Context(), name, viewerUserID(c))
		return found
	default:
		return false
	}
}

func failTargetNotFound(c *gin.Context, kind string) {
	if kind == service.DiscussionKindDataset {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "DATASET_NOT_FOUND", "Dataset not found"))
		return
	}
	common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "MODEL_NOT_FOUND", "Model not found"))
}

func parseDiscussionID(raw string) (int64, bool) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func (h *DiscussionController) list(c *gin.Context, kind string) {
	if !h.canViewTarget(c, kind) {
		failTargetNotFound(c, kind)
		return
	}
	list, apiErr := h.discussions.ListThreads(kind, c.Param("name"), viewerUserID(c), h.isRoot(c))
	if apiErr != nil {
		common.Fail(c, apiErr)
		return
	}
	common.Success(c, list)
}

type createThreadRequest struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

func (h *DiscussionController) create(c *gin.Context, kind string) {
	userID, ok := h.requireUser(c)
	if !ok {
		return
	}
	if !h.canViewTarget(c, kind) {
		failTargetNotFound(c, kind)
		return
	}
	var req createThreadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_REQUEST", "Invalid request body"))
		return
	}
	thread, apiErr := h.discussions.CreateThread(*userID, h.isRoot(c), kind, c.Param("name"), req.Title, req.Body)
	if apiErr != nil {
		common.Fail(c, apiErr)
		return
	}
	common.Success(c, thread)
}

func (h *DiscussionController) listReplies(c *gin.Context, kind string) {
	if !h.canViewTarget(c, kind) {
		failTargetNotFound(c, kind)
		return
	}
	threadID, ok := parseDiscussionID(c.Param("id"))
	if !ok {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_ID", "Invalid discussion id"))
		return
	}
	list, apiErr := h.discussions.ListReplies(kind, c.Param("name"), threadID, viewerUserID(c), h.isRoot(c))
	if apiErr != nil {
		common.Fail(c, apiErr)
		return
	}
	common.Success(c, list)
}

type createReplyRequest struct {
	Body string `json:"body"`
}

func (h *DiscussionController) reply(c *gin.Context, kind string) {
	userID, ok := h.requireUser(c)
	if !ok {
		return
	}
	if !h.canViewTarget(c, kind) {
		failTargetNotFound(c, kind)
		return
	}
	threadID, ok := parseDiscussionID(c.Param("id"))
	if !ok {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_ID", "Invalid discussion id"))
		return
	}
	var req createReplyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_REQUEST", "Invalid request body"))
		return
	}
	reply, apiErr := h.discussions.CreateReply(*userID, h.isRoot(c), kind, c.Param("name"), threadID, req.Body)
	if apiErr != nil {
		common.Fail(c, apiErr)
		return
	}
	common.Success(c, reply)
}

func (h *DiscussionController) deleteThread(c *gin.Context, kind string) {
	userID, ok := h.requireUser(c)
	if !ok {
		return
	}
	threadID, ok := parseDiscussionID(c.Param("id"))
	if !ok {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_ID", "Invalid discussion id"))
		return
	}
	if apiErr := h.discussions.DeleteThread(*userID, h.isRoot(c), kind, c.Param("name"), threadID); apiErr != nil {
		common.Fail(c, apiErr)
		return
	}
	common.Success(c, gin.H{"id": threadID})
}

func (h *DiscussionController) deleteReply(c *gin.Context, kind string) {
	userID, ok := h.requireUser(c)
	if !ok {
		return
	}
	threadID, ok := parseDiscussionID(c.Param("id"))
	if !ok {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_ID", "Invalid discussion id"))
		return
	}
	replyID, ok := parseDiscussionID(c.Param("replyId"))
	if !ok {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_ID", "Invalid reply id"))
		return
	}
	if apiErr := h.discussions.DeleteReply(*userID, h.isRoot(c), kind, c.Param("name"), threadID, replyID); apiErr != nil {
		common.Fail(c, apiErr)
		return
	}
	common.Success(c, gin.H{"id": replyID})
}

// Model routes -------------------------------------------------------------

func (h *DiscussionController) List(c *gin.Context)   { h.list(c, service.DiscussionKindModel) }
func (h *DiscussionController) Create(c *gin.Context) { h.create(c, service.DiscussionKindModel) }
func (h *DiscussionController) ListReplies(c *gin.Context) {
	h.listReplies(c, service.DiscussionKindModel)
}
func (h *DiscussionController) Reply(c *gin.Context)  { h.reply(c, service.DiscussionKindModel) }
func (h *DiscussionController) Delete(c *gin.Context) { h.deleteThread(c, service.DiscussionKindModel) }
func (h *DiscussionController) DeleteReply(c *gin.Context) {
	h.deleteReply(c, service.DiscussionKindModel)
}

// Dataset routes -----------------------------------------------------------

func (h *DiscussionController) DatasetList(c *gin.Context) { h.list(c, service.DiscussionKindDataset) }
func (h *DiscussionController) DatasetCreate(c *gin.Context) {
	h.create(c, service.DiscussionKindDataset)
}
func (h *DiscussionController) DatasetListReplies(c *gin.Context) {
	h.listReplies(c, service.DiscussionKindDataset)
}
func (h *DiscussionController) DatasetReply(c *gin.Context) {
	h.reply(c, service.DiscussionKindDataset)
}
func (h *DiscussionController) DatasetDelete(c *gin.Context) {
	h.deleteThread(c, service.DiscussionKindDataset)
}
func (h *DiscussionController) DatasetDeleteReply(c *gin.Context) {
	h.deleteReply(c, service.DiscussionKindDataset)
}
