# agents

A small, provider-agnostic foundation for building AI tool-calling agents in Go.
It gives you an engine boundary, tools described by JSON Schema, a named agent
(a harness), and a runner that drives the tool loop, with hooks to authorize a
state-changing tool and to pause for human approval before tools run.

It carries no web framework, auth system, or storage. The host supplies
authorization and persists the transcript however it likes.

## Install

```sh
go get github.com/whilesmartgo/agents
```

## Quickstart

```go
package main

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/whilesmartgo/agents"
	"github.com/whilesmartgo/agents/engine/openai"
)

func main() {
	tools := agents.NewRegistry(agents.Tool{
		Name:        "get_time",
		Description: "Return the current time in a timezone.",
		Parameters: map[string]any{
			"type":       "object",
			"properties": map[string]any{"tz": map[string]any{"type": "string"}},
			"required":   []string{"tz"},
		},
		Handler: func(_ context.Context, args json.RawMessage) (string, error) {
			var in struct{ TZ string `json:"tz"` }
			_ = json.Unmarshal(args, &in)
			return "12:00 in " + in.TZ, nil
		},
	})

	runner := agents.Runner{
		// Works with OpenAI, Azure OpenAI, Ollama, vLLM, LM Studio, and most gateways.
		Engine: openai.New("https://api.openai.com/v1", "gpt-4o-mini", openai.WithAPIKey("sk-...")),
		Harness: agents.Harness{
			Name:         "assistant",
			SystemPrompt: "You are a helpful assistant.",
			Model:        "gpt-4o-mini",
			MaxSteps:     5,
			Tools:        tools,
		},
	}

	conv := agents.NewConversation(runner.Harness.SystemPrompt)
	answer, err := runner.Turn(context.Background(), conv, "What time is it in UTC?")
	if err != nil {
		panic(err)
	}
	fmt.Println(answer)
}
```

## Authorization and human-in-the-loop

A tool marked `Mutates` changes state. Set `Runner.Authorize` to gate it; a
non-nil error stops that one tool and its text is returned to the model as the
tool result, so the model can adapt rather than the run failing.

```go
runner.Authorize = func(ctx context.Context, tool agents.Tool, call agents.ToolCall) error {
	if !userMayRun(ctx, tool.Name) {
		return fmt.Errorf("you do not have permission to run %q", tool.Name)
	}
	return nil
}
```

Set `Runner.Approve` to pause before any tools run. Returning `false` makes
`Turn` return `agents.ErrAwaitingApproval` with the pending calls recorded as
the last assistant turn; call `Resume` once the operator has decided.

`Resume` takes a per-call decision map (call ID to approved). A call runs only
if approved; the rest are declined and the model continues without them. Pass
`nil` to approve every pending call.

```go
runner.Approve = func(ctx context.Context, calls []agents.ToolCall) (bool, error) {
	return askOperator(calls) // block for a decision, or return false to defer
}

answer, err := runner.Turn(ctx, conv, "restart the database")
if errors.Is(err, agents.ErrAwaitingApproval) {
	// show conv's pending tool calls, collect a decision per call, then:
	answer, err = runner.Resume(ctx, conv, map[string]bool{"call_1": true})
}
```

## Status

v0. The core (engine, tools, harness, runner) and an OpenAI-compatible engine
are here. A durable, owner-scoped action ledger is planned as a separate module.

## License

MIT.
