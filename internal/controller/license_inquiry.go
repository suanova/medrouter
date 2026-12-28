package controller

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/middleware"
	"github.com/suanova/medrouter/internal/model"
	"github.com/suanova/medrouter/internal/service"
)

// LicenseInquiryController serves the "申请授权 / 联系发布方" dialog on
// commercial-licence model and dataset detail pages. Submission requires a
// signed-in user; reading the leads is administrator-only.
type LicenseInquiryController struct {
	inquiries *service.LicenseInquiryService
	models    *service.ModelCatalog
	datasets  *service.DatasetCatalog
}

func NewLicenseInquiryController(inquiries *service.LicenseInquiryService, models *service.ModelCatalog, datasets *service.DatasetCatalog) *LicenseInquiryController {
	return &LicenseInquiryController{inquiries: inquiries, models: models, datasets: datasets}
}

type createLicenseInquiryRequest struct {
	// Publisher is the publisher shown in the dialog the user submitted from.
	// Comparing it with the catalog rejects a lead that would be attributed
	// to a different publisher after an intervening catalog update.
	Publisher    string `json:"publisher"`
	Organization string `json:"organization"`
	Contact      string `json:"contact"`
	Purpose      string `json:"purpose"`
}

// CreateModel records one inquiry for a visible commercial model. The model
// name is resolved from the catalog so alias URLs never split leads across
// names, and the publisher snapshot comes from the catalog rather than the
// request.
func (h *LicenseInquiryController) CreateModel(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusUnauthorized, "UNAUTHENTICATED", "Please sign in"))
		return
	}
	if h.models == nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "MODEL_NOT_FOUND", "Model not found"))
		return
	}
	detail, found := h.models.DetailFor(c.Request.Context(), c.Param("name"), viewerUserID(c))
	if !found || detail == nil || detail.Model == "" {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "MODEL_NOT_FOUND", "Model not found"))
		return
	}
	if !service.IsCommercialLicense(detail.License) {
		common.Fail(c, common.NewAPIError("MODEL_NOT_COMMERCIAL", "This model does not use a commercial licence"))
		return
	}
	h.submit(c, user.ID, user.Username, model.LicenseInquiryResourceModel, detail.Model, detail.Publisher)
}

// CreateDataset records one inquiry for a visible commercial dataset. Like
// models, the canonical dataset name and publisher come from the catalog.
func (h *LicenseInquiryController) CreateDataset(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusUnauthorized, "UNAUTHENTICATED", "Please sign in"))
		return
	}
	if h.datasets == nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "DATASET_NOT_FOUND", "Dataset not found"))
		return
	}
	detail, found := h.datasets.DetailFor(c.Request.Context(), c.Param("name"), viewerUserID(c))
	if !found || detail == nil || detail.Dataset == "" {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusNotFound, "DATASET_NOT_FOUND", "Dataset not found"))
		return
	}
	if !service.IsCommercialLicense(detail.License) {
		common.Fail(c, common.NewAPIError("DATASET_NOT_COMMERCIAL", "This dataset does not use a commercial licence"))
		return
	}
	h.submit(c, user.ID, user.Username, model.LicenseInquiryResourceDataset, detail.Dataset, detail.Publisher)
}

func (h *LicenseInquiryController) submit(c *gin.Context, userID int64, username, resourceType, name, publisher string) {
	var req createLicenseInquiryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_REQUEST", "Invalid request body"))
		return
	}
	if strings.TrimSpace(req.Publisher) != publisher {
		common.Fail(c, common.NewAPIError("CATALOG_CHANGED", "Details changed. Please reload the page and submit again."))
		return
	}
	inquiry, apiErr := h.inquiries.Create(service.LicenseInquiryInput{
		ResourceType: resourceType,
		ResourceName: name,
		Publisher:    publisher,
		UserID:       userID,
		Username:     username,
		Organization: req.Organization,
		Contact:      req.Contact,
		Purpose:      req.Purpose,
	})
	if apiErr != nil {
		common.Fail(c, apiErr)
		return
	}
	common.Success(c, inquiry)
}

// List exposes the inquiries to administrators.
func (h *LicenseInquiryController) List(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil || !user.IsRoot() {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusForbidden, "FORBIDDEN", "Administrator access required"))
		return
	}
	limit := 50
	offset := 0
	if raw := c.Query("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	if raw := c.Query("offset"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			offset = n
		}
	}
	list, apiErr := h.inquiries.List(limit, offset)
	if apiErr != nil {
		common.Fail(c, apiErr)
		return
	}
	common.Success(c, list)
}
