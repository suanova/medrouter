package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/suanova/medrouter/internal/common"
	"github.com/suanova/medrouter/internal/config"
	"github.com/suanova/medrouter/internal/kube"
	"github.com/suanova/medrouter/internal/model"
)

// Invoke kinds name the native API a deployed custom model exposes. Chat
// engines are not listed here: they are used through the Chat page.
const (
	InvokeNer      = "ner"
	InvokeZeroShot = "zeroshot"
	InvokeRerank   = "rerank"
	InvokeSegment  = "segment"
	InvokeTotalseg = "totalseg"
)

// NoOpenAIAnnotation marks a ModelVersion that does not serve an
// OpenAI-compatible chat API but can still be used from 模型试用. Its value is
// a JSON description of the native API:
//
//	medrouter.io/no-openai: '{"action":"ner","path":"/predict"}'
//
// action selects the form and request builder; path is the upstream endpoint
// (defaults to the action's standard path). Presence of the annotation is what
// adds the version to the trial list, so the model library — not a hardcoded
// model-name table — decides what is offered.
const NoOpenAIAnnotation = "medrouter.io/no-openai"

// InvokeSpec is the native API one ModelVersion declares.
type InvokeSpec struct {
	Action string `json:"action"`
	Path   string `json:"path,omitempty"`
}

// invokeKindAliases accept the spellings an operator is likely to write.
var invokeKindAliases = map[string]string{
	"ner":                InvokeNer,
	"zeroshot":           InvokeZeroShot,
	"zero-shot":          InvokeZeroShot,
	"zero_shot":          InvokeZeroShot,
	"rerank":             InvokeRerank,
	"re-rank":            InvokeRerank,
	"segment":            InvokeSegment,
	"segmentation":       InvokeSegment,
	"totalseg":           InvokeTotalseg,
	"total-seg":          InvokeTotalseg,
	"totalsegmentator":   InvokeTotalseg,
	"total_segmentation": InvokeTotalseg,
}

// normalizeInvokeAction returns the canonical action name, or "".
func normalizeInvokeAction(raw string) string {
	return invokeKindAliases[strings.ToLower(strings.TrimSpace(raw))]
}

// InvokeSpecFromAnnotations parses the no-openai annotation. A bare action
// ("ner") is accepted as shorthand for {"action":"ner"}.
func InvokeSpecFromAnnotations(annotations map[string]string) (InvokeSpec, bool) {
	raw := strings.TrimSpace(annotations[NoOpenAIAnnotation])
	if raw == "" {
		return InvokeSpec{}, false
	}
	var spec InvokeSpec
	if strings.HasPrefix(raw, "{") {
		if err := json.Unmarshal([]byte(raw), &spec); err != nil {
			return InvokeSpec{}, false
		}
	} else {
		spec.Action = raw
	}
	spec.Action = normalizeInvokeAction(spec.Action)
	if spec.Action == "" {
		return InvokeSpec{}, false
	}
	spec.Path = strings.TrimSpace(spec.Path)
	if spec.Path == "" {
		spec.Path = invokePaths[spec.Action]
	}
	if !validInvokePath(spec.Path) {
		return InvokeSpec{}, false
	}
	return spec, true
}

// validInvokePath keeps the annotation from turning the proxy into an
// arbitrary-URL fetch: the host is always the service endpoint, and only a
// plain absolute path is allowed.
func validInvokePath(path string) bool {
	if path == "" || len(path) > 256 || !strings.HasPrefix(path, "/") {
		return false
	}
	if strings.Contains(path, "..") || strings.Contains(path, "://") {
		return false
	}
	for _, char := range path {
		if char <= ' ' || char == '\\' {
			return false
		}
	}
	return true
}

// InvokeSpecForWorkspace resolves the declared API from the ModelVersion
// recorded in the workspace, so an annotation added after deployment takes
// effect on the next reconcile or invocation. ok is false when the version
// cannot be read.
func InvokeSpecForWorkspace(ctx context.Context, cluster WorkspaceCluster, row model.Workspace) (InvokeSpec, bool) {
	if cluster == nil {
		return InvokeSpec{}, false
	}
	ref := workspaceModelVersion(row)
	if ref == "" {
		return InvokeSpec{}, false
	}
	version, found, err := cluster.GetModelVersion(ctx, ref)
	if err != nil || !found {
		return InvokeSpec{}, false
	}
	return InvokeSpecFromAnnotations(version.Metadata.Annotations)
}

// workspaceModelVersion is the ModelVersion ref a deployment was matched to.
func workspaceModelVersion(row model.Workspace) string {
	if row.Matched != "" {
		var matched MatchedResources
		if err := json.Unmarshal([]byte(row.Matched), &matched); err == nil && matched.ModelVersion != "" {
			return matched.ModelVersion
		}
	}
	return row.ModelVersion
}

const (
	// invokeMaxResponseBytes caps one upstream reply. TotalSegmentator returns
	// its NIfTI bundle base64-encoded inside JSON, so this has to be generous.
	invokeMaxResponseBytes = 256 << 20
	// invokeConcurrency bounds simultaneous upstream calls so a few large
	// uploads cannot exhaust the process.
	invokeConcurrency = 2
)

var invokeSlots = make(chan struct{}, invokeConcurrency)

// invokeTimeouts apply per task: segmentation models are much slower than NER.
var invokeTimeouts = map[string]time.Duration{
	InvokeNer:      60 * time.Second,
	InvokeZeroShot: 120 * time.Second,
	InvokeRerank:   120 * time.Second,
	InvokeSegment:  300 * time.Second,
	InvokeTotalseg: 30 * time.Minute,
}

// invokePaths are the default upstream path per action; a ModelVersion may
// override it in its medrouter.io/no-openai annotation.
var invokePaths = map[string]string{
	InvokeNer:      "/predict",
	InvokeZeroShot: "/zero_shot_classify",
	InvokeRerank:   "/rerank",
	InvokeSegment:  "/segment",
	InvokeTotalseg: "/segment",
}

// InvokeRequest is the browser payload. Only the fields relevant to Action are
// forwarded; the proxy never takes a path from the client.
type InvokeRequest struct {
	Action              string      `json:"action"`
	Text                string      `json:"text"`
	AggregationStrategy string      `json:"aggregation_strategy"`
	ImageB64            string      `json:"image_b64"`
	NiftiB64            string      `json:"nifti_b64"`
	Labels              []string    `json:"labels"`
	Query               string      `json:"query"`
	Articles            []string    `json:"articles"`
	Points              [][]float64 `json:"points"`
	PointLabels         []int       `json:"point_labels"`
	Box                 []float64   `json:"box"`
	Task                string      `json:"task"`
}

// ModelInvoker proxies one task-specific call to the caller's running
// inference service. The AI gateway only understands standard AI API paths, so
// custom endpoints (/predict, /segment, ...) must be reached through the
// service endpoint from inside the cluster.
type ModelInvoker struct {
	cfg        *config.Config
	workspaces *WorkspaceService
	client     *http.Client
}

func NewModelInvoker(cfg *config.Config, workspaces *WorkspaceService) *ModelInvoker {
	return &ModelInvoker{
		cfg:        cfg,
		workspaces: workspaces,
		// The per-request timeout is enforced with the request context.
		client: &http.Client{},
	}
}

// Invoke validates ownership and the requested task, then posts the task body
// to the service and returns its JSON reply verbatim.
func (m *ModelInvoker) Invoke(ctx context.Context, ownerID int64, name string, req InvokeRequest) (json.RawMessage, *common.APIError) {
	name = strings.TrimSpace(name)
	if ownerID <= 0 || name == "" {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_REQUEST", "Choose a running model")
	}
	var row model.Workspace
	err := model.DB.Where("owner_id = ? AND kind = ? AND phase = ? AND name = ?",
		ownerID, WorkspaceInference, model.WorkspaceRunning, name).
		First(&row).Error
	if err != nil {
		return nil, common.NewAPIErrorStatus(http.StatusNotFound, "MODEL_NOT_RUNNING",
			"That model is not running in your Studio")
	}
	kind := row.InvokeKind
	path := row.InvokePath
	if kind == "" || path == "" {
		// Rows deployed before the annotation existed are refreshed by the
		// reconciler; reading the version here keeps a just-annotated model
		// usable immediately.
		if spec, ok := InvokeSpecForWorkspace(ctx, m.cluster(), row); ok {
			if kind == "" {
				kind = spec.Action
			}
			if path == "" {
				path = spec.Path
			}
		}
	}
	if kind == "" {
		return nil, common.NewAPIErrorStatus(http.StatusConflict, "MODEL_NOT_INVOCABLE",
			"That model does not expose a runnable task")
	}
	if path == "" {
		path = invokePaths[kind]
	}
	if !validInvokePath(path) {
		return nil, common.NewAPIErrorStatus(http.StatusConflict, "MODEL_NOT_INVOCABLE",
			"The model declares an invalid API path")
	}
	action := strings.TrimSpace(req.Action)
	if action == "" {
		action = kind
	}
	if action != kind {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, "ACTION_MISMATCH",
			"That action does not belong to this model")
	}
	body, apiErr := invokeBody(action, req)
	if apiErr != nil {
		return nil, apiErr
	}
	endpoint := m.endpoint(ctx, row)
	if endpoint == "" {
		return nil, common.NewAPIErrorStatus(http.StatusConflict, "MODEL_NOT_READY",
			"The model is running but has not published an endpoint yet")
	}

	timeout := invokeTimeouts[action]
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	select {
	case invokeSlots <- struct{}{}:
		defer func() { <-invokeSlots }()
	case <-callCtx.Done():
		return nil, common.NewAPIErrorStatus(http.StatusServiceUnavailable, "MODEL_BUSY",
			"The model is busy; try again in a moment")
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return nil, common.NewAPIErrorStatus(http.StatusInternalServerError, "INTERNAL_ERROR", "Internal server error")
	}
	url := endpointURL(endpoint) + path
	httpReq, err := http.NewRequestWithContext(callCtx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return nil, common.NewAPIErrorStatus(http.StatusInternalServerError, "INTERNAL_ERROR", "Internal server error")
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := m.client.Do(httpReq)
	if err != nil {
		log.Printf("model invoke: %s %s: %v", action, name, err)
		return nil, common.NewAPIErrorStatus(http.StatusBadGateway, "MODEL_INVOKE_FAILED",
			"The model did not answer; check that it is still running")
	}
	defer resp.Body.Close()

	reply, err := io.ReadAll(io.LimitReader(resp.Body, invokeMaxResponseBytes+1))
	if err != nil {
		log.Printf("model invoke: read %s: %v", name, err)
		return nil, common.NewAPIErrorStatus(http.StatusBadGateway, "MODEL_INVOKE_FAILED",
			"The model reply could not be read")
	}
	if int64(len(reply)) > invokeMaxResponseBytes {
		return nil, common.NewAPIErrorStatus(http.StatusBadGateway, "MODEL_REPLY_TOO_LARGE",
			"The model reply is too large to return through the browser")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		message := upstreamErrorMessage(reply)
		log.Printf("model invoke: %s %s -> %d: %s", action, name, resp.StatusCode, message)
		if message == "" {
			message = "The model rejected the request"
		}
		return nil, common.NewAPIErrorStatus(http.StatusBadGateway, "MODEL_INVOKE_FAILED", message)
	}
	return json.RawMessage(reply), nil
}

// cluster returns the workspace cluster, if one is wired.
func (m *ModelInvoker) cluster() WorkspaceCluster {
	if m.workspaces == nil {
		return nil
	}
	return m.workspaces.cluster
}

// endpoint resolves the service address from the live InferenceService, with
// the stored value as a fallback when the cluster is unavailable.
func (m *ModelInvoker) endpoint(ctx context.Context, row model.Workspace) string {
	if cluster := m.cluster(); cluster != nil {
		if service, found, err := cluster.GetInferenceService(ctx, row.Namespace, row.Name); err == nil && found {
			if endpoint := kube.InferenceServiceEndpoint(service); endpoint != "" {
				return endpoint
			}
		}
	}
	return row.Endpoint
}

// endpointURL turns the operator's "svc.ns.svc:30000" address into an HTTP URL.
func endpointURL(endpoint string) string {
	endpoint = strings.TrimRight(endpoint, "/")
	if strings.HasPrefix(endpoint, "http://") || strings.HasPrefix(endpoint, "https://") {
		return endpoint
	}
	return "http://" + endpoint
}

func upstreamErrorMessage(reply []byte) string {
	var payload struct {
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(reply, &payload); err == nil && payload.Detail != "" {
		return payload.Detail
	}
	text := strings.TrimSpace(string(reply))
	if len(text) > 300 {
		text = text[:300]
	}
	return text
}

// invokeBody validates the action payload and builds the exact JSON the model
// expects. Unknown actions are rejected before any upstream call.
func invokeBody(action string, req InvokeRequest) (map[string]any, *common.APIError) {
	invalid := func(message string) (map[string]any, *common.APIError) {
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, "INVALID_REQUEST", message)
	}
	switch action {
	case InvokeNer:
		text := strings.TrimSpace(req.Text)
		if text == "" {
			return invalid("Write some text to analyse")
		}
		body := map[string]any{"text": text}
		if strategy := strings.TrimSpace(req.AggregationStrategy); strategy != "" {
			body["aggregation_strategy"] = strategy
		}
		return body, nil
	case InvokeZeroShot:
		if strings.TrimSpace(req.ImageB64) == "" {
			return invalid("Upload an image")
		}
		labels := cleanStrings(req.Labels)
		if len(labels) == 0 {
			return invalid("Add at least one candidate label")
		}
		return map[string]any{"image_b64": req.ImageB64, "labels": labels}, nil
	case InvokeRerank:
		query := strings.TrimSpace(req.Query)
		if query == "" {
			return invalid("Write a query")
		}
		articles := cleanStrings(req.Articles)
		if len(articles) == 0 {
			return invalid("Add at least one candidate document")
		}
		return map[string]any{"query": query, "articles": articles}, nil
	case InvokeSegment:
		if strings.TrimSpace(req.ImageB64) == "" {
			return invalid("Upload an image")
		}
		body := map[string]any{"image_b64": req.ImageB64}
		if len(req.Box) > 0 {
			if len(req.Box) != 4 {
				return invalid("A box needs four coordinates: x1, y1, x2, y2")
			}
			body["box"] = req.Box
		}
		if len(req.Points) > 0 {
			body["points"] = req.Points
			if len(req.PointLabels) != len(req.Points) {
				return invalid("Each point needs a label")
			}
			body["point_labels"] = req.PointLabels
		}
		if _, hasBox := body["box"]; !hasBox && len(req.Points) == 0 {
			return invalid("Add a box or at least one point prompt")
		}
		return body, nil
	case InvokeTotalseg:
		if strings.TrimSpace(req.NiftiB64) == "" {
			return invalid("Upload a NIfTI volume")
		}
		body := map[string]any{"nifti_b64": req.NiftiB64}
		if task := strings.TrimSpace(req.Task); task != "" {
			body["task"] = task
		}
		return body, nil
	default:
		return nil, common.NewAPIErrorStatus(http.StatusBadRequest, "UNKNOWN_ACTION",
			fmt.Sprintf("Unknown action %q", action))
	}
}

func cleanStrings(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
