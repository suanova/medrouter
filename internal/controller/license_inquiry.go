package controller

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/middleware"
	"github.com/suanova/medrouter/internal/service"
)

// LicenseInquiryController serves the "申请授权 / 联系发布方" dialog on
// commercial-licence model detail pages. Submission requires a signed-in user;
// reading the leads is administrator-only.
type LicenseInquiryController struct {
	inquiries *service.LicenseInquiryService
	models    *service.ModelCatalog
}

func NewLicenseInquiryController(inquiries *service.LicenseInquiryService, models *service.ModelCatalog) *LicenseInquiryController {
	return &LicenseInquiryController{inquiries: inquiries, models: models}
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

// Create records one inquiry for a visible commercial model. The model name
// is resolved from the catalog so alias URLs never split leads across names,
// and the publisher snapshot comes from the catalog rather than the request.
func (h *LicenseInquiryController) Create(c *gin.Context) {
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

	var req createLicenseInquiryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_REQUEST", "Invalid request body"))
		return
	}
	if strings.TrimSpace(req.Publisher) != detail.Publisher {
		common.Fail(c, common.NewAPIError("CATALOG_CHANGED", "Model details changed. Please reload the page and submit again."))
		return
	}
	inquiry, apiErr := h.inquiries.Create(service.LicenseInquiryInput{
		ModelName:    detail.Model,
		Publisher:    detail.Publisher,
		UserID:       user.ID,
		Username:     user.Username,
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
