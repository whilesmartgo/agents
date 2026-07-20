package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

const defaultMaxSteps = 8

const defaultStepLimitMessage = "Stopped after reaching the tool-step limit without a final answer."

// Harness is a named agent: a system prompt, a model, a tool set, and a cap on
// how many tool rounds a single turn may take before it must answer.
type Harness struct {
	Name         string
	SystemPrompt string
	Model        string
	MaxSteps     int
	Tools        *Registry

	// StepLimitMessage, when set, replaces the default assistant message a turn
	// returns after it exhausts MaxSteps without a final answer.
	StepLimitMessage string
}

// Conversation is the running transcript. Persist it however you like; it is
// just a slice of Messages.
type Conversation struct {
	Messages []Message
}

// NewConversation starts a conversation, seeding the system prompt when set.
func NewConversation(systemPrompt string) *Conversation {
	c := &Conversation{}
	if systemPrompt != "" {
		c.Messages = append(c.Messages, Message{Role: RoleSystem, Content: systemPrompt})
	}
	return c
}

// pendingToolCalls returns the tool calls of a trailing assistant message that
// have not been run yet (the state left after Approve withholds approval).
func (c *Conversation) pendingToolCalls() []ToolCall {
	if len(c.Messages) == 0 {
		return nil
	}
	last := c.Messages[len(c.Messages)-1]
	if last.Role == RoleAssistant && len(last.ToolCalls) > 0 {
		return last.ToolCalls
	}
	return nil
}

// ErrAwaitingApproval is returned by Turn when the Approve hook withheld
// approval for the model's requested tools. The pending calls are recorded as
// the last assistant turn; call Resume once the host has approval.
var ErrAwaitingApproval = errors.New("agents: awaiting tool approval")

// Runner drives a Harness against an Engine.
type Runner struct {
	Engine  Engine
	Harness Harness

	// Authorize, when set, runs before a Mutates tool. A non-nil error stops
	// that one tool; its text becomes the tool result the model sees, so the
	// model can adapt rather than the whole run failing.
	Authorize func(ctx context.Context, tool Tool, call ToolCall) error

	// Approve, when set, runs when the model requests tools. Returning false
	// pauses the turn (human-in-the-loop): Turn returns ErrAwaitingApproval and
	// the pending calls are the last assistant turn. When nil, tools run
	// automatically.
	Approve func(ctx context.Context, calls []ToolCall) (bool, error)
}

// Turn appends a user message and advances until the model gives a final answer
// or the step budget runs out, returning the final content.
func (r Runner) Turn(ctx context.Context, conv *Conversation, userMessage string) (string, error) {
	conv.Messages = append(conv.Messages, Message{Role: RoleUser, Content: userMessage})
	return r.Advance(ctx, conv)
}

// Resume runs the tools of a turn paused by Approve, then advances. It errors if
// nothing is pending.
//
// decisions maps a pending call's ID to whether the operator approved it. When
// decisions is non-nil, a call runs only if its ID maps to true; every other
// pending call is declined and its result records the refusal, so the model
// continues without it. A nil map approves every pending call.
func (r Runner) Resume(ctx context.Context, conv *Conversation, decisions map[string]bool) (string, error) {
	calls := conv.pendingToolCalls()
	if len(calls) == 0 {
		return "", errors.New("agents: no pending tool calls to resume")
	}
	r.runToolCalls(ctx, conv, calls, decisions)
	return r.Advance(ctx, conv)
}

// Advance drives the tool loop from the conversation's current state, without
// adding a user message: it calls the model, runs any requested tools (or pauses
// via Approve), and repeats until a final answer or the step budget runs out. A
// host that records its own richer user turn appends it, then calls Advance.
func (r Runner) Advance(ctx context.Context, conv *Conversation) (string, error) {
	maxSteps := r.Harness.MaxSteps
	if maxSteps <= 0 {
		maxSteps = defaultMaxSteps
	}
	var schemas []ToolSchema
	if r.Harness.Tools != nil {
		schemas = r.Harness.Tools.Schemas()
	}

	for step := 0; step < maxSteps; step++ {
		resp, err := r.Engine.Complete(ctx, Request{
			Model:    r.Harness.Model,
			Messages: conv.Messages,
			Tools:    schemas,
		})
		if err != nil {
			return "", err
		}

		if len(resp.ToolCalls) == 0 {
			conv.Messages = append(conv.Messages, Message{Role: RoleAssistant, Content: resp.Content})
			return resp.Content, nil
		}

		conv.Messages = append(conv.Messages, Message{
			Role:      RoleAssistant,
			Content:   resp.Content,
			ToolCalls: resp.ToolCalls,
		})

		if r.Approve != nil {
			ok, err := r.Approve(ctx, resp.ToolCalls)
			if err != nil {
				return "", err
			}
			if !ok {
				return "", ErrAwaitingApproval
			}
		}

		r.runToolCalls(ctx, conv, resp.ToolCalls, nil)
	}

	exhausted := r.Harness.StepLimitMessage
	if exhausted == "" {
		exhausted = defaultStepLimitMessage
	}
	conv.Messages = append(conv.Messages, Message{Role: RoleAssistant, Content: exhausted})
	return exhausted, nil
}

const declinedResult = "The operator declined to run this tool."

// runToolCalls appends a tool result for each call. When decisions is non-nil, a
// call runs only if approved; the rest record the decline so the model can
// continue without them. A nil map runs every call.
func (r Runner) runToolCalls(ctx context.Context, conv *Conversation, calls []ToolCall, decisions map[string]bool) {
	for _, call := range calls {
		content := declinedResult
		if decisions == nil || decisions[call.ID] {
			content = r.runOne(ctx, call)
		}
		conv.Messages = append(conv.Messages, Message{
			Role:       RoleTool,
			ToolCallID: call.ID,
			Name:       call.Name,
			Content:    content,
		})
	}
}

func (r Runner) runOne(ctx context.Context, call ToolCall) string {
	if r.Harness.Tools == nil {
		return "error: no tools are registered"
	}
	tool, ok := r.Harness.Tools.Get(call.Name)
	if !ok {
		return fmt.Sprintf("error: unknown tool %q", call.Name)
	}
	if tool.Mutates && r.Authorize != nil {
		if err := r.Authorize(ctx, tool, call); err != nil {
			return "error: " + err.Error()
		}
	}
	out, err := tool.Handler(ctx, json.RawMessage(call.Arguments))
	if err != nil {
		return "error: " + err.Error()
	}
	return out
}
