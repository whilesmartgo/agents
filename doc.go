// Package agents is a small, provider-agnostic foundation for building AI
// tool-calling agents in Go.
//
// It has four parts:
//
//   - Engine: the boundary to a language model. Complete takes a Request (the
//     transcript plus the tools the model may call) and returns the model's
//     reply, which is either final content or a set of tool calls. An
//     OpenAI-compatible implementation lives in engine/openai.
//   - Tool: a function the model may call, described by a JSON Schema. A tool
//     marked Mutates changes state, so the host can gate it.
//   - Harness: a named agent, being a system prompt, a model, a Registry of
//     tools, and a cap on tool rounds per turn.
//   - Runner: drives a Harness against an Engine, running the tool loop until
//     the model returns a final answer, with optional hooks to authorize a
//     mutating tool and to pause for human approval before tools run.
//
// The library carries no web framework, auth system, or storage. The host
// supplies authorization through Runner.Authorize and persists a Conversation
// however it likes; a Conversation is just a slice of Messages.
package agents
