package framestatus

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestParseToyRegister checks the row format: mixed rows carry a handle,
// comment lines and unknown statuses are skipped.
func TestParseToyRegister(t *testing.T) {
	const toy = "# id\tframe-status\thandle\n" +
		"lex-75r77\tconstitutive\n" +
		"lex-nahg9\tconstitutive\t\n" +
		"lex-jv983\tmixed\tthe basis-trace test: name the supporting observation\n" +
		"lex-2sx7q\tnavigational\n" +
		"lex-zzzzz\tbogus\n"
	m := parse(strings.NewReader(toy))

	if got := len(m); got != 4 {
		t.Fatalf("want 4 entries, got %d (%v)", got, m)
	}
	if e, ok := m.Lookup("lex-75r77"); !ok || e.Status != Constitutive {
		t.Errorf("lex-75r77: want constitutive, got %+v ok=%v", e, ok)
	}
	if e, ok := m.Lookup("lex-jv983"); !ok || e.Status != Mixed || !strings.Contains(e.Handle, "basis-trace") {
		t.Errorf("lex-jv983: want mixed with basis-trace handle, got %+v ok=%v", e, ok)
	}
	if e, ok := m.Lookup("lex-2sx7q"); !ok || e.Status != Navigational {
		t.Errorf("lex-2sx7q: want navigational, got %+v ok=%v", e, ok)
	}
	if _, ok := m.Lookup("lex-zzzzz"); ok {
		t.Errorf("lex-zzzzz: unknown status should be skipped")
	}
}

// TestEmbeddedRegister checks the published distribution (59 navigational /
// 218 mixed / 79 constitutive), that every mixed atom has a handle, and that
// every id names an atom in elements/. The last check is the one that
// matters: an id that no longer exists matches nothing, silently.
func TestEmbeddedRegister(t *testing.T) {
	m, _ := Load("")
	var nav, mixed, con int
	for id, e := range m {
		switch e.Status {
		case Navigational:
			nav++
		case Mixed:
			mixed++
			if strings.TrimSpace(e.Handle) == "" {
				t.Errorf("mixed atom %s has an empty handle", id)
			}
		case Constitutive:
			con++
		}
		if _, err := os.Stat(filepath.Join("..", "..", "..", "elements", id+".yaml")); err != nil {
			t.Errorf("%s is not an atom in elements/ (renumbered or removed?)", id)
		}
	}
	if nav != 59 || mixed != 218 || con != 79 {
		t.Errorf("register distribution: got %d nav / %d mixed / %d constitutive, want 59 / 218 / 79", nav, mixed, con)
	}
}
