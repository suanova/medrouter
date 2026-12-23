package service

import (
	"context"
	"sort"
	"strings"

	"github.com/suanova/medrouter/internal/kube"
)

// Fine-tuning task vocabulary. Both Dataset.spec.meta.task and
// ModelVersion.spec.meta.tasks use these exact values; anything else is
// ignored rather than guessed. The set mirrors the task values declared in
// dataset-collection and model-collection so valid records are not dropped.
const (
	TaskTextQA                 = "text-qa"
	TaskTextClassification     = "text-classification"
	TaskTextGeneration         = "text-generation"
	TaskTokenClassification    = "token-classification"
	TaskSummarization          = "summarization"
	TaskSentenceSimilarity     = "sentence-similarity"
	TaskImageClassification    = "image-classification"
	TaskZeroShotClassification = "zero-shot-classification"
	TaskSegmentation           = "segmentation"
	TaskSequence               = "sequence"
	TaskStructure              = "structure"
	TaskMolecule               = "molecule"
	TaskScRNA                  = "scrna"
	TaskVQA                    = "vqa"
	TaskTabular                = "tabular"
	TaskEvaluation             = "evaluation"
	TaskImaging                = "imaging"
	TaskMapping                = "mapping"
	TaskASR                    = "asr"
	TaskClinicalCalculation    = "clinical-calculation"
)

var knownTasks = map[string]struct{}{
	TaskTextQA:                 {},
	TaskTextClassification:     {},
	TaskTextGeneration:         {},
	TaskTokenClassification:    {},
	TaskSummarization:          {},
	TaskSentenceSimilarity:     {},
	TaskImageClassification:    {},
	TaskZeroShotClassification: {},
	TaskSegmentation:           {},
	TaskSequence:               {},
	TaskStructure:              {},
	TaskMolecule:               {},
	TaskScRNA:                  {},
	TaskVQA:                    {},
	TaskTabular:                {},
	TaskEvaluation:             {},
	TaskImaging:                {},
	TaskMapping:                {},
	TaskASR:                    {},
	TaskClinicalCalculation:    {},
}

// Where the capability lives differs by resource: DatasetSpec is mutable, but
// a ValidatingAdmissionPolicy makes ModelVersionSpec immutable, so model
// capability has to be expressed as annotations on existing records.
const (
	metaTasks         = "tasks"         // ModelVersion spec.meta: comma-separated tasks
	metaFinetune      = "finetune"      // ModelVersion spec.meta: comma-separated methods
	metaDatasets      = "datasets"      // ModelVersion spec.meta: comma-separated datasets this model may train on
	metaTask          = "task"          // Dataset spec.meta: one task value
	metaModels        = "models"        // Dataset spec.meta: comma-separated models this dataset supports
	metaArchitectures = "architectures" // Dataset spec.meta: comma-separated model architectures this dataset supports

	annotationFineTuneTasks    = "medrouter.io/finetune-tasks"
	annotationFineTune         = "medrouter.io/finetune"
	annotationFineTuneDatasets = "medrouter.io/finetune-datasets"
)

// fallbackModelTasks covers records that carry no meta.tasks yet. Only models
// we actually have a training recipe for are listed; every other architecture
// is reported as not fine-tunable instead of guessing.
var fallbackModelTasks = map[string][]string{
	"mistral":    {TaskTextQA, TaskTextClassification},
	"mixtral":    {TaskTextQA, TaskTextClassification},
	"llama":      {TaskTextQA, TaskTextClassification},
	"qwen":       {TaskTextQA, TaskTextClassification},
	"bert":       {TaskTextClassification, TaskTextQA},
	"distilbert": {TaskTextClassification},
	"deberta":    {TaskTextClassification},
	"deberta-v3": {TaskTextClassification},
}

// FineTuneDataset is one dataset that can be used to fine-tune the model.
type FineTuneDataset struct {
	Name        string `json:"name"`
	Format      string `json:"format"`
	Size        string `json:"size,omitempty"`
	Records     *int64 `json:"record_count,omitempty"`
	Task        string `json:"task"`
	Annotated   bool   `json:"annotated"`
	StudioReady bool   `json:"studio_ready"`
}

// ExcludedDataset explains why a dataset is not offered. The reason is shown
// rather than hidden so a missing dataset never looks like a bug.
type ExcludedDataset struct {
	Name   string `json:"name"`
	Task   string `json:"task,omitempty"`
	Reason string `json:"reason"`
}

// FineTuneTargets answers "which datasets can I fine-tune this model with".
type FineTuneTargets struct {
	Model     string            `json:"model"`
	Available bool              `json:"available"`
	Reason    string            `json:"reason,omitempty"`
	Method    string            `json:"method,omitempty"`
	Tasks     []string          `json:"tasks"`
	Annotated bool              `json:"annotated"`
	Datasets  []FineTuneDataset `json:"datasets"`
	Excluded  []ExcludedDataset `json:"excluded"`
}

const (
	FineTuneNoRecipe     = "NO_RECIPE"
	FineTuneModelMissing = "MODEL_NOT_FOUND"
	FineTuneUnavailable  = "CATALOG_UNAVAILABLE"
	FineTuneNotRunnable  = "MODEL_NOT_RUNNABLE"

	excludeTaskUnknown    = "TASK_UNKNOWN"
	excludeTaskMismatch   = "TASK_MISMATCH"
	excludeDatasetNotList = "DATASET_NOT_LISTED"
	excludeModelMismatch  = "MODEL_MISMATCH"
)

// FineTuneService resolves the model/dataset compatibility needed by the
// studio's fine-tune picker.
type FineTuneService struct {
	models   *ModelCatalog
	datasets *DatasetCatalog
}

func NewFineTuneService(models *ModelCatalog, datasets *DatasetCatalog) *FineTuneService {
	return &FineTuneService{models: models, datasets: datasets}
}

// Targets returns the datasets compatible with one model. An unavailable or
// unknown model is reported in the payload rather than as an HTTP error, so
// the dialog can explain the state.
func (s *FineTuneService) Targets(ctx context.Context, model string) *FineTuneTargets {
	return s.TargetsFor(ctx, model, 0)
}

// TargetsFor lists fine-tune datasets visible to viewerID. Private datasets
// owned by another account are excluded from both the eligible list and the
// excluded reasons so their existence is not disclosed.
func (s *FineTuneService) TargetsFor(ctx context.Context, model string, viewerID int64) *FineTuneTargets {
	out := &FineTuneTargets{Model: model, Datasets: []FineTuneDataset{}, Excluded: []ExcludedDataset{}}

	modelSnap := s.models.snapshot(ctx)
	datasetSnap := s.datasets.snapshot(ctx)
	if !modelSnap.available || !datasetSnap.available {
		out.Reason = FineTuneUnavailable
		return out
	}

	versions := versionsForModel(filterModelVersionsForViewer(modelSnap.mvs, viewerID), model)
	if len(versions) == 0 {
		out.Reason = FineTuneModelMissing
		return out
	}
	if !versionsRunnable(versions) {
		out.Reason = FineTuneNotRunnable
		return out
	}

	recipe := modelCapability(versions)
	if !containsString(recipe.methods, "lora") || len(recipe.tasks) == 0 {
		out.Reason = FineTuneNoRecipe
		return out
	}

	out.Available = true
	out.Method = "lora"
	out.Tasks = recipe.tasks
	out.Annotated = recipe.annotated

	allowed := make(map[string]struct{}, len(recipe.tasks))
	for _, task := range recipe.tasks {
		allowed[task] = struct{}{}
	}
	identity := modelIdentities(versions, model)

	for _, dataset := range filterDatasetsForViewer(datasetSnap.datasets, viewerID) {
		name := strings.TrimSpace(dataset.Spec.Dataset)
		if name == "" {
			continue
		}
		task, datasetAnnotated := datasetTask(dataset.Spec)
		reason := ""
		switch {
		case task == "":
			reason = excludeTaskUnknown
		case len(recipe.datasets) > 0 && !datasetListed(dataset, recipe.datasets):
			reason = excludeDatasetNotList
		case !datasetAllowsModel(dataset.Spec, identity):
			reason = excludeModelMismatch
		default:
			if _, ok := allowed[task]; !ok {
				reason = excludeTaskMismatch
			}
		}
		if reason != "" {
			out.Excluded = append(out.Excluded, ExcludedDataset{
				Name:   name,
				Task:   task,
				Reason: reason,
			})
			continue
		}
		out.Datasets = append(out.Datasets, FineTuneDataset{
			Name:        name,
			Format:      dataset.Spec.Format,
			Size:        dataset.Spec.Size,
			Records:     dataset.Spec.RecordCount,
			Task:        task,
			Annotated:   datasetAnnotated,
			StudioReady: annotationBool(dataset.Metadata.Annotations, annotationRunnable),
		})
	}

	sort.Slice(out.Datasets, func(i, j int) bool { return out.Datasets[i].Name < out.Datasets[j].Name })
	sort.Slice(out.Excluded, func(i, j int) bool { return out.Excluded[i].Name < out.Excluded[j].Name })
	return out
}

// versionsForModel matches both the spec.model field and the CR name, because
// the catalog exposes the former but links use the latter.
func versionsForModel(versions []kube.ModelVersion, model string) []kube.ModelVersion {
	var out []kube.ModelVersion
	for _, version := range versions {
		if version.Spec.Model == model || version.Metadata.Name == model {
			out = append(out, version)
		}
	}
	return out
}

// versionsRunnable reports whether at least one version is explicitly marked
// medrouter.io/runnable=true. Fine-tuning a model that cannot be deployed is
// never offered, because the resulting adapter could not be served.
func versionsRunnable(versions []kube.ModelVersion) bool {
	for _, version := range versions {
		if annotationBool(version.Metadata.Annotations, annotationRunnable) {
			return true
		}
	}
	return false
}

// modelRecipe is the training capability resolved for one model. datasets is
// an optional explicit whitelist; when empty the model accepts any dataset
// whose task it lists.
type modelRecipe struct {
	methods   []string
	tasks     []string
	datasets  []string
	annotated bool
}

// modelCapability resolves the model's recipe: methods/tasks come from the
// first version that declares a recipe, while explicit dataset whitelists are
// unioned across versions.
func modelCapability(versions []kube.ModelVersion) modelRecipe {
	var out modelRecipe
	for _, version := range versions {
		recipe := versionRecipe(version)
		if len(out.methods) == 0 && len(recipe.methods) > 0 {
			out.methods = recipe.methods
			out.tasks = recipe.tasks
			out.annotated = recipe.annotated
		}
		for _, name := range recipe.datasets {
			if !containsString(out.datasets, name) {
				out.datasets = append(out.datasets, name)
			}
		}
	}
	return out
}

// versionRecipe resolves one version's training recipe. spec.meta is only
// possible on records created after the field existed; the annotations are
// mutable on any record, so they are the second choice.
func versionRecipe(version kube.ModelVersion) modelRecipe {
	methods := metaWords(version.Spec.Meta, metaFinetune)
	tasks := metaList(version.Spec.Meta, metaTasks)
	datasets := metaWords(version.Spec.Meta, metaDatasets)
	if len(methods) == 0 {
		methods = metaWords(version.Metadata.Annotations, annotationFineTune)
		tasks = metaList(version.Metadata.Annotations, annotationFineTuneTasks)
	}
	if len(datasets) == 0 {
		datasets = metaWords(version.Metadata.Annotations, annotationFineTuneDatasets)
	}
	if len(methods) > 0 {
		return modelRecipe{methods: methods, tasks: tasks, datasets: datasets, annotated: true}
	}
	architecture := strings.ToLower(strings.TrimSpace(version.Spec.Architecture))
	fallback, ok := fallbackModelTasks[architecture]
	if !ok {
		return modelRecipe{datasets: datasets}
	}
	return modelRecipe{
		methods:  []string{"lora"},
		tasks:    append([]string(nil), fallback...),
		datasets: datasets,
	}
}

// fineTunable reports whether one version can be fine-tuned as it stands: it has
// to be deployable and carry a LoRA recipe with at least one known task. The
// studio hides the action otherwise, so the button never opens a dead end.
func fineTunable(version kube.ModelVersion) bool {
	if !annotationBool(version.Metadata.Annotations, annotationRunnable) {
		return false
	}
	recipe := versionRecipe(version)
	return containsString(recipe.methods, "lora") && len(recipe.tasks) > 0
}

// modelIdentity is the set of names and architectures that identify the model
// being fine-tuned, used to evaluate a dataset's explicit restrictions.
type modelIdentity struct {
	names         map[string]struct{}
	architectures map[string]struct{}
}

func modelIdentities(versions []kube.ModelVersion, requested string) modelIdentity {
	id := modelIdentity{names: map[string]struct{}{}, architectures: map[string]struct{}{}}
	add := func(set map[string]struct{}, value string) {
		if v := strings.ToLower(strings.TrimSpace(value)); v != "" {
			set[v] = struct{}{}
		}
	}
	add(id.names, requested)
	for _, version := range versions {
		add(id.names, version.Spec.Model)
		add(id.names, version.Metadata.Name)
		add(id.architectures, version.Spec.Architecture)
	}
	return id
}

// datasetListed reports whether the dataset is in the model's explicit
// whitelist. Both the public dataset identity and the CR name are accepted.
func datasetListed(dataset kube.Dataset, whitelist []string) bool {
	candidates := []string{
		strings.ToLower(strings.TrimSpace(dataset.Spec.Dataset)),
		strings.ToLower(strings.TrimSpace(dataset.Metadata.Name)),
	}
	for _, entry := range whitelist {
		for _, candidate := range candidates {
			if candidate != "" && candidate == entry {
				return true
			}
		}
	}
	return false
}

// datasetAllowsModel evaluates a dataset's optional spec.meta.models /
// spec.meta.architectures restriction. With neither declared the dataset is
// unrestricted; with either declared a match on either list is enough.
func datasetAllowsModel(spec kube.DatasetSpec, id modelIdentity) bool {
	models := metaWords(spec.Meta, metaModels)
	architectures := metaWords(spec.Meta, metaArchitectures)
	if len(models) == 0 && len(architectures) == 0 {
		return true
	}
	for _, name := range models {
		if _, ok := id.names[name]; ok {
			return true
		}
	}
	for _, arch := range architectures {
		if _, ok := id.architectures[arch]; ok {
			return true
		}
	}
	return false
}

// datasetTask reads spec.meta.task. A dataset must declare its task: guessing
// one from the storage format made every Parquet/JSONL corpus look like a
// text-qa dataset and silently compatible with every language model.
func datasetTask(spec kube.DatasetSpec) (task string, annotated bool) {
	if value := strings.ToLower(strings.TrimSpace(spec.Meta[metaTask])); value != "" {
		if _, ok := knownTasks[value]; ok {
			return value, true
		}
	}
	return "", false
}

// metaWords splits a comma or whitespace separated meta value without
// filtering. Used for fields whose vocabulary is not the task list.
func metaWords(meta map[string]string, key string) []string {
	raw := strings.TrimSpace(meta[key])
	if raw == "" {
		return nil
	}
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t'
	})
	out := make([]string, 0, len(fields))
	seen := map[string]struct{}{}
	for _, field := range fields {
		value := strings.ToLower(strings.TrimSpace(field))
		if value == "" {
			continue
		}
		if _, dup := seen[value]; dup {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

// metaList splits a comma or whitespace separated meta value and keeps only
// vocabulary values, so a typo in a CR cannot widen the match.
func metaList(meta map[string]string, key string) []string {
	raw := strings.TrimSpace(meta[key])
	if raw == "" {
		return nil
	}
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t'
	})
	out := make([]string, 0, len(fields))
	seen := map[string]struct{}{}
	for _, field := range fields {
		value := strings.ToLower(strings.TrimSpace(field))
		if _, ok := knownTasks[value]; ok {
			if _, dup := seen[value]; dup {
				continue
			}
			seen[value] = struct{}{}
			out = append(out, value)
		}
	}
	return out
}
