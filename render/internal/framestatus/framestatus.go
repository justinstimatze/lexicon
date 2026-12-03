// Package framestatus serves the blind-coded frame-status of each
// CQ-bearing atom at render time.
//
// Every CQ-bearing atom was blind-coded for CQ-terminus and mapped to a
// frame-status (elements-design Principle 10):
//
//   - navigational — a CQ bottoms out in an external check; render as an
//     operative finding the user can verify.
//   - mixed        — carries a checkable toe; render operatively but LEAD
//     WITH THE NAMED HANDLE (the specific CQ that grounds externally).
//   - constitutive — grounds entirely in judgment; render as an OFFERED
//     LENS, never as a finding (surfacing-as-finding is the crypto-tarot
//     failure the whole register exists to prevent).
//
// The classification lives in register.tsv next to this file, embedded in
// the binary, keyed by current atom ids. It was converted from the
// blind-coding audit's markdown register through docs/id-migration-map.csv;
// the audit itself stays a local working note. Edit register.tsv directly
// when an atom is recoded. An atom absent from it is unclassified, and the
// caller omits the frame annotation.
package framestatus

import (
	"bufio"
	_ "embed"
	"io"
	"strings"
)

//go:embed register.tsv
var registerTSV string

// Status is the frame-status of an atom: "navigational", "mixed", or
// "constitutive". Empty string means unclassified (not in the register —
// e.g. a newly-minted atom not yet swept, or a non-CQ-bearing atom).
type Status string

const (
	Navigational Status = "navigational"
	Mixed        Status = "mixed"
	Constitutive Status = "constitutive"
)

// Entry is one atom's frame-status plus, for mixed atoms, the checkable
// handle (the specific CQ text that grounds externally).
type Entry struct {
	Status Status
	Handle string // populated only for Mixed
}

// Map is a lex-id → Entry lookup parsed from the register.
type Map map[string]Entry

// Load returns the embedded register. renderDir is unused and the error is
// always nil; both stay so the callers' fail-soft handling keeps compiling.
func Load(renderDir string) (Map, error) {
	return parse(strings.NewReader(registerTSV)), nil
}

// parse reads tab-separated rows: id, frame-status, and for mixed atoms the
// checkable handle. Lines starting with # and rows with an unknown status
// are skipped.
func parse(r io.Reader) Map {
	m := Map{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cells := strings.SplitN(line, "\t", 3)
		if len(cells) < 2 || !strings.HasPrefix(cells[0], "lex-") {
			continue
		}
		e := Entry{Status: Status(cells[1])}
		switch e.Status {
		case Navigational, Constitutive:
		case Mixed:
			if len(cells) == 3 {
				e.Handle = cells[2]
			}
		default:
			continue
		}
		m[cells[0]] = e
	}
	return m
}

// Lookup returns the Entry for an id and whether it was classified.
func (m Map) Lookup(id string) (Entry, bool) {
	e, ok := m[id]
	return e, ok
}

// Label is the short epistemic tag shown in the raw markdown frame line.
func (e Entry) Label() string {
	switch e.Status {
	case Navigational:
		return "operative — checkable"
	case Mixed:
		return "mixed — lead with the checkable handle; the rest is interpretive"
	case Constitutive:
		return "offered lens — not a finding; grounds in judgment, check it against your own case"
	default:
		return "unclassified"
	}
}
