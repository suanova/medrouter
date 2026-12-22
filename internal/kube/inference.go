package kube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

const (
	inferenceServiceBase = "/apis/ai.cubestack.io/v1alpha1/namespaces/%s/inferenceservices"
	modelVersionBase     = "/apis/ai.cubestack.io/v1alpha1/modelversions"
)

// InferenceService decodes the spec facts the studio reconciles and the status
// it projects.
type InferenceService struct {
	Metadata ObjectMeta             `json:"metadata"`
	Spec     InferenceServiceSpec   `json:"spec"`
	Status   InferenceServiceStatus `json:"status"`
}

// InferenceServiceRoute is one service's gateway publication. The operator
// treats an absent route, or one without an aigatewayRouter, as not published:
// the service is then reachable only through its ClusterIP endpoint.
type InferenceServiceRoute struct {
	AIGatewayRouter string `json:"aigatewayRouter,omitempty"`
	ModelName       string `json:"modelName,omitempty"`
}

type InferenceServiceSpec struct {
	Route *InferenceServiceRoute `json:"route,omitempty"`
}

// HasRoute reports whether the service is published to a gateway. Decoding the
// route (rather than accepting any non-null JSON) keeps an empty object, or an
// object with an empty router, from being mistaken for a publication.
func (s InferenceService) HasRoute() bool {
	return s.Spec.Route != nil && strings.TrimSpace(s.Spec.Route.AIGatewayRouter) != ""
}

type InferenceServiceStatus struct {
	// Phase is the operator's own one-word summary: Pending, Progressing,
	// Ready or Failed. It is absent until the first verdict.
	Phase      *InferenceServicePhase `json:"phase,omitempty"`
	Conditions []Condition            `json:"conditions"`
	// Endpoint is the current operator shape: {"internal": "svc.ns.svc:30000"}.
	Endpoint *InferenceEndpoint `json:"endpoint,omitempty"`
	// Endpoints is intentionally free-form: the operator has changed its shape
	// once already, and the studio only needs an address when one is present.
	Endpoints []map[string]any `json:"endpoints"`
}

type InferenceEndpoint struct {
	Internal string `json:"internal"`
}

type InferenceServicePhase struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// CreateInferenceService posts one service spec into a namespace.
func (c *Client) CreateInferenceService(ctx context.Context, namespace, name string, labels map[string]string, spec map[string]any) (InferenceService, error) {
	payload := map[string]any{
		"apiVersion": "ai.cubestack.io/v1alpha1",
		"kind":       "InferenceService",
		"metadata":   map[string]any{"name": name, "labels": labels},
		"spec":       spec,
	}
	var service InferenceService
	err := c.send(ctx, http.MethodPost, fmt.Sprintf(inferenceServiceBase, namespace), "application/json", payload, &service)
	return service, err
}

// GetInferenceService reads one service. found is false on 404.
func (c *Client) GetInferenceService(ctx context.Context, namespace, name string) (InferenceService, bool, error) {
	var service InferenceService
	err := c.send(ctx, http.MethodGet, fmt.Sprintf(inferenceServiceBase, namespace)+"/"+name, "", nil, &service)
	if err != nil {
		var status *StatusError
		if errors.As(err, &status) && status.Status == http.StatusNotFound {
			return InferenceService{}, false, nil
		}
		return InferenceService{}, false, err
	}
	return service, true, nil
}

// UnpublishInferenceService removes the gateway route from one service without
// touching its workload, leaving the ClusterIP endpoint in place. A merge patch
// with a null route is idempotent, so the reconciler can retry safely.
func (c *Client) UnpublishInferenceService(ctx context.Context, namespace, name string) error {
	return c.send(ctx, http.MethodPatch, fmt.Sprintf(inferenceServiceBase, namespace)+"/"+name,
		"application/merge-patch+json", map[string]any{"spec": map[string]any{"route": nil}}, nil)
}

// DeleteInferenceService removes one service.
func (c *Client) DeleteInferenceService(ctx context.Context, namespace, name string) error {
	return c.send(ctx, http.MethodDelete, fmt.Sprintf(inferenceServiceBase, namespace)+"/"+name, "", nil, nil)
}

// CreateModelVersion registers a new cluster-scoped ModelVersion.
func (c *Client) CreateModelVersion(ctx context.Context, name string, labels, annotations map[string]string, spec map[string]any) error {
	payload := map[string]any{
		"apiVersion": "ai.cubestack.io/v1alpha1",
		"kind":       "ModelVersion",
		"metadata": map[string]any{
			"name":        name,
			"labels":      labels,
			"annotations": annotations,
		},
		"spec": spec,
	}
	return c.send(ctx, http.MethodPost, modelVersionBase, "application/json", payload, nil)
}

// CreateDataset registers a new cluster-scoped Dataset version.
func (c *Client) CreateDataset(ctx context.Context, name string, labels, annotations map[string]string, spec map[string]any) error {
	payload := map[string]any{
		"apiVersion": "ai.cubestack.io/v1alpha1",
		"kind":       "Dataset",
		"metadata": map[string]any{
			"name":        name,
			"labels":      labels,
			"annotations": annotations,
		},
		"spec": spec,
	}
	return c.send(ctx, http.MethodPost, datasetPath, "application/json", payload, nil)
}

// DatasetExists reports whether a Dataset CR is already registered.
func (c *Client) DatasetExists(ctx context.Context, name string) (bool, error) {
	var out json.RawMessage
	err := c.send(ctx, http.MethodGet, datasetPath+"/"+name, "", nil, &out)
	if err != nil {
		var status *StatusError
		if errors.As(err, &status) && status.Status == http.StatusNotFound {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// ModelVersionExists reports whether a ModelVersion is already registered.
func (c *Client) ModelVersionExists(ctx context.Context, name string) (bool, error) {
	var out json.RawMessage
	err := c.send(ctx, http.MethodGet, modelVersionBase+"/"+name, "", nil, &out)
	if err != nil {
		var status *StatusError
		if errors.As(err, &status) && status.Status == http.StatusNotFound {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// GetModelVersion returns one ModelVersion. ok is false when it does not exist.
func (c *Client) GetModelVersion(ctx context.Context, name string) (ModelVersion, bool, error) {
	var out ModelVersion
	err := c.send(ctx, http.MethodGet, modelVersionBase+"/"+name, "", nil, &out)
	if err != nil {
		var status *StatusError
		if errors.As(err, &status) && status.Status == http.StatusNotFound {
			return ModelVersion{}, false, nil
		}
		return ModelVersion{}, false, err
	}
	return out, true, nil
}

// InferenceServiceState returns the operator's phase and its reason. The
// conditions are a set of independent facts, several of them False when all is
// well (Customized, ProfileDrifted, ProfileDeprecated); reading them for a
// failure reports healthy services as broken. The phase is the operator's own
// summary of the same conditions.
func InferenceServiceState(service InferenceService) (name, reason string) {
	if service.Status.Phase == nil {
		return "", ""
	}
	return service.Status.Phase.Name, service.Status.Phase.Reason
}

// InferenceServiceReady reports whether the service has a Ready condition.
func InferenceServiceReady(service InferenceService) bool {
	for _, condition := range service.Status.Conditions {
		if condition.Type == "Ready" {
			return condition.Status == "True"
		}
	}
	return false
}

// InferenceServiceEndpoint returns the first endpoint address the operator
// published, if any.
func InferenceServiceEndpoint(service InferenceService) string {
	if service.Status.Endpoint != nil {
		if internal := service.Status.Endpoint.Internal; internal != "" {
			return internal
		}
	}
	for _, endpoint := range service.Status.Endpoints {
		for _, key := range []string{"address", "url"} {
			if value, ok := endpoint[key].(string); ok && value != "" {
				return value
			}
		}
	}
	return ""
}
