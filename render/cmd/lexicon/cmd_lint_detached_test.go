package main

import (
	"strings"
	"testing"

	"github.com/justinstimatze/lexicon/render/internal/types"
)

func TestDetachedCheck(t *testing.T) {
	long := strings.Repeat("word ", detachedMaxWords+1)
	cases := []struct {
		name string
		e    types.LexEntry
		want string
	}{
		{"active with part-count, no detached", types.LexEntry{ID: "a", Status: "active", PartCount: "two"}, "detached-missing"},
		{"active without part-count", types.LexEntry{ID: "b", Status: "active"}, ""},
		{"under-review, no detached", types.LexEntry{ID: "c", Status: "under-review", PartCount: "two"}, ""},
		{"over the cap", types.LexEntry{ID: "d", Status: "active", PartCount: "one", Detached: long}, "detached-too-long"},
		{"at the cap", types.LexEntry{ID: "e", Status: "active", PartCount: "one", Detached: strings.Repeat("w ", detachedMaxWords)}, ""},
	}
	for _, c := range cases {
		got := detachedCheck(&c.e)
		code := ""
		if len(got) > 0 {
			code = got[0].Code
		}
		if code != c.want {
			t.Errorf("%s: got %q, want %q", c.name, code, c.want)
		}
	}
}
