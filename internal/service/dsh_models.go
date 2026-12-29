package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"sort"
	"strings"

	"gorm.io/gorm"

	"github.com/suanova/medrouter/internal/model"
)

// AgentModel is one deployed inference service the DSH agent can run on. ID is
// the InferenceService route name (also the AI gateway's x-ai-eg-model value);
// Name is the human-readable model/version. Engine is the serving engine
// recorded when the deployment was matched; it is internal because the browser
// contract only carries id and name.
type AgentModel struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	OwnerID int64  `json:"owner_id,omitempty"`
	Engine  string `json:"-"`
}

// chatCapableEngines are the serving engines known to expose an
// OpenAI-compatible chat completion endpoint. Anything else (custom NER,
// embedding or segmentation servers) has no chat API even though it runs as an
// inference service, so selecting it in Chat would only produce an upstream
// 404.
var chatCapableEngines = map[string]bool{
	"vllm":     true,
	"sglang":   true,
	"tgi":      true,
	"lmdeploy": true,
}

// ChatCapableEngine reports whether engine serves a chat completion API. An
// empty engine name is treated as capable so a deployment created before the
// engine was recorded is not hidden; an unknown non-empty engine is hidden
// until it is added to the allowlist.
func ChatCapableEngine(engine string) bool {
	engine = strings.ToLower(strings.TrimSpace(engine))
	if engine == "" {
		return true
	}
	return chatCapableEngines[engine]
}

// agentModelEngine extracts the serving engine from the matched resources that
// were recorded at deploy time (Matched.Image is "<engine> <version>").
func agentModelEngine(row model.Workspace) string {
	if row.Matched == "" {
		return ""
	}
	var matched MatchedResources
	if err := json.Unmarshal([]byte(row.Matched), &matched); err != nil {
		return ""
	}
	fields := strings.Fields(matched.Image)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// ListRunningInferenceModels returns every running inference deployment, or
// only one user's when ownerID > 0. The dsh runtime receives the full list (it
// serves every account); the Chat page receives the caller's.
func ListRunningInferenceModels(ownerID int64) ([]AgentModel, error) {
	query := model.DB.Where("kind = ? AND phase = ?", WorkspaceInference, model.WorkspaceRunning)
	if ownerID > 0 {
		query = query.Where("owner_id = ?", ownerID)
	}
	var rows []model.Workspace
	if err := query.Order("name asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	models := make([]AgentModel, 0, len(rows))
	for _, row := range rows {
		if row.Name == "" {
			continue
		}
		models = append(models, AgentModel{
			ID:      row.Name,
			Name:    agentModelDisplay(row),
			OwnerID: row.OwnerID,
			Engine:  agentModelEngine(row),
		})
	}
	return models, nil
}

// UserCanUseAgentModel reports whether name is one of the user's running
// inference services. Selecting another account's service is rejected here,
// before the model id reaches dsh or the AI gateway.
func UserCanUseAgentModel(ownerID int64, name string) (bool, error) {
	if ownerID <= 0 || name == "" {
		return false, nil
	}
	var count int64
	err := model.DB.Model(&model.Workspace{}).
		Where("owner_id = ? AND kind = ? AND phase = ? AND name = ?",
			ownerID, WorkspaceInference, model.WorkspaceRunning, name).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// RunningAgentModelChatCapable reports whether name is one of the caller's
// running deployments and, if so, whether it serves a chat API. found=false
// means the selection is not a running deployment (an external model, for
// example), so the caller should not apply the chat capability rule.
func RunningAgentModelChatCapable(ownerID int64, name string) (found, capable bool, err error) {
	if ownerID <= 0 || name == "" {
		return false, false, nil
	}
	var row model.Workspace
	err = model.DB.Where("owner_id = ? AND kind = ? AND phase = ? AND name = ?",
		ownerID, WorkspaceInference, model.WorkspaceRunning, name).
		First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return true, ChatCapableEngine(agentModelEngine(row)), nil
}

// agentModelDisplay prefers the deployed ModelVersion (which carries a
// fine-tuned adapter) over the base model name.
func agentModelDisplay(row model.Workspace) string {
	if row.Spec != "" {
		var spec struct {
			ModelRef  string            `json:"modelRef"`
			ModelRefs map[string]string `json:"modelRefs"`
		}
		if err := json.Unmarshal([]byte(row.Spec), &spec); err == nil {
			if ref := modelRefFromSpec(spec.ModelRefs, spec.ModelRef); ref != "" {
				return ref
			}
		}
	}
	if row.SourceName != "" {
		return row.SourceName
	}
	return row.Name
}

// modelRefFromSpec resolves the displayed model version from a stored
// workspace spec. New rows carry spec.modelRefs (role -> ModelVersion);
// older rows carry the single spec.modelRef string.
func modelRefFromSpec(refs map[string]string, legacy string) string {
	if len(refs) > 0 {
		roles := make([]string, 0, len(refs))
		for role := range refs {
			roles = append(roles, role)
		}
		sort.Strings(roles)
		for _, role := range roles {
			if ref := refs[role]; ref != "" {
				return ref
			}
		}
	}
	return legacy
}

// AgentModelCatalogHash identifies one set of model routes. The dsh Deployment
// carries it as a pod-template annotation; a change there rolls the runtime so
// its startup catalog includes the new set. External entries are hashed in
// full (including the key) so rotating a key or changing a baseURL also rolls
// the runtime.
func AgentModelCatalogHash(models []AgentModel, external []ExternalAgentModel) string {
	hasher := sha256.New()
	for _, agentModel := range models {
		_, _ = hasher.Write([]byte(agentModel.ID))
		_, _ = hasher.Write([]byte{'\n'})
	}
	for _, entry := range external {
		raw, err := json.Marshal(entry)
		if err != nil {
			continue
		}
		_, _ = hasher.Write(raw)
		_, _ = hasher.Write([]byte{'\n'})
	}
	return hex.EncodeToString(hasher.Sum(nil)[:8])
}

// deploymentAnnotator is the slice of the cluster client the catalog sync
// needs. Asserting it keeps the WorkspaceCluster interface (and its test
// fakes) unchanged for deployments that do not run the DSH runtime.
type deploymentAnnotator interface {
	SetDeploymentPodAnnotation(ctx context.Context, namespace, name, key, value string) error
}

const dshCatalogAnnotation = "medrouter.io/dsh-model-catalog"

// WithDshCatalog wires the runtime Deployment MedRouter rolls when the served
// model set changes.
func (s *WorkspaceService) WithDshCatalog(name, namespace string) *WorkspaceService {
	s.dshDeployment = name
	s.dshNamespace = namespace
	return s
}

// WithScienceDshCatalog wires the separate dsh-science Deployment to the same
// model-catalog roll. Both runtimes resolve models at startup.
func (s *WorkspaceService) WithScienceDshCatalog(name, namespace string) *WorkspaceService {
	s.scienceDshDeployment = name
	s.scienceDshNamespace = namespace
	return s
}

// syncAgentCatalog bumps the dsh Deployment's pod-template annotation when the
// running inference set differs from the last one applied. The runtime
// regenerates its pi-ai routes from that set at startup.
func (s *WorkspaceService) syncAgentCatalog(ctx context.Context) {
	if s.cluster == nil {
		return
	}
	type catalogTarget struct{ namespace, name string }
	var targets []catalogTarget
	if s.dshDeployment != "" && s.dshNamespace != "" {
		targets = append(targets, catalogTarget{s.dshNamespace, s.dshDeployment})
	}
	if s.scienceDshDeployment != "" && s.scienceDshNamespace != "" {
		targets = append(targets, catalogTarget{s.scienceDshNamespace, s.scienceDshDeployment})
	}
	if len(targets) == 0 {
		return
	}
	annotator, ok := s.cluster.(deploymentAnnotator)
	if !ok {
		return
	}
	models, err := ListRunningInferenceModels(0)
	if err != nil {
		return
	}
	var external []ExternalAgentModel
	if s.cfg != nil && s.cfg.DshExternalModelsFile != "" {
		external, err = LoadExternalAgentModels(s.cfg.DshExternalModelsFile)
		if err != nil {
			// Keep the last applied catalog: rolling to a half-read Secret
			// would drop every external route. Warn once, not every reconcile.
			s.catalogMu.Lock()
			warned := s.externalWarned
			s.externalWarned = true
			s.catalogMu.Unlock()
			if !warned {
				log.Printf("dsh catalog: external models: %v", err)
			}
			return
		}
		s.catalogMu.Lock()
		s.externalWarned = false
		s.catalogMu.Unlock()
	}
	hash := AgentModelCatalogHash(models, external)

	s.catalogMu.Lock()
	if s.catalogHashes == nil {
		s.catalogHashes = make(map[string]string)
	}
	s.catalogMu.Unlock()

	var failed error
	for _, target := range targets {
		key := target.namespace + "/" + target.name
		s.catalogMu.Lock()
		applied := s.catalogHashes[key]
		s.catalogMu.Unlock()
		if applied == hash {
			continue
		}
		if err := annotator.SetDeploymentPodAnnotation(ctx, target.namespace, target.name, dshCatalogAnnotation, hash); err != nil {
			// Keep this target at its previous hash and keep going so one
			// missing or unhealthy runtime cannot block the other's refresh.
			if failed == nil {
				failed = err
				s.catalogMu.Lock()
				warned := s.catalogWarned
				s.catalogWarned = true
				s.catalogMu.Unlock()
				if !warned {
					log.Printf("dsh catalog: could not roll %s/%s: %v", target.namespace, target.name, err)
				}
			}
			continue
		}
		s.catalogMu.Lock()
		s.catalogHashes[key] = hash
		s.catalogMu.Unlock()
	}
	if failed == nil {
		s.catalogMu.Lock()
		s.catalogWarned = false
		s.catalogMu.Unlock()
	}
}
