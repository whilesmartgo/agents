// Package openai is an Engine that speaks the OpenAI chat-completions wire
// format, which OpenAI, Azure OpenAI, Ollama, vLLM, LM Studio, and most
// gateways accept.
package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/whilesmartgo/agents"
)

const (
	defaultTimeout   = 60 * time.Second
	maxResponseBytes = 4 << 20
)

// Engine is an OpenAI-compatible chat-completions engine.
type Engine struct {
	baseURL string
	apiKey  string
	model   string
	client  *http.Client
}

// Option configures an Engine.
type Option func(*Engine)

// WithAPIKey sets the bearer token. Local servers (Ollama, LM Studio) run
// keyless, so it may be empty.
func WithAPIKey(key string) Option { return func(e *Engine) { e.apiKey = key } }

// WithHTTPClient replaces the default client (for a custom timeout or transport).
func WithHTTPClient(c *http.Client) Option { return func(e *Engine) { e.client = c } }

// New builds an engine for baseURL (e.g. "https://api.openai.com/v1") using
// model as the default when a Request does not name one.
func New(baseURL, model string, opts ...Option) *Engine {
	e := &Engine{
		baseURL: strings.TrimRight(baseURL, "/"),
		model:   model,
		client:  &http.Client{Timeout: defaultTimeout},
	}
	for _, opt := range opts {
		opt(e)
	}
	return e
}

// Complete implements agents.Engine.
func (e *Engine) Complete(ctx context.Context, req agents.Request) (*agents.Response, error) {
	model := req.Model
	if model == "" {
		model = e.model
	}
	payload := map[string]any{
		"model":    model,
		"messages": wireMessages(req.Messages),
	}
	if len(req.Tools) > 0 {
		payload["tools"] = wireTools(req.Tools)
	}
	if req.MaxTokens > 0 {
		payload["max_tokens"] = req.MaxTokens
	}
	if req.Temperature > 0 {
		payload["temperature"] = req.Temperature
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, e.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if e.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+e.apiKey)
	}

	resp, err := e.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("engine request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("engine response read failed: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("engine returned %d: %s", resp.StatusCode, errorMessage(raw))
	}

	var parsed struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content   string `json:"content"`
				ToolCalls []struct {
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
		Usage agents.Usage `json:"usage"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("engine returned invalid JSON: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return nil, fmt.Errorf("engine returned no choices")
	}

	respModel := parsed.Model
	if respModel == "" {
		respModel = model
	}
	choice := parsed.Choices[0].Message
	var toolCalls []agents.ToolCall
	for _, tc := range choice.ToolCalls {
		toolCalls = append(toolCalls, agents.ToolCall{ID: tc.ID, Name: tc.Function.Name, Arguments: tc.Function.Arguments})
	}
	return &agents.Response{
		Model:     respModel,
		Content:   choice.Content,
		ToolCalls: toolCalls,
		Usage:     parsed.Usage,
	}, nil
}

func errorMessage(raw []byte) string {
	var apiErr struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &apiErr) == nil && apiErr.Error.Message != "" {
		return apiErr.Error.Message
	}
	return strings.TrimSpace(string(raw))
}

// wireMessages converts transcript messages to the OpenAI chat format, where an
// assistant's tool calls and a tool's result are shaped differently than the
// library's flat Message.
func wireMessages(messages []agents.Message) []map[string]any {
	out := make([]map[string]any, 0, len(messages))
	for _, m := range messages {
		wm := map[string]any{"role": m.Role, "content": m.Content}
		if len(m.ToolCalls) > 0 {
			calls := make([]map[string]any, 0, len(m.ToolCalls))
			for _, tc := range m.ToolCalls {
				calls = append(calls, map[string]any{
					"id":   tc.ID,
					"type": "function",
					"function": map[string]any{
						"name":      tc.Name,
						"arguments": tc.Arguments,
					},
				})
			}
			wm["tool_calls"] = calls
		}
		if m.ToolCallID != "" {
			wm["tool_call_id"] = m.ToolCallID
		}
		if m.Name != "" {
			wm["name"] = m.Name
		}
		out = append(out, wm)
	}
	return out
}

func wireTools(tools []agents.ToolSchema) []map[string]any {
	out := make([]map[string]any, 0, len(tools))
	for _, t := range tools {
		out = append(out, map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        t.Name,
				"description": t.Description,
				"parameters":  t.Parameters,
			},
		})
	}
	return out
}
