package controller

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/service"
)

// catalogPageRequested reports whether the client asked for a paginated list.
// Requests without limit/cursor keep the legacy full-list shape so existing
// consumers (home, dashboard, studio) are unaffected.
func catalogPageRequested(c *gin.Context) bool {
	if _, ok := c.GetQuery("limit"); ok {
		return true
	}
	return strings.TrimSpace(c.Query("cursor")) != ""
}

func parseCatalogLimit(c *gin.Context, fallback int) (int, bool) {
	raw := strings.TrimSpace(c.Query("limit"))
	if raw == "" {
		return fallback, true
	}
	limit, err := strconv.Atoi(raw)
	if err != nil || limit < 1 {
		common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_LIMIT", "limit must be an integer between 1 and 100"))
		return 0, false
	}
	if limit > service.MaxCatalogPageLimit {
		limit = service.MaxCatalogPageLimit
	}
	return limit, true
}

func failInvalidCursor(c *gin.Context) {
	common.Fail(c, common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_CURSOR", "Invalid pagination cursor"))
}
