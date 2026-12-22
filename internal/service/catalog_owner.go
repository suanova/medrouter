package service

import (
	"strconv"
	"strings"
)

// catalogOwnerID reads the uploader's user ID recorded by upload registration.
// Plain catalog CRs created outside the upload flow have no owner annotation,
// so they report zero and never match a "mine" filter.
func catalogOwnerID(annotations map[string]string) int64 {
	raw := strings.TrimSpace(annotations[annotationOwnerID])
	if raw == "" {
		return 0
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}
