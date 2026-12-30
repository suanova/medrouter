package service

import (
	"context"
	"sort"
	"strings"
)

// DatasetQuery carries the server-side filtering, sorting and paging inputs
// for GET /api/datasets?limit=...
type DatasetQuery struct {
	Q      string
	Task   string
	Sort   string
	Mine   bool
	Limit  int
	Cursor string
}

type datasetCursor struct {
	Sort     string `json:"s"`
	Updated  int64  `json:"u"`
	Featured bool   `json:"f,omitempty"`
	Name     string `json:"n"`
	ID       string `json:"id"`
}

func normalizeDatasetSort(sortName string) string {
	switch sortName {
	case "updated", "name":
		return sortName
	default:
		return "updated"
	}
}

func datasetCursorFor(sortName string, d DatasetSummary) datasetCursor {
	return datasetCursor{
		Sort:     sortName,
		Updated:  d.UpdatedAt.UnixNano(),
		Featured: d.Featured,
		Name:     d.DisplayName,
		ID:       d.Dataset,
	}
}

// compareDatasetCursor mirrors the library sorts: updated desc then featured
// and case-insensitive name, or natural case-insensitive name. The dataset id
// makes the order total for keyset pagination.
func compareDatasetCursor(a, b datasetCursor) int {
	if a.Sort == "name" {
		if c := compareNaturalName(a.Name, b.Name); c != 0 {
			return c
		}
	} else {
		if c := compareDescInt64(a.Updated, b.Updated); c != 0 {
			return c
		}
		if c := compareBoolDesc(a.Featured, b.Featured); c != 0 {
			return c
		}
		if c := compareTextFold(a.Name, b.Name); c != 0 {
			return c
		}
	}
	if a.ID < b.ID {
		return -1
	}
	if a.ID > b.ID {
		return 1
	}
	return 0
}

func datasetMatchesQuery(d DatasetSummary, needle string) bool {
	parts := []string{
		d.DisplayName, d.Dataset, d.Publisher, d.Description, d.Task,
		d.Format, d.License, d.Access, d.UsageBoundary,
	}
	parts = append(parts, d.Tags...)
	return strings.Contains(strings.ToLower(strings.Join(parts, " ")), needle)
}

func buildDatasetTaskFacets(datasets []DatasetSummary) []FacetValue {
	counts := map[string]int{}
	for _, d := range datasets {
		task := strings.TrimSpace(d.Task)
		if task == "" {
			continue
		}
		counts[task]++
	}
	values := make([]FacetValue, 0, len(counts))
	for value, count := range counts {
		values = append(values, FacetValue{Value: value, Count: count})
	}
	sortFacetValues("task", values)
	return values
}

func filterDatasetSummaries(datasets []DatasetSummary, q, task string) []DatasetSummary {
	needle := strings.ToLower(strings.TrimSpace(q))
	wantedTask := strings.TrimSpace(task)
	out := make([]DatasetSummary, 0, len(datasets))
	for _, d := range datasets {
		if needle != "" && !datasetMatchesQuery(d, needle) {
			continue
		}
		if wantedTask != "" && strings.TrimSpace(d.Task) != wantedTask {
			continue
		}
		out = append(out, d)
	}
	return out
}

func sortDatasetSummaries(datasets []DatasetSummary, sortName string) {
	sort.SliceStable(datasets, func(i, j int) bool {
		return compareDatasetCursor(datasetCursorFor(sortName, datasets[i]), datasetCursorFor(sortName, datasets[j])) < 0
	})
}

// PageFor projects one page of the dataset catalog for viewerID. It applies
// the same viewer visibility as ListFor, then server-side search, task filter,
// sorting and keyset pagination.
func (c *DatasetCatalog) PageFor(ctx context.Context, viewerID int64, q DatasetQuery) (*DatasetList, error) {
	snap := c.snapshot(ctx)
	if !snap.available {
		return snap.list, nil
	}

	base := filterDatasetList(snap.list, snap.datasets, viewerID, q.Mine)
	sortName := normalizeDatasetSort(q.Sort)
	limit := clampPageLimit(q.Limit, DefaultDatasetPageLimit)

	facets := map[string][]FacetValue{"task": buildDatasetTaskFacets(base.Datasets)}
	matched := filterDatasetSummaries(base.Datasets, q.Q, q.Task)
	sortDatasetSummaries(matched, sortName)

	start := 0
	if cursor := strings.TrimSpace(q.Cursor); cursor != "" {
		var decoded datasetCursor
		if err := decodeCatalogCursor(cursor, &decoded); err != nil {
			return nil, err
		}
		if decoded.Sort != sortName || decoded.ID == "" {
			return nil, ErrInvalidCursor
		}
		for start < len(matched) && compareDatasetCursor(datasetCursorFor(sortName, matched[start]), decoded) <= 0 {
			start++
		}
	}

	end := start + limit
	if end > len(matched) {
		end = len(matched)
	}
	page := matched[start:end]
	hasMore := end < len(matched)
	nextCursor := ""
	if hasMore && len(page) > 0 {
		nextCursor = encodeCatalogCursor(datasetCursorFor(sortName, page[len(page)-1]))
	}

	out := *base
	out.Datasets = append([]DatasetSummary{}, page...)
	out.FilteredTotal = len(matched)
	out.HasMore = hasMore
	out.NextCursor = nextCursor
	out.Facets = facets
	return &out, nil
}
