package client

import "testing"

func TestToolForcesOneStrictCall(t *testing.T) {
	p := params(t, MessageRequest{
		UserText: "x",
		Model:    LensModel,
		Tool: &ToolSpec{
			Name:       "record_picks",
			Properties: map[string]any{"picks": map[string]any{"type": "array"}},
			Required:   []string{"picks"},
		},
	})
	tools, _ := p["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("tools = %v, want one", p["tools"])
	}
	tool := tools[0].(map[string]any)
	if tool["name"] != "record_picks" || tool["strict"] != true {
		t.Errorf("tool = %v, want name record_picks and strict true", tool)
	}
	schema := tool["input_schema"].(map[string]any)
	if schema["additionalProperties"] != false || schema["type"] != "object" {
		t.Errorf("input_schema = %v, want a closed object", schema)
	}
	choice := p["tool_choice"].(map[string]any)
	if choice["type"] != "tool" || choice["name"] != "record_picks" {
		t.Errorf("tool_choice = %v, want the forced tool", choice)
	}
}

func TestNoToolLeavesRequestAlone(t *testing.T) {
	p := params(t, MessageRequest{UserText: "x"})
	if _, ok := p["tools"]; ok {
		t.Errorf("tools present without a Tool: %v", p["tools"])
	}
	if _, ok := p["tool_choice"]; ok {
		t.Errorf("tool_choice present without a Tool: %v", p["tool_choice"])
	}
}
