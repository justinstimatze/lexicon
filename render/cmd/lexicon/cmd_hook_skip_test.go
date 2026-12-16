package main

import "testing"

func TestIsSystemEventPrompt(t *testing.T) {
	machine := []string{
		"<task-notification>\n<task-id>x</task-id>",
		"  <agent-message from=\"a1\">\n[Subagent hand-back] done",
		"[Subagent hand-back] The text below is the final report",
		"Here is a note offered by a side agent:\n\nstuff",
		"# Autonomous loop check\n\nYou're being invoked",
		"/loop mayor loop. FIRST each tick: read PRIORITIES.md",
		"> Heads up · The main session changed",
	}
	human := []string{
		"why does the loop keep stalling on the second tick?",
		"Here is what I think we should do about the agent messages",
		"continue",
		"look at /loop and tell me why it fires twice",
	}
	for _, p := range machine {
		if !isSystemEventPrompt(p) {
			t.Errorf("machine prompt not skipped: %q", p)
		}
	}
	for _, p := range human {
		if isSystemEventPrompt(p) {
			t.Errorf("person's prompt skipped: %q", p)
		}
	}
}
