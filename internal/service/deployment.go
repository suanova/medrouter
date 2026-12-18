package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/kube"
	"github.com/suanova/medrouter/internal/model"
)

// ModelInfoFunc resolves a model or ModelVersion reference to its identity.
type ModelInfoFunc func(ctx context.Context, ref string) (ModelArtifact, bool)

// ProfilesFunc returns the runtime profiles available in the deployment.
type ProfilesFunc func(ctx context.Context) []kube.RuntimeProfile

// WithDeployment wires the parts one-click deployment and post-training
// registration need.
func (s *WorkspaceService) WithDeployment(modelInfo ModelInfoFunc, profiles ProfilesFunc) *WorkspaceService {
	s.modelInfo = modelInfo
	s.profiles = profiles
	return s
}

// matchProfile picks the runtime for an architecture and quantization. A
// profile named after the model wins first: profiles are named
// <engine>-<model>, and several models share one architecture and
// quantization (huatuogpt-o1-7b and baichuan-m2-32b are both qwen2/bf16), so
// the model name is the only way to tell their launchers apart. SGLang wins
// the remaining ties because it is the engine the platform has validated.
func matchProfile(profiles []kube.RuntimeProfile, model, architecture, quantization string) (kube.RuntimeProfile, bool) {
	var candidates []kube.RuntimeProfile
	for _, profile := range profiles {
		if !containsString(profile.Spec.ModelRequirements.Architectures, architecture) {
			continue
		}
		if !containsString(profile.Spec.ModelRequirements.Quantization, quantization) {
			continue
		}
		candidates = append(candidates, profile)
	}
	if len(candidates) == 0 {
		return kube.RuntimeProfile{}, false
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		iNamesModel := profileNamesModel(candidates[i].Metadata.Name, model)
		jNamesModel := profileNamesModel(candidates[j].Metadata.Name, model)
		if iNamesModel != jNamesModel {
			return iNamesModel
		}
		return engineRank(candidates[i].Spec.Engine.Name) < engineRank(candidates[j].Spec.Engine.Name)
	})
	return candidates[0], true
}

// profileNamesModel reports whether the profile carries the model's slug. Both
// sides are compared in the same DNS-ish form so "lingsante-3.1-air-vl" still
// matches "sglang-lingsante-3.1-air-vl".
func profileNamesModel(profileName, model string) bool {
	slug := profileSlug(model)
	return slug != "" && strings.Contains(profileSlug(profileName), slug)
}

func profileSlug(value string) string {
	return strings.Trim(dnsNamePattern.ReplaceAllString(strings.ToLower(value), "-"), "-")
}

// acceleratorExtendedResources are the extended resources the platform's GPU
// device plugins publish. A vendor that slices one card across pods (MetaX
// sGPU) requests the slice there instead of gpuPerPod, and the platform counts
// such a role as a GPU role for its gpuTypes keys.
var acceleratorExtendedResources = map[string]bool{
	"nvidia.com/gpu":       true,
	"metax-tech.com/gpu":   true,
	"metax-tech.com/sgpu":  true,
	"alibabacloud.com/ppu": true,
}

// profileGPURoles lists the roles that request GPUs, matching exactly the set
// the platform requires in spec.gpuTypes: gpuPerPod set, or an accelerator
// resource named in extendedResources.
func profileGPURoles(profile kube.RuntimeProfile) []string {
	roles := make([]string, 0, len(profile.Spec.Roles))
	for _, role := range profile.Spec.Roles {
		if role.PodTemplate.Resources == nil {
			continue
		}
		resources := role.PodTemplate.Resources
		if resources.GPUPerPod != nil || declaresAccelerator(resources.ExtendedResources) {
			roles = append(roles, role.Name)
		}
	}
	return roles
}

// declaresAccelerator reports whether the extendedResources declaration names a
// GPU resource. RDMA and similar devices share the field, so only the names a
// GPU device plugin publishes count.
func declaresAccelerator(extended kube.ExtendedResources) bool {
	for _, pair := range strings.Split(string(extended), ",") {
		name, _, found := strings.Cut(strings.TrimSpace(pair), "=")
		if !found {
			continue
		}
		if acceleratorExtendedResources[strings.TrimSpace(name)] {
			return true
		}
	}
	return false
}

// profileModelRoles lists the roles that mount the model, matching exactly the
// set the platform requires in spec.modelRefs. A role with no mounts is not
// counted; only profiles that declare no roles at all fall back to the engine
// role name.
func profileModelRoles(profile kube.RuntimeProfile) []string {
	roles := make([]string, 0, len(profile.Spec.Roles))
	for _, role := range profile.Spec.Roles {
		for _, mount := range role.PodTemplate.Mounts {
			if mount.Model == "main" {
				roles = append(roles, role.Name)
				break
			}
		}
	}
	if len(roles) == 0 && len(profile.Spec.Roles) == 0 && profile.Spec.Engine.Name != "" {
		roles = append(roles, profile.Spec.Engine.Name)
	}
	return roles
}

func modelRefMapping(roles []string, modelVersion string) map[string]string {
	mapping := make(map[string]string, len(roles))
	for _, role := range roles {
		mapping[role] = modelVersion
	}
	return mapping
}

func gpuTypeMapping(roles []string, product string) map[string]string {
	mapping := make(map[string]string, len(roles))
	for _, role := range roles {
		mapping[role] = product
	}
	return mapping
}

func engineRank(engine string) int {
	switch strings.ToLower(engine) {
	case "sglang":
		return 0
	case "vllm":
		return 1
	default:
		return 2
	}
}

func inferenceName(ref string, ownerID int64) string {
	slug := dnsNamePattern.ReplaceAllString(strings.ToLower(ref), "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		slug = "inference"
	}
	suffix := fmt.Sprintf("-u%d-svc", ownerID)
	if len(slug)+len(suffix) > 63 {
		slug = strings.TrimRight(slug[:63-len(suffix)], "-")
	}
	return slug + suffix
}

// createInference deploys one model version behind the AI gateway. There is no
// fine-tune dataset here: the entry point is "deploy this model".
func (s *WorkspaceService) createInference(ctx context.Context, ownerID int64, modelName, versionRef string, isRoot bool) (*WorkspaceDTO, *common.APIError) {
	if s.modelInfo == nil || s.profiles == nil {
		return nil, common.NewAPIErrorStatus(http.StatusServiceUnavailable, "STUDIO_UNAVAILABLE",
			"Deployment is not configured for this deployment")
	}
	ref := strings.TrimSpace(versionRef)
	if ref == "" {
		ref = modelName
	}
	artifact, ok := s.modelInfo(ctx, ref)
	if !ok {
		return nil, common.NewAPIErrorStatus(http.StatusNotFound, "MODEL_NOT_FOUND", "Model not found")
	}
	// A favorite is a model; the version may only narrow it, never switch to
	// another model's version.
	if artifact.Model != modelName {
		return nil, common.NewAPIErrorStatus(http.StatusConflict, "VERSION_MISMATCH",
			"That version belongs to a different model")
	}
	// Deployments are per model version: re-launching the same version returns
	// the existing deployment, while another version gets its own workspace.
	if existing, ok := s.inferenceForVersion(ownerID, artifact.Model, artifact.Name); ok {
		dto := toWorkspaceDTO(existing)
		return &dto, nil
	}
	if !artifact.Runnable {
		return nil, common.NewAPIErrorStatus(http.StatusConflict, "MODEL_NOT_RUNNABLE",
			"This model version is not marked runnable")
	}
	profile, ok := matchProfile(s.profiles(ctx), artifact.Model, artifact.Architecture, artifact.Quantization)
	if !ok {
		return nil, common.NewAPIErrorStatus(http.StatusConflict, "NO_PROFILE",
			"No runtime profile matches this model's architecture and quantization")
	}
	// Profiles that request GPUs (whole cards or sGPU slices) need the concrete
	// GPU product type in spec.gpuTypes; the platform rejects the isvc
	// otherwise. The role set comes from the profile, so a CPU-only profile
	// stays free of it.
	gpuRoles := profileGPURoles(profile)
	if len(gpuRoles) > 0 && s.cfg.StudioGPUType == "" {
		return nil, common.NewAPIErrorStatus(http.StatusConflict, "GPU_TYPE_REQUIRED",
			"This model needs GPUs; set STUDIO_GPU_TYPE to the cluster's GPU product type (e.g. MXC550)")
	}
	if apiErr := s.checkQuota(ownerID, isRoot); apiErr != nil {
		return nil, apiErr
	}

	// Each version gets its own InferenceService so several versions of one
	// model can run side by side and appear as separate chat models.
	name := inferenceName(artifact.Name, ownerID)
	engine := profile.Spec.Engine.Name
	// Only chat-capable engines are published to the AI gateway. Its catalog is
	// shared and bounded, and a non-chat service (NER, CLIP, segmentation) has
	// no OpenAI-compatible path to serve there; publishing it would consume a
	// slot a chat model needs. Non-chat services keep their ClusterIP endpoint
	// for the native 模型试用 tab.
	publish := ChatCapableEngine(engine)
	matched := MatchedResources{
		Image:        engine + " " + profile.Spec.Engine.Version,
		Profile:      profile.Metadata.Name,
		ModelVersion: artifact.Name,
		Adapter:      artifact.Adapter,
	}
	if publish {
		matched.Router = s.cfg.StudioGatewayRouter
	}
	overrides := map[string]any{}
	if artifact.Adapter != "" {
		// ${MODEL_PATH} is expanded by the entrypoint's shell at runtime, so
		// the adapter path does not depend on where the operator mounts the
		// model.
		overrides["lora_paths"] = artifact.Name + "=${MODEL_PATH}/" + artifact.Adapter
	}
	modelRoles := profileModelRoles(profile)
	if len(modelRoles) == 0 {
		return nil, common.NewAPIErrorStatus(http.StatusConflict, "NO_MODEL_ROLE",
			"The runtime profile has no role that mounts the model")
	}
	spec := map[string]any{
		"modelRefs":  modelRefMapping(modelRoles, artifact.Name),
		"profileRef": profile.Metadata.Name,
		"overrides":  overrides,
	}
	if len(gpuRoles) > 0 {
		spec["gpuTypes"] = gpuTypeMapping(gpuRoles, s.cfg.StudioGPUType)
	}
	if publish {
		spec["route"] = map[string]any{
			"aigatewayRouter": s.cfg.StudioGatewayRouter,
			"modelName":       name,
		}
	}
	invokeSpec, _ := InvokeSpecFromAnnotations(artifact.Annotations)
	if s.cfg.StudioDryRun {
		return &WorkspaceDTO{
			Kind:       WorkspaceInference,
			SourceKind: FavoriteModel,
			SourceName: artifact.Model,
			Name:       name,
			Namespace:  s.cfg.StudioNamespace,
			Phase:      WorkspacePlanned,
			Matched:    matched,
			InvokeKind: invokeSpec.Action,
			DryRun:     true,
		}, nil
	}
	if s.cluster == nil {
		return nil, common.NewAPIErrorStatus(http.StatusServiceUnavailable, "STUDIO_UNAVAILABLE",
			"The cluster is not reachable from this deployment")
	}

	labels := map[string]string{
		"app.kubernetes.io/managed-by": "medrouter",
		"medrouter.io/owner":           strconv.FormatInt(ownerID, 10),
		"medrouter.io/kind":            WorkspaceInference,
		"medrouter.io/source-name":     artifact.Model,
	}
	if _, err := s.cluster.CreateInferenceService(ctx, s.cfg.StudioNamespace, name, labels, spec); err != nil {
		return nil, workspaceAPIError(err)
	}

	matchedJSON, _ := json.Marshal(matched)
	specJSON, _ := json.Marshal(spec)
	row := model.Workspace{
		OwnerID:     ownerID,
		Kind:        WorkspaceInference,
		SourceKind:  FavoriteModel,
		SourceName:  artifact.Model,
		Name:        name,
		Namespace:   s.cfg.StudioNamespace,
		Phase:       model.WorkspaceCreating,
		Matched:     string(matchedJSON),
		Spec:        string(specJSON),
		InvokeKind:  invokeSpec.Action,
		InvokePath:  invokeSpec.Path,
		AdminExempt: isRoot,
	}
	if err := model.DB.Create(&row).Error; err != nil {
		_ = s.cluster.DeleteInferenceService(context.WithoutCancel(ctx), s.cfg.StudioNamespace, name)
		if isWorkspaceKindConflict(err) {
			return nil, workspaceKindLimitError(WorkspaceInference, "")
		}
		return nil, common.NewAPIErrorStatus(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to record the workspace")
	}
	dto := toWorkspaceDTO(row)
	return &dto, nil
}

// inferenceForVersion returns the caller's deployment for one model version,
// if it already exists. Matching is by source model plus the resolved
// ModelVersion name, so different versions are independent deployments.
func (s *WorkspaceService) inferenceForVersion(ownerID int64, modelName, versionName string) (model.Workspace, bool) {
	var rows []model.Workspace
	if err := model.DB.Where("owner_id = ? AND kind = ? AND source_kind = ? AND source_name = ?",
		ownerID, WorkspaceInference, FavoriteModel, modelName).Find(&rows).Error; err != nil {
		return model.Workspace{}, false
	}
	for _, row := range rows {
		var matched MatchedResources
		if err := json.Unmarshal([]byte(row.Matched), &matched); err != nil {
			continue
		}
		if matched.ModelVersion == versionName {
			return row, true
		}
	}
	return model.Workspace{}, false
}

// projectInferenceState maps an InferenceService onto the studio phases.
func projectInferenceState(service kube.InferenceService) (phase, reason, endpoint string) {
	endpoint = kube.InferenceServiceEndpoint(service)
	status, statusReason := kube.InferenceServiceState(service)
	switch status {
	case "Ready":
		return model.WorkspaceRunning, "", endpoint
	case "Failed":
		return model.WorkspaceFailed, statusReason, endpoint
	case "":
		// No phase yet: fall back to what the service reports about itself.
		if kube.InferenceServiceReady(service) {
			return model.WorkspaceRunning, "", endpoint
		}
	}
	return model.WorkspaceCreating, "", endpoint
}

// retireNonChatRoute unpublishes a deployment that predates the rule that only
// chat engines get a gateway route. The shared catalog is bounded and a
// non-chat service published there takes a slot a chat model needs, while
// offering no OpenAI-compatible path for clients to call.
func (s *WorkspaceService) retireNonChatRoute(ctx context.Context, row model.Workspace, service kube.InferenceService) {
	if ChatCapableEngine(agentModelEngine(row)) || !service.HasRoute() {
		return
	}
	if err := s.cluster.UnpublishInferenceService(ctx, row.Namespace, row.Name); err != nil {
		log.Printf("studio: unpublish non-chat model %s/%s: %v", row.Namespace, row.Name, err)
	}
}

// advanceFineTune registers the adapter as a ModelVersion once training
// succeeds. There is no merge step: the serving profile loads the adapter
// through --lora-paths, and the adapter already lives inside the base tree.
func (s *WorkspaceService) advanceFineTune(ctx context.Context, row model.Workspace) (phase, reason, modelVersion string) {
	if row.ModelVersion != "" {
		return model.WorkspaceReady, "", row.ModelVersion
	}
	if s.cfg.StudioDryRun || s.cluster == nil || s.modelInfo == nil {
		return model.WorkspaceSucceeded, "", ""
	}
	// Training itself is done, so a registration problem is reported with the
	// reason on a successful run rather than as a failed one: the work the user
	// asked for completed, and the registration is retried on the next pass.
	artifact, ok := s.modelInfo(ctx, row.SourceName)
	if !ok {
		return model.WorkspaceSucceeded, "BASE_MODEL_MISSING", ""
	}
	if apiErr := s.registerModelVersion(ctx, row, artifact); apiErr != nil {
		return model.WorkspaceSucceeded, apiErr.Code, ""
	}
	return model.WorkspaceReady, "", modelVersionName(artifact.Model, adapterVersion(row))
}

// adapterVersion is the version half of a fine-tuned ModelVersion's name. The
// platform requires metadata.name to be <model>-<version> (optionally with a
// suffix), so the version cannot simply repeat the workspace name: it is the
// dataset and owner that distinguish this adapter from the base version.
func adapterVersion(row model.Workspace) string {
	var matched MatchedResources
	_ = json.Unmarshal([]byte(row.Matched), &matched)
	dataset := matched.Dataset
	if dataset == "" {
		dataset = "finetune"
	}
	slug := dnsNamePattern.ReplaceAllString(strings.ToLower(dataset), "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		slug = "finetune"
	}
	return fmt.Sprintf("%s-u%d-lora", slug, row.OwnerID)
}

func modelVersionName(baseModel, version string) string { return baseModel + "-" + version }

// inheritedModelVersionAnnotations are the catalog and display annotations a
// fine-tune version inherits from its base ModelVersion. The fine-tune job keys
// (base-modelversion, finetune-*, lora-adapter) are deliberately not listed:
// registerModelVersion writes those from the current job.
var inheritedModelVersionAnnotations = []string{
	"ai.cubestack.io/departments",
	"ai.cubestack.io/modalities",
	"ai.cubestack.io/tasks",
	"ai.cubestack.io/evidence",
	"ai.cubestack.io/publisher",
	"ai.cubestack.io/license",
	"ai.cubestack.io/distribution",
	"ai.cubestack.io/description",
	"medrouter.io/display-name",
	"medrouter.io/task",
	"medrouter.io/usage-boundary",
	"medrouter.io/tags",
	"medrouter.io/featured",
	"medrouter.io/publisher",
	"medrouter.io/license",
	"medrouter.io/finetune",
	"medrouter.io/finetune-tasks",
	// The adapter lives inside the base model tree, so the derived version is
	// browsable through the same prewarmed S3 copy as its base.
	prewarmS3Annotation,
	// A fine-tuned version is deployable exactly when its base is, and it
	// carries the same accelerator hint.
	annotationRunnable,
	annotationAccelerator,
	// A fine-tune keeps the base version's native task unless its own version
	// is annotated differently later.
	NoOpenAIAnnotation,
}

func inheritModelVersionAnnotations(dst, src map[string]string) {
	for _, key := range inheritedModelVersionAnnotations {
		if value, ok := src[key]; ok {
			dst[key] = value
		}
	}
}

// registerModelVersion makes the adapter discoverable and deployable. The base
// family is preserved (same spec.model) so it appears as a version of the
// original model; the storage stays the base directory and the annotation tells
// the deployment where the adapter sits inside it.
func (s *WorkspaceService) registerModelVersion(ctx context.Context, row model.Workspace, artifact ModelArtifact) *common.APIError {
	name := modelVersionName(artifact.Model, adapterVersion(row))
	exists, err := s.cluster.ModelVersionExists(ctx, name)
	if err != nil {
		return workspaceAPIError(err)
	}
	if exists {
		return nil
	}
	var matched MatchedResources
	_ = json.Unmarshal([]byte(row.Matched), &matched)

	// The catalog card is built from the newest version's annotations, so a
	// LoRA version that only carries fine-tune facts makes the whole model
	// look unpublished. Inherit the base version's catalog/display
	// annotations first; the fine-tune facts below always overwrite.
	annotations := map[string]string{}
	if base, ok, err := s.cluster.GetModelVersion(ctx, artifact.Name); err != nil {
		return workspaceAPIError(err)
	} else if ok {
		inheritModelVersionAnnotations(annotations, base.Metadata.Annotations)
	}
	annotations["medrouter.io/base-modelversion"] = artifact.Name
	annotations["medrouter.io/finetune-method"] = "lora"
	annotations["medrouter.io/finetune-job"] = row.Name
	annotations["medrouter.io/lora-adapter"] = adapterSubdir(row.Name)
	if matched.Dataset != "" {
		annotations["medrouter.io/finetune-dataset"] = matched.Dataset
	}
	labels := map[string]string{
		"app.kubernetes.io/managed-by": "medrouter",
		"medrouter.io/finetuned":       "true",
	}
	spec := map[string]any{
		"model":        artifact.Model,
		"version":      adapterVersion(row),
		"architecture": artifact.Architecture,
		"quantization": artifact.Quantization,
		// Same weights as the base: the adapter is a directory inside this
		// mount, which is what the serving pod needs.
		"storage": map[string]any{
			"strategy": "HostPath",
			"hostPath": map[string]any{"path": artifact.Storage.HostPath.Path},
		},
	}
	if err := s.cluster.CreateModelVersion(ctx, name, labels, annotations, spec); err != nil {
		var status *kube.StatusError
		if errors.As(err, &status) && status.Reason == "ALREADY_EXISTS" {
			return nil
		}
		return workspaceAPIError(err)
	}
	return nil
}
