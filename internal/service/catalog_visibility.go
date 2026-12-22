package service

import (
	"strings"

	"github.com/suanova/medrouter/internal/kube"
)

// catalogViewer describes who is reading a catalog response. The public
// catalog excludes private entries; "mine" returns the viewer's own entries
// regardless of visibility, and private entries stay readable only by owner.
func includeModelVersionForViewer(v kube.ModelVersion, viewerID int64) bool {
	if catalogVisibility(v.Metadata.Annotations) != VisibilityPrivate {
		return true
	}
	return viewerID > 0 && catalogOwnerID(v.Metadata.Annotations) == viewerID
}

func includeDatasetForViewer(d kube.Dataset, viewerID int64) bool {
	if catalogVisibility(d.Metadata.Annotations) != VisibilityPrivate {
		return true
	}
	return viewerID > 0 && catalogOwnerID(d.Metadata.Annotations) == viewerID
}

func filterModelVersionsForViewer(mvs []kube.ModelVersion, viewerID int64) []kube.ModelVersion {
	out := make([]kube.ModelVersion, 0, len(mvs))
	for _, mv := range mvs {
		if includeModelVersionForViewer(mv, viewerID) {
			out = append(out, mv)
		}
	}
	return out
}

func filterDatasetsForViewer(datasets []kube.Dataset, viewerID int64) []kube.Dataset {
	out := make([]kube.Dataset, 0, len(datasets))
	for _, d := range datasets {
		if includeDatasetForViewer(d, viewerID) {
			out = append(out, d)
		}
	}
	return out
}

func filterModelList(list *ModelList, viewerID int64, mine bool) *ModelList {
	out := *list
	out.Models = make([]ModelSummary, 0, len(list.Models))
	versionTotal := 0
	for _, m := range list.Models {
		if mine {
			if viewerID <= 0 || m.OwnerID != viewerID {
				continue
			}
		} else if strings.EqualFold(m.Visibility, VisibilityPrivate) {
			continue
		}
		out.Models = append(out.Models, m)
		versionTotal += m.VersionCount
	}
	out.Total = len(out.Models)
	out.VersionTotal = versionTotal
	if mine {
		out.ProfileTotal = 0
	}
	return &out
}

func filterDatasetList(list *DatasetList, viewerID int64, mine bool) *DatasetList {
	out := *list
	out.Datasets = make([]DatasetSummary, 0, len(list.Datasets))
	versionTotal := 0
	for _, d := range list.Datasets {
		if mine {
			if viewerID <= 0 || d.OwnerID != viewerID {
				continue
			}
		} else if strings.EqualFold(d.Visibility, VisibilityPrivate) {
			continue
		}
		out.Datasets = append(out.Datasets, d)
		versionTotal += d.VersionCount
	}
	out.Total = len(out.Datasets)
	out.VersionTotal = versionTotal
	return &out
}
