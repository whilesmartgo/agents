package agents

import "testing"

func TestRegistryOrderAndSchemas(t *testing.T) {
	r := NewRegistry(
		Tool{Name: "b"},
		Tool{Name: "a", Description: "d", Parameters: map[string]any{"type": "object"}},
	)

	schemas := r.Schemas()
	if len(schemas) != 2 || schemas[0].Name != "b" || schemas[1].Name != "a" {
		t.Fatalf("registration order should be preserved, got %+v", schemas)
	}
	// A tool with no Parameters advertises an empty object schema.
	if schemas[0].Parameters["type"] != "object" {
		t.Errorf("nil parameters should default to an object schema, got %+v", schemas[0].Parameters)
	}
	if _, ok := r.Get("a"); !ok {
		t.Error("Get should find a registered tool")
	}
	if _, ok := r.Get("missing"); ok {
		t.Error("Get should not find an unregistered tool")
	}

	// Re-registering a name replaces it without adding a second slot.
	r.Register(Tool{Name: "a", Description: "updated"})
	if len(r.Schemas()) != 2 {
		t.Errorf("re-registering a name should not grow the registry, got %d", len(r.Schemas()))
	}
}
