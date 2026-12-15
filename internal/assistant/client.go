package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Turn is one earlier exchange message handed back to the model.
type Turn struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Completer rewrites retrieved knowledge into an answer. It is an interface so
// the service can run without a model at all (a fresh deployment) and so tests
// can inject a fake.
type Completer interface {
	Complete(ctx context.Context, system string, history []Turn, question string) (string, error)
}

// OpenAIOptions configures the OpenAI-compatible chat completions client.
type OpenAIOptions struct {
	// BaseURL is the API root, for example https://api.deepseek.com/v1. A full
	// .../chat/completions URL is also accepted as-is.
	BaseURL string
	APIKey  string
	Model   string
	Timeout time.Duration
	// MaxTokens caps one answer. The assistant answers in a few sentences, so
	// a small ceiling keeps a runaway model from producing an essay.
	MaxTokens int
}

type openAICompleter struct {
	endpoint  string
	apiKey    string
	model     string
	maxTokens int
	client    *http.Client
}

// NewOpenAICompleter builds a client for any OpenAI-compatible chat endpoint.
// A missing base URL or model is a programming error: the service decides
// whether to construct one at all.
func NewOpenAICompleter(opts OpenAIOptions) (Completer, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	model := strings.TrimSpace(opts.Model)
	if baseURL == "" || model == "" {
		return nil, fmt.Errorf("assistant: base url and model are required")
	}
	endpoint := baseURL
	if !strings.HasSuffix(endpoint, "/chat/completions") {
		endpoint += "/chat/completions"
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	maxTokens := opts.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 700
	}
	return &openAICompleter{
		endpoint:  endpoint,
		apiKey:    strings.TrimSpace(opts.APIKey),
		model:     model,
		maxTokens: maxTokens,
		client:    &http.Client{Timeout: timeout},
	}, nil
}

type openAIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIRequest struct {
	Model       string          `json:"model"`
	Messages    []openAIMessage `json:"messages"`
	MaxTokens   int             `json:"max_tokens,omitempty"`
	Temperature float64         `json:"temperature,omitempty"`
}

type openAIResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
}

// Complete sends one non-streaming completion. The answer is a few sentences,
// so streaming would add protocol surface without improving the experience.
func (c *openAICompleter) Complete(ctx context.Context, system string, history []Turn, question string) (string, error) {
	messages := make([]openAIMessage, 0, len(history)+2)
	if strings.TrimSpace(system) != "" {
		messages = append(messages, openAIMessage{Role: "system", Content: system})
	}
	for _, turn := range history {
		role := strings.ToLower(strings.TrimSpace(turn.Role))
		if role != "user" && role != "assistant" {
			continue
		}
		content := strings.TrimSpace(turn.Content)
		if content == "" {
			continue
		}
		messages = append(messages, openAIMessage{Role: role, Content: content})
	}
	messages = append(messages, openAIMessage{Role: "user", Content: question})

	payload, err := json.Marshal(openAIRequest{
		Model:       c.model,
		Messages:    messages,
		MaxTokens:   c.maxTokens,
		Temperature: 0.2,
	})
	if err != nil {
		return "", fmt.Errorf("assistant: encode request: %w", err)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("assistant: build request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		request.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	response, err := c.client.Do(request)
	if err != nil {
		return "", fmt.Errorf("assistant: call model: %w", err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("assistant: read model response: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", fmt.Errorf("assistant: model returned %d: %s", response.StatusCode, truncate(string(body), 300))
	}

	var result openAIResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("assistant: decode model response: %w", err)
	}
	if result.Error != nil && strings.TrimSpace(result.Error.Message) != "" {
		return "", fmt.Errorf("assistant: model error: %s", result.Error.Message)
	}
	if len(result.Choices) == 0 {
		return "", fmt.Errorf("assistant: model returned no choices")
	}
	return strings.TrimSpace(result.Choices[0].Message.Content), nil
}

func truncate(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}