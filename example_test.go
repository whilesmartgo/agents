package agents

import (
	"context"
	"fmt"
)

// ExampleRunner_Turn drives a tool loop against a fake engine: the model asks
// for a tool, the runner runs it, and the model gives a final answer.
func ExampleRunner_Turn() {
	eng := &scriptedEngine{responses: []Response{
		{ToolCalls: []ToolCall{{ID: "c1", Name: "echo", Arguments: `{"text":"world"}`}}},
		{Content: "The tool said echo:world"},
	}}
	runner := Runner{Engine: eng, Harness: Harness{Model: "demo", Tools: NewRegistry(echoTool())}}

	conv := NewConversation("You are a demo.")
	answer, err := runner.Turn(context.Background(), conv, "echo world")
	if err != nil {
		panic(err)
	}
	fmt.Println(answer)
	// Output: The tool said echo:world
}
