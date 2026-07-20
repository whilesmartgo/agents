package agents

import (
	"encoding/json"
	"testing"
)

func TestMessageMetaRoundTrips(t *testing.T) {
	msg := Message{Role: RoleUser, Content: "sent to the model", Meta: map[string]any{
		"display": "shown to the user",
		"hidden":  true,
	}}

	raw, err := json.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	var back Message
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back.Meta["display"] != "shown to the user" || back.Meta["hidden"] != true {
		t.Errorf("Meta did not survive a persistence round-trip: %+v", back.Meta)
	}
}

func TestMessageMetaOmittedWhenEmpty(t *testing.T) {
	raw, err := json.Marshal(Message{Role: RoleUser, Content: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	if got := string(raw); contains(got, "meta") {
		t.Errorf("an empty Meta should be omitted from JSON, got %s", got)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
