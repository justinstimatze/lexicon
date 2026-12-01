package main

import "testing"

func TestIsChorePrompt(t *testing.T) {
	chores := []string{
		"continue", "yes", "yes go ahead", "looks good, commit it", "ok push it",
		"run the tests again", "yeah", "LGTM", "sounds good, thanks!", "keep going",
	}
	for _, p := range chores {
		if !isChorePrompt(p) {
			t.Errorf("chore should skip: %q", p)
		}
	}
	real := []string{
		"yeah add the chore-skip",                        // names a thing
		"fix the failing test in auth_test.go",           // names a file
		"why do teams stop arguing",                      // a situation
		"My manager keeps moving the goalposts",          // a situation
		"yes go ahead and also rename the user id field", // over six words
		"", "   ",
	}
	for _, p := range real {
		if isChorePrompt(p) {
			t.Errorf("should not skip: %q", p)
		}
	}
}
