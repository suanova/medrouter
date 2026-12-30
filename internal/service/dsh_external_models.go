package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
)

// ExternalAgentModel is one OpenAI-compatible endpoint configured outside the
// platform, for example a public DeepSeek or Qwen API. MedRouter reads the list
// from a JSON file mounted from a Secret; the dsh runtime fetches it from
// MedRouter at startup and turns each entry into a pi-ai route.
type ExternalAgentModel struct {
	ID string `json:"id"`
	// Name is the label shown in the Chat page model picker.
	Name string `json:"name,omitempty"`
	// Model is the upstream model id sent to the endpoint. It defaults to ID.
	Model         string `json:"model,omitempty"`
	BaseURL       string `json:"baseURL"`
	APIKey        string `json:"apiKey,omitempty"`
	ContextWindow int    `json:"contextWindow,omitempty"`
	MaxTokens     int    `json:"maxTokens,omitempty"`
	// Input lists the request modalities the endpoint accepts ("text",
	// "image"). Hand-declared pi-ai routes default to text only unless the
	// catalog declares images, so vision models need this to receive images.
	Input []string `json:"input,omitempty"`
}

// UpstreamModel is the model id the external endpoint expects.
func (m ExternalAgentModel) UpstreamModel() string {
	if model := strings.TrimSpace(m.Model); model != "" {
		return model
	}
	return m.ID
}

// dshExternalModelIDPattern bounds ids that are echoed into the Chat API and
// the generated pi-ai route. Service names are lowercase DNS labels, so the
// wider alphabet cannot collide with a deployed inference service.
var dshExternalModelIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)

// dshExternalUpstreamModelPattern allows the "/" and ":" that hosted providers
// use in model ids (for example "meta-llama/Llama-3-8B").
var dshExternalUpstreamModelPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,199}$`)

// RuntimeAgentModel is one entry in the dsh container's startup catalog. APIKey
// is only populated for external models; the endpoint serving it requires the
// shared DSH_API_KEY and is never exposed to browsers.
type RuntimeAgentModel struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Provider      string   `json:"provider,omitempty"`
	Model         string   `json:"model,omitempty"`
	BaseURL       string   `json:"baseURL,omitempty"`
	APIKey        string   `json:"apiKey,omitempty"`
	ContextWindow int      `json:"contextWindow,omitempty"`
	MaxTokens     int      `json:"maxTokens,omitempty"`
	Input         []string `json:"input,omitempty"`
}

// AgentModelRoute is what dsh-api needs to pin a turn to one model: the pi-ai
// provider route and the model id within it.
type AgentModelRoute struct {
	Provider string
	Model    string
}

// LoadExternalAgentModels reads the JSON document at path. Both a bare array
// and {"models": [...]} are accepted so an operator can paste either form into
// the Secret. An empty path disables external models.
func LoadExternalAgentModels(path string) ([]ExternalAgentModel, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read external models %s: %w", path, err)
	}
	return parseExternalAgentModels(raw)
}

func parseExternalAgentModels(raw []byte) ([]ExternalAgentModel, error) {
	trimmed := bytes.TrimSpace(raw)
	var entries []ExternalAgentModel
	if len(trimmed) > 0 && trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &entries); err != nil {
			return nil, fmt.Errorf("parse external models: %w", err)
		}
	} else {
		var doc struct {
			Models []ExternalAgentModel `json:"models"`
		}
		if err := json.Unmarshal(trimmed, &doc); err != nil {
			return nil, fmt.Errorf("parse external models: %w", err)
		}
		entries = doc.Models
	}

	models := make([]ExternalAgentModel, 0, len(entries))
	seen := make(map[string]struct{}, len(entries))
	for index, entry := range entries {
		entry.ID = strings.TrimSpace(entry.ID)
		entry.Name = strings.TrimSpace(entry.Name)
		entry.Model = strings.TrimSpace(entry.Model)
		entry.BaseURL = strings.TrimRight(strings.TrimSpace(entry.BaseURL), "/")
		entry.APIKey = strings.TrimSpace(entry.APIKey)
		input, inputErr := normalizeExternalAgentModelInput(entry.Input)
		if inputErr != nil {
			return nil, fmt.Errorf("external models[%d]: %w", index, inputErr)
		}
		entry.Input = input
		if err := validateExternalAgentModel(entry); err != nil {
			return nil, fmt.Errorf("external models[%d]: %w", index, err)
		}
		if _, duplicate := seen[entry.ID]; duplicate {
			return nil, fmt.Errorf("external models[%d]: duplicate id %q", index, entry.ID)
		}
		seen[entry.ID] = struct{}{}
		if entry.Name == "" {
			entry.Name = entry.ID
		}
		models = append(models, entry)
	}
	return models, nil
}

func normalizeExternalAgentModelInput(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	normalized := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, modality := range raw {
		modality = strings.ToLower(strings.TrimSpace(modality))
		if modality == "" {
			continue
		}
		if modality != "text" && modality != "image" {
			return nil, fmt.Errorf("invalid input modality %q", modality)
		}
		if !seen[modality] {
			seen[modality] = true
			normalized = append(normalized, modality)
		}
	}
	if len(normalized) == 0 {
		return nil, nil
	}
	return normalized, nil
}

func validateExternalAgentModel(entry ExternalAgentModel) error {
	if !dshExternalModelIDPattern.MatchString(entry.ID) {
		return fmt.Errorf("invalid id %q", entry.ID)
	}
	if entry.Model != "" && !dshExternalUpstreamModelPattern.MatchString(entry.Model) {
		return fmt.Errorf("invalid model %q", entry.Model)
	}
	parsed, err := url.Parse(entry.BaseURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("invalid baseURL %q", entry.BaseURL)
	}
	if entry.ContextWindow < 0 || entry.MaxTokens < 0 {
		return fmt.Errorf("contextWindow and maxTokens must not be negative")
	}
	return nil
}

func externalPickerModels(external []ExternalAgentModel) []AgentModel {
	models := make([]AgentModel, 0, len(external))
	for _, entry := range external {
		models = append(models, AgentModel{ID: entry.ID, Name: entry.Name})
	}
	return models
}

func externalRuntimeModels(external []ExternalAgentModel, externalPrefix string) []RuntimeAgentModel {
	models := make([]RuntimeAgentModel, 0, len(external))
	for _, entry := range external {
		models = append(models, RuntimeAgentModel{
			ID:            entry.ID,
			Name:          entry.Name,
			Provider:      externalPrefix + entry.ID,
			Model:         entry.UpstreamModel(),
			BaseURL:       entry.BaseURL,
			APIKey:        entry.APIKey,
			ContextWindow: entry.ContextWindow,
			MaxTokens:     entry.MaxTokens,
			Input:         entry.Input,
		})
	}
	return models
}

// ListExternalAgentModels is the Science page's picker: only the platform's
// configured external endpoints (for example CubeRouter), never deployments
// started inside MedRouter.
func ListExternalAgentModels(externalFile string) ([]AgentModel, error) {
	external, err := LoadExternalAgentModels(externalFile)
	if err != nil {
		return nil, err
	}
	return externalPickerModels(external), nil
}

// ListChatAgentModels is the Chat page's picker: external models first, then
// the caller's own running deployments, skipping ids already listed. Only
// deployments whose serving engine offers a chat API are included; custom NER,
// embedding or segmentation services run as inference services but cannot
// answer a chat turn. External models are platform-wide, so every account sees
// them.
func ListChatAgentModels(ownerID int64, externalFile string) ([]AgentModel, error) {
	external, err := LoadExternalAgentModels(externalFile)
	if err != nil {
		return nil, err
	}
	running, err := ListRunningInferenceModels(ownerID)
	if err != nil {
		return nil, err
	}
	models := make([]AgentModel, 0, len(external)+len(running))
	seen := make(map[string]struct{}, len(external)+len(running))
	for _, entry := range externalPickerModels(external) {
		models = append(models, entry)
		seen[entry.ID] = struct{}{}
	}
	for _, entry := range running {
		if !ChatCapableEngine(entry.Engine) {
			continue
		}
		if _, duplicate := seen[entry.ID]; duplicate {
			continue
		}
		models = append(models, entry)
		seen[entry.ID] = struct{}{}
	}
	return models, nil
}

// RuntimeExternalAgentModels is the Science runtime's startup catalog: only
// configured external endpoints, matching the Science picker and submit
// validation.
func RuntimeExternalAgentModels(externalFile, externalPrefix string) ([]RuntimeAgentModel, error) {
	external, err := LoadExternalAgentModels(externalFile)
	if err != nil {
		return nil, err
	}
	return externalRuntimeModels(external, externalPrefix), nil
}

// RuntimeAgentModels is the dsh container's startup catalog: external models
// with their connection settings, then every running deployment. The external
// provider id is carried explicitly so the container does not need to know the
// prefix rule.
func RuntimeAgentModels(externalFile, externalPrefix string) ([]RuntimeAgentModel, error) {
	external, err := LoadExternalAgentModels(externalFile)
	if err != nil {
		return nil, err
	}
	running, err := ListRunningInferenceModels(0)
	if err != nil {
		return nil, err
	}
	models := make([]RuntimeAgentModel, 0, len(external)+len(running))
	seen := make(map[string]struct{}, len(external)+len(running))
	for _, entry := range externalRuntimeModels(external, externalPrefix) {
		models = append(models, entry)
		seen[entry.ID] = struct{}{}
	}
	for _, entry := range running {
		if _, duplicate := seen[entry.ID]; duplicate {
			continue
		}
		models = append(models, RuntimeAgentModel{ID: entry.ID, Name: entry.Name})
		seen[entry.ID] = struct{}{}
	}
	return models, nil
}

func resolveExternalAgentModelRoute(external []ExternalAgentModel, externalPrefix, selectionID string) (AgentModelRoute, bool) {
	for _, entry := range external {
		if entry.ID == selectionID {
			return AgentModelRoute{
				Provider: externalPrefix + entry.ID,
				Model:    entry.UpstreamModel(),
			}, true
		}
	}
	return AgentModelRoute{}, false
}

// ResolveExternalAgentModelRoute maps a Science page selection to the provider
// and model ids dsh-api receives. Unlike Chat it only accepts configured
// external models and never falls back to MedRouter deployments.
func ResolveExternalAgentModelRoute(externalFile, externalPrefix, selectionID string) (AgentModelRoute, bool, error) {
	selectionID = strings.TrimSpace(selectionID)
	if selectionID == "" {
		return AgentModelRoute{}, false, nil
	}
	external, err := LoadExternalAgentModels(externalFile)
	if err != nil {
		return AgentModelRoute{}, false, err
	}
	route, allowed := resolveExternalAgentModelRoute(external, externalPrefix, selectionID)
	return route, allowed, nil
}

// ResolveAgentModelRoute maps a Chat page selection to the provider and model
// ids dsh-api receives. External models are checked first (they shadow a
// deployed service with the same id, matching ListChatAgentModels); everything
// else must be one of the caller's running deployments.
func ResolveAgentModelRoute(ownerID int64, externalFile, externalPrefix, providerPrefix, selectionID string) (AgentModelRoute, bool, error) {
	selectionID = strings.TrimSpace(selectionID)
	if selectionID == "" {
		return AgentModelRoute{}, false, nil
	}
	external, err := LoadExternalAgentModels(externalFile)
	if err != nil {
		return AgentModelRoute{}, false, err
	}
	if route, allowed := resolveExternalAgentModelRoute(external, externalPrefix, selectionID); allowed {
		return route, true, nil
	}
	allowed, err := UserCanUseAgentModel(ownerID, selectionID)
	if err != nil {
		return AgentModelRoute{}, false, err
	}
	if !allowed {
		return AgentModelRoute{}, false, nil
	}
	return AgentModelRoute{Provider: providerPrefix + selectionID, Model: selectionID}, true, nil
}
