package embedgate

import "testing"

func TestPickOllamaURL(t *testing.T) {
	up := map[string]bool{"http://gpu:11434": true}
	reach := func(h string) bool { return up[h] }
	cases := []struct{ env, want string }{
		{"", "http://localhost:11434"},
		{"http://only:11434/", "http://only:11434"},
		{"http://gpu:11434, http://localhost:11434", "http://gpu:11434"},
		{"http://off:11434,http://localhost:11434", "http://localhost:11434"},
		{"http://off:11434,http://gpu:11434,http://localhost:11434", "http://gpu:11434"},
	}
	for _, c := range cases {
		if got := pickOllamaURL(c.env, reach); got != c.want {
			t.Errorf("%q: got %q, want %q", c.env, got, c.want)
		}
	}
}
