package agents

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

// scriptedEngine returns a queued response per Complete call, so a test can
// drive a multi-step tool loop deterministically.
type scriptedEngine struct {
	responses []Response
	calls     int
	lastReq   Request
}

func (e *scriptedEngine) Complete(_ context.Context, req Request) (*Response, error) {
	e.lastReq = req
	if e.calls >= len(e.responses) {
		return &Response{Content: "done"}, nil
	}
	r := e.responses[e.calls]
	e.calls++
	return &r, nil
}

func echoTool() Tool {
	return Tool{
		Name:        "echo",
		Description: "echo the text back",
		Parameters:  map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}},
		Handler: func(_ context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Text string `json:"text"`
			}
			_ = json.Unmarshal(args, &in)
			return "echo:" + in.Text, nil
		},
	}
}

func TestRunnerAutoRunsToolLoop(t *testing.T) {
	eng := &scriptedEngine{responses: []Response{
		{ToolCalls: []ToolCall{{ID: "c1", Name: "echo", Arguments: `{"text":"hi"}`}}},
		{Content: "final answer"},
	}}
	r := Runner{Engine: eng, Harness: Harness{Model: "m", Tools: NewRegistry(echoTool())}}
	conv := NewConversation("sys")

	out, err := r.Turn(context.Background(), conv, "say hi")
	if err != nil {
		t.Fatal(err)
	}
	if out != "final answer" {
		t.Fatalf("final content = %q", out)
	}
	// system, user, assistant(tool call), tool(result), assistant(final)
	if len(conv.Messages) != 5 {
		t.Fatalf("expected 5 messages, got %d: %+v", len(conv.Messages), conv.Messages)
	}
	if conv.Messages[3].Role != RoleTool || conv.Messages[3].Content != "echo:hi" {
		t.Errorf("tool result not recorded: %+v", conv.Messages[3])
	}
	if len(eng.lastReq.Tools) != 1 || eng.lastReq.Tools[0].Name != "echo" {
		t.Errorf("tool schema not advertised to the engine: %+v", eng.lastReq.Tools)
	}
}

func TestRunnerAuthorizeBlocksMutatingTool(t *testing.T) {
	eng := &scriptedEngine{responses: []Response{
		{ToolCalls: []ToolCall{{ID: "c1", Name: "danger", Arguments: "{}"}}},
		{Content: "ok"},
	}}
	ran := false
	danger := Tool{Name: "danger", Mutates: true, Handler: func(context.Context, json.RawMessage) (string, error) {
		ran = true
		return "ran", nil
	}}
	r := Runner{
		Engine:    eng,
		Harness:   Harness{Tools: NewRegistry(danger)},
		Authorize: func(context.Context, Tool, ToolCall) error { return errors.New("not allowed") },
	}
	conv := NewConversation("")

	if _, err := r.Turn(context.Background(), conv, "do it"); err != nil {
		t.Fatal(err)
	}
	if ran {
		t.Error("a blocked mutating tool must not run")
	}
	toolMsg := conv.Messages[2] // user, assistant(call), tool
	if toolMsg.Role != RoleTool || toolMsg.Content != "error: not allowed" {
		t.Errorf("authorize error should be the tool result, got %+v", toolMsg)
	}
}

func TestRunnerApprovePausesAndResumes(t *testing.T) {
	eng := &scriptedEngine{responses: []Response{
		{ToolCalls: []ToolCall{{ID: "c1", Name: "echo", Arguments: `{"text":"x"}`}}},
		{Content: "after tools"},
	}}
	approved := false
	r := Runner{
		Engine:  eng,
		Harness: Harness{Tools: NewRegistry(echoTool())},
		Approve: func(context.Context, []ToolCall) (bool, error) { return approved, nil },
	}
	conv := NewConversation("")

	_, err := r.Turn(context.Background(), conv, "go")
	if !errors.Is(err, ErrAwaitingApproval) {
		t.Fatalf("expected ErrAwaitingApproval, got %v", err)
	}
	if len(conv.pendingToolCalls()) != 1 {
		t.Fatalf("expected one pending tool call")
	}

	approved = true
	out, err := r.Resume(context.Background(), conv, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out != "after tools" {
		t.Fatalf("resume content = %q", out)
	}
}

func TestResumeDeclinesUnapprovedCalls(t *testing.T) {
	eng := &scriptedEngine{responses: []Response{
		{ToolCalls: []ToolCall{
			{ID: "yes", Name: "echo", Arguments: `{"text":"ran"}`},
			{ID: "no", Name: "echo", Arguments: `{"text":"blocked"}`},
		}},
		{Content: "done"},
	}}
	r := Runner{
		Engine:  eng,
		Harness: Harness{Tools: NewRegistry(echoTool())},
		Approve: func(context.Context, []ToolCall) (bool, error) { return false, nil },
	}
	conv := NewConversation("")

	if _, err := r.Turn(context.Background(), conv, "go"); !errors.Is(err, ErrAwaitingApproval) {
		t.Fatalf("expected ErrAwaitingApproval, got %v", err)
	}

	if _, err := r.Resume(context.Background(), conv, map[string]bool{"yes": true}); err != nil {
		t.Fatal(err)
	}

	var results []Message
	for _, m := range conv.Messages {
		if m.Role == RoleTool {
			results = append(results, m)
		}
	}
	if len(results) != 2 {
		t.Fatalf("expected two tool results, got %d", len(results))
	}
	byID := map[string]string{results[0].ToolCallID: results[0].Content, results[1].ToolCallID: results[1].Content}
	if byID["yes"] != "echo:ran" {
		t.Errorf("approved call should have run, got %q", byID["yes"])
	}
	if byID["no"] != declinedResult {
		t.Errorf("unapproved call should be declined, got %q", byID["no"])
	}
}

func TestRunnerStopsAtStepLimit(t *testing.T) {
	loopForever := Response{ToolCalls: []ToolCall{{ID: "c", Name: "echo", Arguments: `{"text":"x"}`}}}
	eng := &scriptedEngine{responses: []Response{loopForever, loopForever, loopForever}}
	r := Runner{Engine: eng, Harness: Harness{MaxSteps: 2, Tools: NewRegistry(echoTool())}}
	conv := NewConversation("")

	out, err := r.Turn(context.Background(), conv, "loop")
	if err != nil {
		t.Fatal(err)
	}
	if out == "" {
		t.Fatal("expected a stop message at the step limit")
	}
	if eng.calls != 2 {
		t.Errorf("engine should be called exactly MaxSteps times, got %d", eng.calls)
	}
}

func TestRunnerStepLimitMessageOverride(t *testing.T) {
	loopForever := Response{ToolCalls: []ToolCall{{ID: "c", Name: "echo", Arguments: `{"text":"x"}`}}}
	eng := &scriptedEngine{responses: []Response{loopForever, loopForever}}
	r := Runner{Engine: eng, Harness: Harness{MaxSteps: 1, Tools: NewRegistry(echoTool()), StepLimitMessage: "gave up"}}
	conv := NewConversation("")

	out, err := r.Turn(context.Background(), conv, "loop")
	if err != nil {
		t.Fatal(err)
	}
	if out != "gave up" {
		t.Errorf("step-limit message = %q, want the override", out)
	}
}

func TestAdvanceContinuesWithoutAddingUserMessage(t *testing.T) {
	eng := &scriptedEngine{responses: []Response{{Content: "answer"}}}
	r := Runner{Engine: eng, Harness: Harness{Tools: NewRegistry(echoTool())}}
	// The host recorded its own user turn already.
	conv := &Conversation{Messages: []Message{{Role: RoleUser, Content: "asked"}}}

	out, err := r.Advance(context.Background(), conv)
	if err != nil {
		t.Fatal(err)
	}
	if out != "answer" {
		t.Errorf("advance content = %q", out)
	}
	users := 0
	for _, m := range conv.Messages {
		if m.Role == RoleUser {
			users++
		}
	}
	if users != 1 {
		t.Errorf("Advance must not add a user message, found %d", users)
	}
}

func TestRunnerUnknownTool(t *testing.T) {
	eng := &scriptedEngine{responses: []Response{
		{ToolCalls: []ToolCall{{ID: "c1", Name: "nope", Arguments: "{}"}}},
		{Content: "done"},
	}}
	r := Runner{Engine: eng, Harness: Harness{Tools: NewRegistry(echoTool())}}
	conv := NewConversation("")

	if _, err := r.Turn(context.Background(), conv, "x"); err != nil {
		t.Fatal(err)
	}
	if got := conv.Messages[2].Content; got != `error: unknown tool "nope"` {
		t.Errorf("unknown tool result = %q", got)
	}
}
