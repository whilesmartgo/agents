package openai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/whilesmartgo/agents"
)

func TestEngineComplete(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("missing bearer token, got %q", r.Header.Get("Authorization"))
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"model":"m","choices":[{"message":{"content":"hi",`+
			`"tool_calls":[{"id":"c1","function":{"name":"echo","arguments":"{}"}}]}}]}`)
	}))
	defer srv.Close()

	eng := New(srv.URL, "m", WithAPIKey("k"))
	resp, err := eng.Complete(context.Background(), agents.Request{
		Messages: []agents.Message{{Role: "user", Content: "hi"}},
		Tools:    []agents.ToolSchema{{Name: "echo", Description: "e", Parameters: map[string]any{"type": "object"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "hi" || len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Name != "echo" {
		t.Errorf("unexpected response: %+v", resp)
	}
	if tools, _ := gotBody["tools"].([]any); len(tools) != 1 {
		t.Errorf("tools should be sent in wire format, got %v", gotBody["tools"])
	}
}

func TestMessageMetaNotSentToProvider(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"model":"m","choices":[{"message":{"content":"ok"}}]}`)
	}))
	defer srv.Close()

	eng := New(srv.URL, "m", WithAPIKey("k"))
	_, err := eng.Complete(context.Background(), agents.Request{
		Messages: []agents.Message{{Role: "user", Content: "hi", Meta: map[string]any{"hidden": true}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	msgs, _ := gotBody["messages"].([]any)
	if len(msgs) != 1 {
		t.Fatalf("expected one message in the wire body, got %v", gotBody["messages"])
	}
	if _, leaked := msgs[0].(map[string]any)["meta"]; leaked {
		t.Error("host-owned Meta must not be sent to the provider")
	}
}

func TestEngineSurfacesAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"message":"bad key"}}`)
	}))
	defer srv.Close()

	_, err := New(srv.URL, "m").Complete(context.Background(), agents.Request{})
	if err == nil || !strings.Contains(err.Error(), "bad key") {
		t.Errorf("error should surface the provider message, got %v", err)
	}
}
