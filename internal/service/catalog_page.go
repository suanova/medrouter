package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"unicode"
)

// Catalog page sizes. The handlers apply these as defaults; the services only
// clamp so callers cannot request unbounded pages.
const (
	DefaultModelPageLimit   = 24
	DefaultDatasetPageLimit = 20
	MaxCatalogPageLimit     = 100
)

// ErrInvalidCursor is returned when a page cursor cannot be decoded or was
// issued for a different sort order.
var ErrInvalidCursor = errors.New("invalid cursor")

// FacetValue is one filter option with the number of scoped entries carrying
// it. Facets are computed over the full viewer scope (public catalog or mine),
// independent of the current search and facet selection.
type FacetValue struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// ModelFacetKeys is the curated user-facing facet set, matching the library
// sidebar. Keep the order stable so responses are deterministic.
var ModelFacetKeys = []string{"department", "evidence", "modality", "task", "license"}

// ModelQuery carries the server-side filtering, sorting and paging inputs for
// GET /api/models?limit=...
type ModelQuery struct {
	Q      string
	Sort   string
	Mine   bool
	Facets map[string][]string
	Limit  int
	Cursor string
}

func cleanFacetList(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func normalizeFacetSelections(raw map[string][]string) map[string][]string {
	out := make(map[string][]string, len(raw))
	for key, values := range raw {
		cleaned := cleanFacetList(values)
		if len(cleaned) > 0 {
			out[strings.TrimSpace(key)] = cleaned
		}
	}
	return out
}

func containsFacetValue(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func evidenceLevelRank(value string) int {
	v := strings.TrimSpace(value)
	if len(v) < 2 || (v[0] != 'L' && v[0] != 'l') {
		return -1
	}
	rank := 0
	for i := 1; i < len(v); i++ {
		if v[i] < '0' || v[i] > '9' {
			return -1
		}
		rank = rank*10 + int(v[i]-'0')
	}
	return rank
}

func sortFacetValues(key string, values []FacetValue) {
	sort.SliceStable(values, func(i, j int) bool {
		a, b := values[i], values[j]
		if key == "evidence" {
			if ra, rb := evidenceLevelRank(a.Value), evidenceLevelRank(b.Value); ra != rb {
				return ra > rb
			}
		} else if a.Count != b.Count {
			return a.Count > b.Count
		}
		la, lb := strings.ToLower(a.Value), strings.ToLower(b.Value)
		if la != lb {
			return la < lb
		}
		return a.Value < b.Value
	})
}

// Cursor codec --------------------------------------------------------------

func encodeCatalogCursor(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(data)
}

func decodeCatalogCursor(raw string, v any) error {
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return ErrInvalidCursor
	}
	if err := json.Unmarshal(data, v); err != nil {
		return ErrInvalidCursor
	}
	return nil
}

// Ordering helpers: a negative result means a sorts before b.

func compareDescInt64(a, b int64) int {
	if a == b {
		return 0
	}
	if a > b {
		return -1
	}
	return 1
}

func compareDescInt(a, b int) int {
	switch {
	case a > b:
		return -1
	case a < b:
		return 1
	default:
		return 0
	}
}

func compareBoolDesc(a, b bool) int {
	if a == b {
		return 0
	}
	if a {
		return -1
	}
	return 1
}

// normalizeASCIIDigit maps any Unicode decimal digit to its ASCII equivalent so
// mixed-script digit runs compare numerically instead of by code point.
func normalizeASCIIDigit(r rune) (rune, bool) {
	if r >= '0' && r <= '9' {
		return r, true
	}
	if !unicode.IsDigit(r) {
		return 0, false
	}
	for _, rr := range unicode.Nd.R16 {
		if uint32(r) >= uint32(rr.Lo) && uint32(r) <= uint32(rr.Hi) {
			return '0' + rune((uint32(r)-uint32(rr.Lo))%10), true
		}
	}
	for _, rr := range unicode.Nd.R32 {
		if uint32(r) >= rr.Lo && uint32(r) <= rr.Hi {
			return '0' + rune((uint32(r)-rr.Lo)%10), true
		}
	}
	return r, true
}

// compareNaturalName is a transitive natural comparison for display names:
// Unicode digits are normalized to ASCII and compared as numeric runs, while
// digit tokens sort before other characters. A total order is required by
// keyset pagination; the older compareVersions can cycle when a name mixes
// Unicode digits with letters because digit-vs-letter falls back to rune order.
func compareNaturalName(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	i, j := 0, 0
	for i < len(ra) && j < len(rb) {
		_, aDigit := normalizeASCIIDigit(ra[i])
		_, bDigit := normalizeASCIIDigit(rb[j])
		switch {
		case aDigit && bDigit:
			var aDigits, bDigits []rune
			for i < len(ra) {
				d, ok := normalizeASCIIDigit(ra[i])
				if !ok {
					break
				}
				aDigits = append(aDigits, d)
				i++
			}
			for j < len(rb) {
				d, ok := normalizeASCIIDigit(rb[j])
				if !ok {
					break
				}
				bDigits = append(bDigits, d)
				j++
			}
			if c := compareNumericRun(aDigits, bDigits); c != 0 {
				return c
			}
		case aDigit != bDigit:
			if aDigit {
				return -1
			}
			return 1
		default:
			ca, cb := unicode.ToLower(ra[i]), unicode.ToLower(rb[j])
			if ca != cb {
				if ca < cb {
					return -1
				}
				return 1
			}
			if ra[i] != rb[j] {
				if ra[i] < rb[j] {
					return -1
				}
				return 1
			}
			i++
			j++
		}
	}
	switch {
	case i < len(ra):
		return 1
	case j < len(rb):
		return -1
	default:
		return 0
	}
}

// compareTextFold compares case-insensitively and falls back to the raw string
// so equal-fold names still have a deterministic order.
func compareTextFold(a, b string) int {
	la, lb := strings.ToLower(a), strings.ToLower(b)
	if la < lb {
		return -1
	}
	if la > lb {
		return 1
	}
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// Model page ----------------------------------------------------------------

type modelCursor struct {
	Sort       string `json:"s"`
	Featured   bool   `json:"f,omitempty"`
	Updated    int64  `json:"u"`
	Compatible int    `json:"c,omitempty"`
	Name       string `json:"n"`
	ID         string `json:"id"`
}

func normalizeModelSort(sortName string) string {
	switch sortName {
	case "updated", "name", "compatibility", "featured":
		return sortName
	default:
		return "featured"
	}
}

func modelCursorFor(sortName string, m ModelSummary) modelCursor {
	return modelCursor{
		Sort:       sortName,
		Featured:   m.Featured,
		Updated:    m.UpdatedAt.UnixNano(),
		Compatible: m.CompatibleProfileCount,
		Name:       m.DisplayName,
		ID:         m.Model,
	}
}

// compareModelCursor mirrors the library's client-side sorts:
//   - featured: featured, updated desc, case-insensitive name
//   - updated: updated desc, featured, case-insensitive name
//   - name: natural, case-insensitive name
//   - compatibility: compatible profile count desc, updated desc, featured, name
//
// The model id is the final tie-breaker so every entry has a total order and
// keyset pagination can never duplicate or skip a row.
func compareModelCursor(a, b modelCursor) int {
	switch a.Sort {
	case "name":
		if c := compareNaturalName(a.Name, b.Name); c != 0 {
			return c
		}
	case "updated":
		if c := compareDescInt64(a.Updated, b.Updated); c != 0 {
			return c
		}
		if c := compareBoolDesc(a.Featured, b.Featured); c != 0 {
			return c
		}
		if c := compareTextFold(a.Name, b.Name); c != 0 {
			return c
		}
	case "compatibility":
		if c := compareDescInt(a.Compatible, b.Compatible); c != 0 {
			return c
		}
		if c := compareDescInt64(a.Updated, b.Updated); c != 0 {
			return c
		}
		if c := compareBoolDesc(a.Featured, b.Featured); c != 0 {
			return c
		}
		if c := compareTextFold(a.Name, b.Name); c != 0 {
			return c
		}
	default:
		if c := compareBoolDesc(a.Featured, b.Featured); c != 0 {
			return c
		}
		if c := compareDescInt64(a.Updated, b.Updated); c != 0 {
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

func modelFacetValues(m ModelSummary, key string) []string {
	switch key {
	case "department":
		return cleanFacetList(m.Departments)
	case "modality":
		return cleanFacetList(m.Modalities)
	case "task":
		return cleanFacetList(m.Tasks)
	case "evidence":
		return cleanFacetList([]string{m.Evidence})
	case "license":
		return cleanFacetList([]string{m.License})
	default:
		return nil
	}
}

func modelMatchesQuery(m ModelSummary, needle string) bool {
	parts := []string{
		m.DisplayName, m.Model, m.Publisher, m.Description, m.Task,
		m.Architecture, m.Quantization, m.License, m.UsageBoundary,
	}
	parts = append(parts, m.Tags...)
	parts = append(parts, m.Departments...)
	parts = append(parts, m.Modalities...)
	parts = append(parts, m.Tasks...)
	parts = append(parts, m.Distributions...)
	return strings.Contains(strings.ToLower(strings.Join(parts, " ")), needle)
}

func modelMatchesFacets(m ModelSummary, selected map[string][]string) bool {
	for key, wanted := range selected {
		values := modelFacetValues(m, key)
		if len(values) == 0 {
			return false
		}
		matched := false
		for _, value := range values {
			if containsFacetValue(wanted, value) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func buildModelFacets(models []ModelSummary) map[string][]FacetValue {
	out := make(map[string][]FacetValue, len(ModelFacetKeys))
	for _, key := range ModelFacetKeys {
		counts := map[string]int{}
		for _, m := range models {
			for _, value := range modelFacetValues(m, key) {
				counts[value]++
			}
		}
		values := make([]FacetValue, 0, len(counts))
		for value, count := range counts {
			values = append(values, FacetValue{Value: value, Count: count})
		}
		sortFacetValues(key, values)
		out[key] = values
	}
	return out
}

func filterModelSummaries(models []ModelSummary, q string, selected map[string][]string) []ModelSummary {
	needle := strings.ToLower(strings.TrimSpace(q))
	out := make([]ModelSummary, 0, len(models))
	for _, m := range models {
		if needle != "" && !modelMatchesQuery(m, needle) {
			continue
		}
		if !modelMatchesFacets(m, selected) {
			continue
		}
		out = append(out, m)
	}
	return out
}

func sortModelSummaries(models []ModelSummary, sortName string) {
	sort.SliceStable(models, func(i, j int) bool {
		return compareModelCursor(modelCursorFor(sortName, models[i]), modelCursorFor(sortName, models[j])) < 0
	})
}

func clampPageLimit(limit, fallback int) int {
	if limit <= 0 {
		limit = fallback
	}
	if limit > MaxCatalogPageLimit {
		limit = MaxCatalogPageLimit
	}
	return limit
}

// PageFor projects one page of the model catalog for viewerID. It applies the
// same viewer visibility as ListFor, then server-side search/facets, sorting
// and keyset pagination. Without filters it is equivalent to slicing the list
// returned by ListFor in the default featured order, except that the selected
// sort order is honored.
func (c *ModelCatalog) PageFor(ctx context.Context, viewerID int64, q ModelQuery) (*ModelList, error) {
	snap := c.snapshot(ctx)
	if !snap.available {
		return snap.list, nil
	}

	base := filterModelList(snap.list, snap.mvs, snap.profiles, viewerID, q.Mine)
	sortName := normalizeModelSort(q.Sort)
	limit := clampPageLimit(q.Limit, DefaultModelPageLimit)

	facets := buildModelFacets(base.Models)
	selected := normalizeFacetSelections(q.Facets)
	matched := filterModelSummaries(base.Models, q.Q, selected)
	sortModelSummaries(matched, sortName)

	start := 0
	if cursor := strings.TrimSpace(q.Cursor); cursor != "" {
		var decoded modelCursor
		if err := decodeCatalogCursor(cursor, &decoded); err != nil {
			return nil, err
		}
		if decoded.Sort != sortName || decoded.ID == "" {
			return nil, ErrInvalidCursor
		}
		for start < len(matched) && compareModelCursor(modelCursorFor(sortName, matched[start]), decoded) <= 0 {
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
		nextCursor = encodeCatalogCursor(modelCursorFor(sortName, page[len(page)-1]))
	}

	out := *base
	out.Models = append([]ModelSummary{}, page...)
	out.FilteredTotal = len(matched)
	out.HasMore = hasMore
	out.NextCursor = nextCursor
	out.Facets = facets
	return &out, nil
}
