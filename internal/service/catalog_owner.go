package service

import (
	"strconv"
	"strings"
)

// catalogOwnerID reads the uploader's user ID recorded by upload registration.
// Plain catalog CRs created outside the upload flow have no owner annotation,
// so they report zero and never match a "mine" filter.
// catalogVisibility returns "private" only when the CR explicitly opted out of
// the shared catalog. Catalog CRs created outside the upload flow have no
// visibility annotation and are treated as public for compatibility.
func catalogVisibility(annotations map[string]string) string {
	if strings.EqualFold(strings.TrimSpace(annotations[annotationVisibility]), VisibilityPrivate) {
		return VisibilityPrivate
	}
	return VisibilityPublic
}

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
