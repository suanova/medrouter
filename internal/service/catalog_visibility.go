package service

import (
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

func filterModelVersionsOwnedBy(mvs []kube.ModelVersion, viewerID int64) []kube.ModelVersion {
	out := make([]kube.ModelVersion, 0, len(mvs))
	if viewerID <= 0 {
		return out
	}
	for _, mv := range mvs {
		if catalogOwnerID(mv.Metadata.Annotations) == viewerID {
			out = append(out, mv)
		}
	}
	return out
}

func filterDatasetsOwnedBy(datasets []kube.Dataset, viewerID int64) []kube.Dataset {
	out := make([]kube.Dataset, 0, len(datasets))
	if viewerID <= 0 {
		return out
	}
	for _, d := range datasets {
		if catalogOwnerID(d.Metadata.Annotations) == viewerID {
			out = append(out, d)
		}
	}
	return out
}

// filterModelList rebuilds the list from the versions visible to the viewer
// BEFORE grouping. Filtering the finalized summaries is wrong for a group
// whose versions have different owners or visibilities: the latest version
// must be chosen from the versions this viewer may actually see.
func filterModelList(list *ModelList, mvs []kube.ModelVersion, profiles []kube.RuntimeProfile, viewerID int64, mine bool) *ModelList {
	visible := filterModelVersionsForViewer(mvs, viewerID)
	if mine {
		visible = filterModelVersionsOwnedBy(visible, viewerID)
	}
	built := BuildCatalogList(visible, profiles, nil, list.GeneratedAt)
	built.CatalogStatus = list.CatalogStatus
	built.Warning = list.Warning
	if mine {
		built.ProfileTotal = 0
	} else {
		built.ProfileTotal = list.ProfileTotal
	}
	return built
}

func filterDatasetList(list *DatasetList, datasets []kube.Dataset, viewerID int64, mine bool) *DatasetList {
	visible := filterDatasetsForViewer(datasets, viewerID)
	if mine {
		visible = filterDatasetsOwnedBy(visible, viewerID)
	}
	built := BuildDatasetList(visible, list.GeneratedAt)
	built.DatasetCatalogStatus = list.DatasetCatalogStatus
	return built
}
