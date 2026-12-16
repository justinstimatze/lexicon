package main

import (
	"encoding/json"
	"io"
	"os"
	"testing"
)

func TestHookResponseCarriesSystemMessageOnlyWhenGiven(t *testing.T) {
	run := func(f func()) map[string]any {
		r, w, _ := os.Pipe()
		old := os.Stdout
		os.Stdout = w
		f()
		w.Close()
		os.Stdout = old
		b, _ := io.ReadAll(r)
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("not JSON: %s", b)
		}
		return m
	}
	if m := run(func() { emitHookResponse("ctx") }); m["systemMessage"] != nil {
		t.Errorf("plain response carries a systemMessage: %v", m)
	}
	m := run(func() { emitHookResponseWithMessage("ctx", "matching paused") })
	if m["systemMessage"] != "matching paused" {
		t.Errorf("systemMessage = %v, want the notice", m["systemMessage"])
	}
}
