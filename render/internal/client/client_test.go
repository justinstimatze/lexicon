package client

import (
	"encoding/json"
	"testing"
)

func params(t *testing.T, req MessageRequest) map[string]any {
	t.Helper()
	raw, err := json.Marshal(buildParams(req))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return out
}

func TestModelsAreCurrent(t *testing.T) {
	if Model != "claude-sonnet-5-5" || LensModel != "claude-haiku-5-5" {
		t.Errorf("Model=%q LensModel=%q, want claude-sonnet-5-5 and claude-haiku-5-5", Model, LensModel)
	}
}

// The 5.5 models run adaptive thinking when the field is absent, which
// spends the lens call's 600-token budget and adds latency to the hook.
func TestThinkingIsTurnedDown(t *testing.T) {
	cases := map[string]string{
		"":                  "between_tools", // defaults to Model
		"claude-sonnet-5-5": "between_tools",
		"claude-haiku-5-5":  "disabled",
	}
	for model, want := range cases {
		req := params(t, MessageRequest{System: "s", UserText: "u", Model: model})
		th, _ := req["thinking"].(map[string]any)
		if th["type"] != want {
			t.Errorf("model %q: thinking = %v, want type %q", model, req["thinking"], want)
		}
	}
}

func TestOlderModelGetsNoThinkingField(t *testing.T) {
	req := params(t, MessageRequest{System: "s", UserText: "u", Model: "claude-sonnet-4-6"})
	if _, has := req["thinking"]; has {
		t.Errorf("thinking = %v, want the field absent", req["thinking"])
	}
}
