package service

import (
	"log"
	"strings"

	"github.com/suanova/medrouter/internal/config"
)

// AssistantLLM is the endpoint the help widget sends its rewrite requests to.
// Source records where it came from so startup can say so in one line:
//
//	explicit — ASSISTANT_BASE_URL + ASSISTANT_MODEL
//	external — the first entry of the 对话 page's external model catalog
//	gateway  — DSH_LLM_BASE_URL with an explicitly named model
//	none     — no model; the widget answers from the knowledge base verbatim
type AssistantLLM struct {
	BaseURL string
	Model   string
	APIKey  string
	Source  string
}

// ResolveAssistantLLM picks the assistant's model endpoint from the
// configuration the 对话 page already uses, so an operator who runs dsh does
// not have to configure a second LLM just for the help widget.
//
// Order matters:
//
//  1. An explicit pair wins, because a deployment may want a cheaper or
//     better-behaved model for one-line help answers than for agent turns.
//  2. The external model catalog is self-contained: each entry carries its own
//     base URL, model id and key, so reusing it needs no extra settings.
//  3. The cluster gateway dsh calls needs a model name, and only an explicit
//     one is accepted. The deployed inference services are per-account working
//     state, so picking "the first running one" would quietly answer everyone
//     with someone else's model — and stop working the moment that workspace
//     is deleted.
func ResolveAssistantLLM(cfg *config.Config) AssistantLLM {
	explicit := AssistantLLM{
		BaseURL: strings.TrimRight(strings.TrimSpace(cfg.AssistantBaseURL), "/"),
		Model:   strings.TrimSpace(cfg.AssistantModel),
		APIKey:  cfg.AssistantAPIKey,
	}
	if explicit.BaseURL != "" && explicit.Model != "" {
		explicit.Source = "explicit"
		return explicit
	}

	if cfg.DshExternalModelsFile != "" {
		entries, err := LoadExternalAgentModels(cfg.DshExternalModelsFile)
		if err != nil {
			log.Printf("assistant: %v", err)
		}
		for _, entry := range entries {
			baseURL := strings.TrimRight(strings.TrimSpace(entry.BaseURL), "/")
			if baseURL == "" {
				continue
			}
			return AssistantLLM{
				BaseURL: baseURL,
				Model:   entry.UpstreamModel(),
				APIKey:  entry.APIKey,
				Source:  "external",
			}
		}
	}

	if gateway := strings.TrimRight(strings.TrimSpace(cfg.DshLLMBaseURL), "/"); gateway != "" {
		if model := strings.TrimSpace(cfg.AssistantModel); model != "" {
			return AssistantLLM{
				BaseURL: gateway,
				Model:   model,
				APIKey:  cfg.AssistantAPIKey,
				Source:  "gateway",
			}
		}
		log.Printf("assistant: DSH_LLM_BASE_URL is set but ASSISTANT_MODEL is empty; answering from the knowledge base only")
	}

	return AssistantLLM{Source: "none"}
}
