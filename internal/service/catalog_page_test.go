package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/suanova/medrouter/internal/kube"
)

func pageModel(name, display string, created time.Time, ann map[string]string) kube.ModelVersion {
	return pageModelRuntime(name, display, "qwen2", "bf16", created, ann)
}

func pageModelRuntime(name, display, arch, quant string, created time.Time, ann map[string]string) kube.ModelVersion {
	if ann == nil {
		ann = map[string]string{}
	}
	ann[annotationDisplayName] = display
	return testModelVersion(name+"-v1", name, "v1", arch, quant, created, ann)
}

func collectModelPages(t *testing.T, catalog *ModelCatalog, q ModelQuery) ([]string, []*ModelList) {
	t.Helper()
	var ids []string
	var pages []*ModelList
	cursor := ""
	for i := 0; i < 20; i++ {
		page, err := catalog.PageFor(context.Background(), 0, ModelQuery{
			Q: q.Q, Sort: q.Sort, Mine: q.Mine, Facets: q.Facets, Limit: q.Limit, Cursor: cursor,
		})
		if err != nil {
			t.Fatalf("PageFor: %v", err)
		}
		pages = append(pages, page)
		for _, m := range page.Models {
			ids = append(ids, m.Model)
		}
		if !page.HasMore {
			if page.NextCursor != "" {
				t.Fatalf("last page has next_cursor %q", page.NextCursor)
			}
			return ids, pages
		}
		if page.NextCursor == "" {
			t.Fatal("has_more=true but next_cursor is empty")
		}
		cursor = page.NextCursor
	}
	t.Fatal("pagination did not terminate")
	return nil, nil
}

func TestModelPagePaginationNoDuplicatesOrSkips(t *testing.T) {
	now := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	base := now.Add(-time.Hour)
	source := &fakeSource{mvs: []kube.ModelVersion{
		pageModel("m1", "Model 1", base, nil),
		pageModel("m2", "Model 2", base.Add(time.Minute), nil),
		pageModel("m3", "Model 3", base.Add(2*time.Minute), nil),
		pageModel("m4", "Model 4", base.Add(3*time.Minute), nil),
		pageModel("m5", "Model 5", base.Add(4*time.Minute), nil),
	}}
	catalog := newTestCatalog(source, &now)

	ids, pages := collectModelPages(t, catalog, ModelQuery{Limit: 2})
	if len(ids) != 5 {
		t.Fatalf("ids = %v, want 5 models", ids)
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			t.Fatalf("duplicate model %q in %v", id, ids)
		}
		seen[id] = true
	}
	if len(pages) != 3 {
		t.Fatalf("pages = %d, want 3", len(pages))
	}
	for i, page := range pages {
		if page.Total != 5 || page.FilteredTotal != 5 || page.VersionTotal != 5 {
			t.Fatalf("page %d totals = total:%d filtered:%d versions:%d", i, page.Total, page.FilteredTotal, page.VersionTotal)
		}
	}
	// Updated desc: m5, m4, m3, m2, m1.
	want := []string{"m5", "m4", "m3", "m2", "m1"}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("order = %v, want %v", ids, want)
		}
	}
}

func TestModelPageSortsAndCursorResume(t *testing.T) {
	now := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	base := now.Add(-5 * time.Hour)
	mvs := []kube.ModelVersion{
		pageModelRuntime("alpha", "Model 2B", "qwen2", "fp8", base, nil),
		pageModelRuntime("beta", "Model 10B", "llama3", "bf16", base.Add(3*time.Hour), map[string]string{annotationFeatured: "true"}),
		pageModelRuntime("gamma", "Gamma", "qwen2", "bf16", base.Add(2*time.Hour), nil),
		pageModelRuntime("delta", "Delta", "qwen2", "bf16", base.Add(2*time.Hour), nil),
	}
	// Two compatible profiles for Gamma/Delta (bf16), one for Alpha (fp8), none
	// for Beta (llama3). Compatibility counts distinct compatible profile names.
	p1 := testProfile("p1", "qwen2", "bf16")
	p1.Spec.ModelRequirements.Quantization = []string{"bf16", "fp8"}
	profiles := []kube.RuntimeProfile{
		p1,
		testProfile("p2", "qwen2", "bf16"),
	}
	source := &fakeSource{mvs: mvs, profiles: profiles}
	catalog := newTestCatalog(source, &now)

	// Updated desc: beta (3h), then the 2h tie case-folded by name (Delta, Gamma), alpha.
	ids, _ := collectModelPages(t, catalog, ModelQuery{Limit: 1, Sort: "updated"})
	wantUpdated := []string{"beta", "delta", "gamma", "alpha"}
	for i := range wantUpdated {
		if ids[i] != wantUpdated[i] {
			t.Fatalf("updated order = %v, want %v", ids, wantUpdated)
		}
	}

	// Featured: beta first, then updated desc.
	ids, _ = collectModelPages(t, catalog, ModelQuery{Limit: 2, Sort: "featured"})
	wantFeatured := []string{"beta", "delta", "gamma", "alpha"}
	for i := range wantFeatured {
		if ids[i] != wantFeatured[i] {
			t.Fatalf("featured order = %v, want %v", ids, wantFeatured)
		}
	}

	// Name: natural numeric order puts "Model 2B" before "Model 10B".
	ids, _ = collectModelPages(t, catalog, ModelQuery{Limit: 1, Sort: "name"})
	wantName := []string{"delta", "gamma", "alpha", "beta"}
	for i := range wantName {
		if ids[i] != wantName[i] {
			t.Fatalf("name order = %v, want %v", ids, wantName)
		}
	}

	// Compatibility: gamma/delta (2) first by updated/name, then alpha (1), beta (0).
	ids, _ = collectModelPages(t, catalog, ModelQuery{Limit: 2, Sort: "compatibility"})
	wantCompatibility := []string{"delta", "gamma", "alpha", "beta"}
	if len(ids) != len(wantCompatibility) {
		t.Fatalf("compatibility ids = %v, want %v", ids, wantCompatibility)
	}
	for i := range wantCompatibility {
		if ids[i] != wantCompatibility[i] {
			t.Fatalf("compatibility order = %v, want %v", ids, wantCompatibility)
		}
	}
}

func TestCatalogNamePagingIsTransitive(t *testing.T) {
	now := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	base := now.Add(-6 * time.Hour)
	mvs := []kube.ModelVersion{
		pageModel("fullwidth", "Model ９", base.Add(3*time.Hour), nil),
		pageModel("ten", "Model 10", base.Add(2*time.Hour), nil),
		pageModel("letter-a", "Model A", base.Add(time.Hour), nil),
		pageModel("letter-z", "Model Z", base, nil),
	}
	catalog := newTestCatalog(&fakeSource{mvs: mvs}, &now)
	ids, _ := collectModelPages(t, catalog, ModelQuery{Limit: 1, Sort: "name"})
	want := []string{"fullwidth", "ten", "letter-a", "letter-z"}
	if len(ids) != len(want) {
		t.Fatalf("model name ids = %v, want %v", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("model name order = %v, want %v", ids, want)
		}
	}

	mk := func(dataset, display string) kube.Dataset {
		ann := map[string]string{annotationDisplayName: display}
		return testDataset(dataset+"-v1", dataset, "v1", "Parquet", base, ann)
	}
	datasets := []kube.Dataset{
		mk("fullwidth", "Dataset ９"),
		mk("ten", "Dataset 10"),
		mk("letter-a", "Dataset A"),
		mk("letter-z", "Dataset Z"),
	}
	datasetCatalog := newTestDatasetCatalog(&fakeSource{datasets: datasets}, &now)
	datasetIDs, _ := collectDatasetPages(t, datasetCatalog, DatasetQuery{Limit: 1, Sort: "name"})
	if len(datasetIDs) != len(want) {
		t.Fatalf("dataset name ids = %v, want %v", datasetIDs, want)
	}
	for i := range want {
		if datasetIDs[i] != want[i] {
			t.Fatalf("dataset name order = %v, want %v", datasetIDs, want)
		}
	}
}

func TestModelPageFiltersAndFacets(t *testing.T) {
	now := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	base := now.Add(-time.Hour)
	mvs := []kube.ModelVersion{
		pageModel("liver-seg", "Liver Segmenter", base, map[string]string{
			annotationDepartments: "内科",
			annotationModalities:  "CT",
			annotationTasks:       "segmentation",
			annotationEvidence:    "L4",
			annotationLicense:     "Apache-2.0",
			annotationDescription: "Liver CT segmentation model",
		}),
		pageModel("lung-cls", "Lung Classifier", base.Add(time.Minute), map[string]string{
			annotationDepartments: "内科,外科",
			annotationModalities:  "CT,MRI",
			annotationTasks:       "classification",
			annotationEvidence:    "L2",
			annotationLicense:     "MIT",
			annotationDescription: "Chest imaging classifier",
		}),
		pageModel("brain-mri", "Brain MRI", base.Add(2*time.Minute), map[string]string{
			annotationDepartments: "外科",
			annotationModalities:  "MRI",
			annotationTasks:       "segmentation",
			annotationEvidence:    "L4",
			annotationLicense:     "MIT",
			annotationDescription: "Liver lesion study on MRI",
		}),
	}
	source := &fakeSource{mvs: mvs}
	catalog := newTestCatalog(source, &now)

	page, err := catalog.PageFor(context.Background(), 0, ModelQuery{
		Q:     "liver",
		Limit: 10,
	})
	if err != nil {
		t.Fatalf("PageFor: %v", err)
	}
	if page.Total != 3 || page.FilteredTotal != 2 || len(page.Models) != 2 {
		t.Fatalf("q=liver total=%d filtered=%d models=%d", page.Total, page.FilteredTotal, len(page.Models))
	}
	// Facets stay scoped to the full catalog regardless of search.
	if got := facetCount(page.Facets["department"], "内科"); got != 2 {
		t.Fatalf("department 内科 count = %d, want 2 (%v)", got, page.Facets["department"])
	}
	if got := facetCount(page.Facets["department"], "外科"); got != 2 {
		t.Fatalf("department 外科 count = %d, want 2", got)
	}
	if got := len(page.Facets["evidence"]); got != 2 || page.Facets["evidence"][0].Value != "L4" {
		t.Fatalf("evidence facets = %v", page.Facets["evidence"])
	}

	// OR within a facet, AND across facets.
	page, err = catalog.PageFor(context.Background(), 0, ModelQuery{
		Limit: 10,
		Facets: map[string][]string{
			"department": {"内科", "外科"},
			"task":       {"segmentation"},
		},
	})
	if err != nil {
		t.Fatalf("PageFor: %v", err)
	}
	if page.FilteredTotal != 2 {
		t.Fatalf("OR/AND filtered_total = %d, want 2: %#v", page.FilteredTotal, page.Models)
	}

	page, err = catalog.PageFor(context.Background(), 0, ModelQuery{
		Limit: 10,
		Facets: map[string][]string{
			"modality": {"CT"},
			"task":     {"classification"},
		},
	})
	if err != nil {
		t.Fatalf("PageFor: %v", err)
	}
	if page.FilteredTotal != 1 || page.Models[0].Model != "lung-cls" {
		t.Fatalf("CT+classification = %#v", page.Models)
	}

	// Facets order by count desc, then value.
	if page.Facets["task"][0].Value != "segmentation" || page.Facets["task"][1].Value != "classification" {
		t.Fatalf("task facets = %v", page.Facets["task"])
	}
}

func facetCount(values []FacetValue, value string) int {
	for _, item := range values {
		if item.Value == value {
			return item.Count
		}
	}
	return 0
}

func TestModelPageCursorValidation(t *testing.T) {
	now := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	source := &fakeSource{mvs: []kube.ModelVersion{
		pageModel("a", "Alpha", now, nil),
		pageModel("b", "Beta", now.Add(time.Minute), nil),
	}}
	catalog := newTestCatalog(source, &now)

	if _, err := catalog.PageFor(context.Background(), 0, ModelQuery{Limit: 1, Cursor: "not-a-cursor"}); !errors.Is(err, ErrInvalidCursor) {
		t.Fatalf("garbage cursor err = %v", err)
	}

	first, err := catalog.PageFor(context.Background(), 0, ModelQuery{Limit: 1, Sort: "name"})
	if err != nil || first.NextCursor == "" {
		t.Fatalf("first page = %#v err=%v", first, err)
	}
	if _, err := catalog.PageFor(context.Background(), 0, ModelQuery{Limit: 1, Sort: "updated", Cursor: first.NextCursor}); !errors.Is(err, ErrInvalidCursor) {
		t.Fatalf("sort mismatch err = %v", err)
	}
}

func TestModelPageRespectsVisibilityAndMine(t *testing.T) {
	now := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	source := &fakeSource{mvs: []kube.ModelVersion{
		pageModel("public", "Public", now, map[string]string{annotationOwnerID: "7"}),
		pageModel("private", "Private", now.Add(time.Minute), map[string]string{
			annotationOwnerID:    "7",
			annotationVisibility: VisibilityPrivate,
		}),
	}}
	catalog := newTestCatalog(source, &now)

	anon, err := catalog.PageFor(context.Background(), 0, ModelQuery{Limit: 10})
	if err != nil || anon.Total != 1 || len(anon.Models) != 1 || anon.Models[0].Model != "public" {
		t.Fatalf("anon page = %#v err=%v", anon, err)
	}
	mine, err := catalog.PageFor(context.Background(), 7, ModelQuery{Limit: 10, Mine: true})
	if err != nil || mine.Total != 2 || len(mine.Models) != 2 {
		t.Fatalf("mine page = %#v err=%v", mine, err)
	}
}

func collectDatasetPages(t *testing.T, catalog *DatasetCatalog, q DatasetQuery) ([]string, []*DatasetList) {
	t.Helper()
	var ids []string
	var pages []*DatasetList
	cursor := ""
	for i := 0; i < 20; i++ {
		page, err := catalog.PageFor(context.Background(), 0, DatasetQuery{
			Q: q.Q, Task: q.Task, Sort: q.Sort, Mine: q.Mine, Limit: q.Limit, Cursor: cursor,
		})
		if err != nil {
			t.Fatalf("PageFor: %v", err)
		}
		pages = append(pages, page)
		for _, d := range page.Datasets {
			ids = append(ids, d.Dataset)
		}
		if !page.HasMore {
			return ids, pages
		}
		cursor = page.NextCursor
	}
	t.Fatal("dataset pagination did not terminate")
	return nil, nil
}

func TestDatasetPagePaginationFiltersAndFacets(t *testing.T) {
	now := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	base := now.Add(-6 * time.Hour)
	mk := func(name, dataset, format, task string, created time.Time, ann map[string]string) kube.Dataset {
		if ann == nil {
			ann = map[string]string{}
		}
		ann[annotationDisplayName] = name
		ann[annotationTask] = task
		return testDataset(dataset+"-v1", dataset, "v1", format, created, ann)
	}
	datasets := []kube.Dataset{
		mk("Alpha", "alpha", "Parquet", "segmentation", base, map[string]string{annotationFeatured: "true"}),
		mk("Beta", "beta", "NIfTI", "classification", base.Add(3*time.Hour), nil),
		mk("Gamma", "gamma", "Parquet", "segmentation", base.Add(2*time.Hour), nil),
		mk("Delta", "delta", "DICOM", "classification", base.Add(2*time.Hour), nil),
	}
	catalog := newTestDatasetCatalog(&fakeSource{datasets: datasets}, &now)

	ids, pages := collectDatasetPages(t, catalog, DatasetQuery{Limit: 2})
	if len(ids) != 4 || len(pages) != 2 {
		t.Fatalf("ids=%v pages=%d", ids, len(pages))
	}
	want := []string{"beta", "delta", "gamma", "alpha"}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("updated order = %v, want %v", ids, want)
		}
	}
	first := pages[0]
	if first.Total != 4 || first.VersionTotal != 4 || first.FilteredTotal != 4 || first.FormatTotal != 3 {
		t.Fatalf("totals = %#v", first)
	}
	if len(first.Facets["task"]) != 2 || first.Facets["task"][0].Value != "classification" || first.Facets["task"][0].Count != 2 {
		t.Fatalf("task facets = %v", first.Facets["task"])
	}

	// Task filter keeps scope totals and narrows filtered_total.
	page, err := catalog.PageFor(context.Background(), 0, DatasetQuery{Limit: 10, Task: "segmentation"})
	if err != nil {
		t.Fatalf("PageFor: %v", err)
	}
	if page.Total != 4 || page.FilteredTotal != 2 || len(page.Datasets) != 2 {
		t.Fatalf("task filter = total:%d filtered:%d rows:%d", page.Total, page.FilteredTotal, len(page.Datasets))
	}

	// Keyword search matches display name / tags fields.
	page, err = catalog.PageFor(context.Background(), 0, DatasetQuery{Limit: 10, Q: "beta"})
	if err != nil || page.FilteredTotal != 1 || page.Datasets[0].Dataset != "beta" {
		t.Fatalf("q=beta = %#v err=%v", page, err)
	}

	// Name sort is natural/case-insensitive.
	ids, _ = collectDatasetPages(t, catalog, DatasetQuery{Limit: 1, Sort: "name"})
	wantName := []string{"alpha", "beta", "delta", "gamma"}
	for i := range wantName {
		if ids[i] != wantName[i] {
			t.Fatalf("name order = %v, want %v", ids, wantName)
		}
	}

	if _, err := catalog.PageFor(context.Background(), 0, DatasetQuery{Limit: 1, Cursor: "bad"}); !errors.Is(err, ErrInvalidCursor) {
		t.Fatalf("garbage cursor err = %v", err)
	}
}
