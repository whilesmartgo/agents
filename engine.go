package agents

import "context"

// Message roles in a transcript.
const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleTool      = "tool"
)

// Message is one turn in the transcript. An assistant message may carry
// ToolCalls; a tool message carries the result of one call, keyed by
// ToolCallID.
type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Name       string     `json:"name,omitempty"`

	// Meta is host-owned metadata, ignored by the engine and never sent to the
	// model. It round-trips through JSON so a host can persist the transcript as
	// []Message and keep its own per-message state (presentation flags, a UI
	// label, an author id) without a parallel message type.
	Meta map[string]any `json:"meta,omitempty"`
}

// ToolCall is one tool invocation the model requested. Arguments is a JSON
// object string, as produced by the model.
type ToolCall struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// ToolSchema advertises a tool to the model. Parameters is a JSON Schema object
// describing the tool's arguments.
type ToolSchema struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// Usage reports token counts when the engine provides them.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
}

// Request is one call to the model.
type Request struct {
	Model       string
	Messages    []Message
	Tools       []ToolSchema
	MaxTokens   int
	Temperature float64
}

// Response is the model's reply. When ToolCalls is non-empty the model wants
// those run before it continues; otherwise Content is the final answer.
type Response struct {
	Model     string
	Content   string
	ToolCalls []ToolCall
	Usage     Usage
}

// Engine is the model-agnostic boundary. Implementations translate a Request to
// a provider's wire format and back. See engine/openai for one.
type Engine interface {
	Complete(ctx context.Context, req Request) (*Response, error)
}
