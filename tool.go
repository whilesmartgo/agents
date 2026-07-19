package agents

import (
	"context"
	"encoding/json"
)

// Tool is a function the model may call. Handler runs it and returns the result
// text that is fed back to the model. Parameters is a JSON Schema for the
// arguments. Mutates marks a state-changing tool, which the host can gate
// through Runner.Authorize.
type Tool struct {
	Name        string
	Description string
	Parameters  map[string]any
	Mutates     bool
	Handler     func(ctx context.Context, args json.RawMessage) (string, error)
}

func (t Tool) schema() ToolSchema {
	params := t.Parameters
	if params == nil {
		// An object with no properties is a valid "takes no arguments" schema,
		// which providers accept where a bare nil may not.
		params = map[string]any{"type": "object", "properties": map[string]any{}}
	}
	return ToolSchema{Name: t.Name, Description: t.Description, Parameters: params}
}

// Registry is the ordered set of tools available to a harness, keyed by name.
// It is not safe for concurrent modification; build it once, then use it.
type Registry struct {
	byName map[string]Tool
	order  []string
}

// NewRegistry builds a registry from the given tools.
func NewRegistry(tools ...Tool) *Registry {
	r := &Registry{byName: make(map[string]Tool, len(tools))}
	for _, t := range tools {
		r.Register(t)
	}
	return r
}

// Register adds or replaces a tool. Insertion order is preserved for the schema
// list the model sees.
func (r *Registry) Register(t Tool) {
	if _, exists := r.byName[t.Name]; !exists {
		r.order = append(r.order, t.Name)
	}
	r.byName[t.Name] = t
}

// Get returns a tool by name.
func (r *Registry) Get(name string) (Tool, bool) {
	t, ok := r.byName[name]
	return t, ok
}

// Schemas returns every tool as advertised to the model, in registration order.
func (r *Registry) Schemas() []ToolSchema {
	out := make([]ToolSchema, 0, len(r.order))
	for _, name := range r.order {
		out = append(out, r.byName[name].schema())
	}
	return out
}
