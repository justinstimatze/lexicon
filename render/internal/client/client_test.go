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
	if Model != "claude-sonnet-5-6" || LensModel != "claude-haiku-5-5" {
		t.Errorf("Model=%q LensModel=%q, want claude-sonnet-5-6 and claude-haiku-5-5", Model, LensModel)
	}
}

// The 5.5 models run adaptive thinking when the field is absent, which
// spends the lens call's 600-token budget and adds latency to the hook.
func TestThinkingIsTurnedDown(t *testing.T) {
	cases := map[string]string{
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

// Sonnet 5.6 returns a 400 for "disabled" and "between_tools".
func TestSonnet56RunsAtLowEffort(t *testing.T) {
	for _, model := range []string{"", "claude-sonnet-5-6"} { // "" defaults to Model
		req := params(t, MessageRequest{System: "s", UserText: "u", Model: model, MaxTokens: 600})
		if _, has := req["thinking"]; has {
			t.Errorf("model %q: thinking = %v, want the field absent", model, req["thinking"])
		}
		oc, _ := req["output_config"].(map[string]any)
		if oc["effort"] != "low" {
			t.Errorf("model %q: output_config = %v, want effort low", model, req["output_config"])
		}
		if req["max_tokens"] != float64(600+thinkingHeadroom) {
			t.Errorf("model %q: max_tokens = %v, want 600 plus headroom", model, req["max_tokens"])
		}
	}
}

func TestOlderModelGetsNoThinkingField(t *testing.T) {
	req := params(t, MessageRequest{System: "s", UserText: "u", Model: "claude-sonnet-4-6"})
	if _, has := req["thinking"]; has {
		t.Errorf("thinking = %v, want the field absent", req["thinking"])
	}
}
