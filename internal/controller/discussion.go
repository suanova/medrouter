package controller

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/middleware"
	"github.com/suanova/medrouter/internal/service"
)

const (
	discussionThreadDefaultLimit = 20
	discussionThreadMaxLimit     = 100
	discussionReplyDefaultLimit  = 50
	discussionReplyMaxLimit      = 200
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

// resolveTarget checks that the requested catalog target is visible to the
// caller and returns its canonical name. Version aliases resolve to the same
// canonical subject, so discussions are never split across alias URLs.
// When the catalog is unavailable it reports not found instead of exposing an
// empty discussion list for an unknown target.
func (h *DiscussionController) resolveTarget(c *gin.Context, kind string) (string, bool) {
	raw := c.Param("name")
	switch kind {
	case service.DiscussionKindModel:
		if h.models == nil {
			return "", false
		}
		detail, found := h.models.DetailFor(c.Request.Context(), raw, viewerUserID(c))
		if !found || detail == nil || detail.Model == "" {
			return "", false
		}
		return detail.Model, true
	case service.DiscussionKindDataset:
		if h.datasets == nil {
			return "", false
		}
		detail, found := h.datasets.DetailFor(c.Request.Context(), raw, viewerUserID(c))
		if !found || detail == nil || detail.Dataset == "" {
			return "", false
		}
		return detail.Dataset, true
	default:
		return "", false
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

func parseDiscussionPage(c *gin.Context, defaultLimit, maxLimit int) (int, int) {
	limit := defaultLimit
	offset := 0
	if raw := c.Query("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	if raw := c.Query("offset"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			offset = n
		}
	}
	return limit, offset
}

func (h *DiscussionController) list(c *gin.Context, kind string) {
	targetName, ok := h.resolveTarget(c, kind)
	if !ok {
		failTargetNotFound(c, kind)
		return
	}
	limit, offset := parseDiscussionPage(c, discussionThreadDefaultLimit, discussionThreadMaxLimit)
	list, apiErr := h.discussions.ListThreads(kind, targetName, viewerUserID(c), h.isRoot(c), limit, offset)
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
	targetName, ok := h.resolveTarget(c, kind)
	if !ok {
		failTargetNotFound(c, kind)
		return
	}
	var req createThreadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_REQUEST", "Invalid request body"))
		return
	}
	thread, apiErr := h.discussions.CreateThread(*userID, h.isRoot(c), kind, targetName, req.Title, req.Body)
	if apiErr != nil {
		common.Fail(c, apiErr)
		return
	}
	common.Success(c, thread)
}

func (h *DiscussionController) listReplies(c *gin.Context, kind string) {
	targetName, ok := h.resolveTarget(c, kind)
	if !ok {
		failTargetNotFound(c, kind)
		return
	}
	threadID, ok := parseDiscussionID(c.Param("id"))
	if !ok {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_ID", "Invalid discussion id"))
		return
	}
	limit, offset := parseDiscussionPage(c, discussionReplyDefaultLimit, discussionReplyMaxLimit)
	list, apiErr := h.discussions.ListReplies(kind, targetName, threadID, viewerUserID(c), h.isRoot(c), limit, offset)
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
	targetName, ok := h.resolveTarget(c, kind)
	if !ok {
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
	reply, apiErr := h.discussions.CreateReply(*userID, h.isRoot(c), kind, targetName, threadID, req.Body)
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
	// Reject non-administrators before touching catalog or discussion state so
	// moderation probes cannot distinguish existing records from missing ones.
	if !h.isRoot(c) {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusForbidden, "FORBIDDEN", "Only administrators can delete discussions"))
		return
	}
	targetName, ok := h.resolveTarget(c, kind)
	if !ok {
		failTargetNotFound(c, kind)
		return
	}
	threadID, ok := parseDiscussionID(c.Param("id"))
	if !ok {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_ID", "Invalid discussion id"))
		return
	}
	if apiErr := h.discussions.DeleteThread(*userID, true, kind, targetName, threadID); apiErr != nil {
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
	if !h.isRoot(c) {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusForbidden, "FORBIDDEN", "Only administrators can delete replies"))
		return
	}
	targetName, ok := h.resolveTarget(c, kind)
	if !ok {
		failTargetNotFound(c, kind)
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
	if apiErr := h.discussions.DeleteReply(*userID, true, kind, targetName, threadID, replyID); apiErr != nil {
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
