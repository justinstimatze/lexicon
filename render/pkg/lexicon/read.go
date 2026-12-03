// Package lexicon is the stable, directly-callable Go API for lexicon's
// pattern-match scoring path -- the same logic `lexicon read` runs, minus
// the CLI's flag parsing and stdout formatting. It exists so a sibling
// project (freshet and others) can call this in-process instead of
// shelling out to the built binary and parsing its JSON back out.
//
// The CLI (cmd/lexicon) is itself a thin wrapper over this package, not a
// separate implementation -- see cmd/lexicon/cmd_read.go and cmd_what_if.go.
package lexicon

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/justinstimatze/lexicon/render/internal/client"
	"github.com/justinstimatze/lexicon/render/internal/embedgate"
	"github.com/justinstimatze/lexicon/render/internal/framestatus"
	"github.com/justinstimatze/lexicon/render/internal/gate"
	"github.com/justinstimatze/lexicon/render/internal/lens"
	"github.com/justinstimatze/lexicon/render/internal/loader"
	"github.com/justinstimatze/lexicon/render/internal/types"
)

const (
	maxAdjacencies = 6
	maxCQs         = 3

	// fullPoolLensBudget mirrors distinctnessChunkMaxTokens
	// (cmd/lexicon/cmd_distinctness.go) -- same headroom under the
	// real 200k-token ceiling once lens.Filter's own prompt wrapper is
	// added on top of the raw index. Used only to decide whether an
	// UNNARROWED pool is small enough to risk a single lens.Filter
	// call; a genuinely narrowed pool always qualifies.
	fullPoolLensBudget = 100_000
)

// ReadOptions configures a Read call. The zero value runs top_k=3 with
// the semantic lens enabled.
type ReadOptions struct {
	// TopK is how many patterns to surface. Defaults to 3 if <= 0.
	TopK int
	// NoLens skips the LLM-backed semantic lens and scores lexically over
	// the full pool -- faster, no API call, but prompt-vocab-dependent.
	NoLens bool
}

// Adjacency is a related atom, resolved to its own name and one-line gloss.
type Adjacency struct {
	ID    string
	Name  string
	Gloss string
}

// Pattern is one surfaced atom plus the fields a caller typically needs
// without a second lookup: its own score, whether the match had real
// lexical grounding, frame-status (Principle 10 honesty labels, if the
// oracle-risk register has an entry), a one-line gloss, the full
// agent-instruction, its type-in/type-out signature, up to 3
// critical-questions, and up to 6 adjacencies.
//
// TypeIn/TypeOut are required on every atom (SCHEMA.md) and cheap
// (single words from a bounded vocabulary) -- unlike CriticalQuestions,
// there's no payload-size reason to gate or truncate them. They're the
// schema's own answer to "is this atom type-compatible with that one,"
// which is exactly the question a caller comparing two Patterns (or
// deciding whether a match is really the same move as a candidate) is
// usually asking.
type Pattern struct {
	ID                string
	Name              string
	Tier              string
	Score             float64
	LexicalMatch      bool
	FrameStatus       string
	FrameHandle       string
	Gloss             string
	AgentInstruction  string
	Detached          string
	TypeIn            string
	TypeOut           string
	CriticalQuestions []string
	Adjacencies       []Adjacency
}

// Result is what Read returns: the resolved patterns plus enough context
// to know how they were produced. Diagnostics carries the same
// progress/fallback lines the CLI prints to stderr (embed-gate narrowing,
// lens fallback, etc.) as plain strings, so a caller can log them without
// Read writing to stderr itself.
type Result struct {
	Context  string
	TopK     int
	LensUsed bool
	// Mode is how the patterns were chosen: "embed+lens" (the normal
	// path), "lens" (a pool small enough to send whole), "lexical" (word
	// matching, only when the lens is off on purpose or has no API key)
	// or "none" (the lens could not run or found nothing: no patterns).
	// DegradedReason says why it is not "embed+lens"; it is empty when
	// the caller asked for lexical with NoLens.
	Mode           string
	DegradedReason string
	Patterns       []Pattern
	Diagnostics    []string
}

// Corpus is the elements pool and frame-status register, loaded once and
// reused across many Score calls -- the right choice for a caller
// scoring more than a handful of passages (a batch pipeline, a
// multi-partition sweep), since loading is the expensive part and
// scoring itself is cheap once it's in memory. Read is a one-shot
// convenience wrapper for occasional callers that don't want to manage
// a Corpus's lifetime themselves.
type Corpus struct {
	renderDir  string
	pool       map[string]*types.LexEntry
	allEntries []*types.LexEntry
	fsMap      framestatus.Map
}

// Pool is the loaded elements, keyed by atom id -- for a caller building
// its own output shape from ScoreRaw's raw *types.LexEntry results
// (resolving adjacencies, looking up a neighbor by id) rather than using
// Score's Pattern struct.
func (corp *Corpus) Pool() map[string]*types.LexEntry { return corp.pool }

// FrameStatus is the loaded oracle-risk register (Principle 10 honesty
// labels), for a caller building its own output shape.
func (corp *Corpus) FrameStatus() framestatus.Map { return corp.fsMap }

// LoadCorpus loads the elements pool rooted at
// filepath.Join(renderDir, "..", "elements") (loader.DefaultElementsDir)
// and the frame-status register, once. renderDir is the render/
// directory's own path (matching the CLI's own -C/cwd convention) so a
// caller running from anywhere can point this at a specific checkout.
func LoadCorpus(renderDir string) (*Corpus, error) {
	elementsDir := filepath.Join(renderDir, loader.DefaultElementsDir)
	if dir := os.Getenv("LEXICON_ELEMENTS_DIR"); dir != "" {
		// Same override cmd_extrapolate honours: lets a caller point the
		// corpus at a merged or alternate elements tree (a field layer
		// alongside the trunk, a fixture set) without touching elements/.
		elementsDir = dir
	}
	pool, err := loader.LoadAll(elementsDir)
	if err != nil {
		return nil, fmt.Errorf("lexicon: load elements: %w", err)
	}
	allEntries := make([]*types.LexEntry, 0, len(pool))
	for _, e := range pool {
		allEntries = append(allEntries, e)
	}
	// A missing/unparseable register just drops the honesty labels
	// rather than failing the load -- fsMap stays its zero value, and
	// Lookup on it always misses.
	fsMap, _ := framestatus.Load(renderDir)
	return &Corpus{renderDir: renderDir, pool: pool, allEntries: allEntries, fsMap: fsMap}, nil
}

// Read is LoadCorpus followed by Score, for a caller scoring a single
// passage who doesn't need the Corpus afterward.
func Read(ctx context.Context, renderDir, contextStr string, opts ReadOptions) (*Result, error) {
	c, err := LoadCorpus(renderDir)
	if err != nil {
		return nil, err
	}
	return c.Score(ctx, contextStr, opts)
}

// Score scores contextStr against the loaded corpus and returns the
// top-K surfaced patterns.
//
// This does one real network call when the lens is enabled and reachable
// (an Anthropic-backed semantic filter, narrowed first by a local-embed
// pre-filter when its prototype cache is warm) -- pass NoLens: true for a
// fully local, lexical-only score with no network dependency.
func (corp *Corpus) Score(ctx context.Context, contextStr string, opts ReadOptions) (*Result, error) {
	contextStr = strings.TrimSpace(contextStr)
	if contextStr == "" {
		return nil, errors.New("lexicon: empty context")
	}
	topK := opts.TopK
	if topK <= 0 {
		topK = 3
	}

	raw := corp.ScoreWithMode(ctx, contextStr, topK, opts.NoLens)
	picked, scores, lexMatch, lensUsed, diag := raw.Picked, raw.Scores, raw.LexMatch, raw.LensUsed, raw.Diagnostics

	patterns := make([]Pattern, 0, len(picked))
	for _, e := range picked {
		tier := e.Tier
		if tier == "" {
			tier = "atomic"
		}
		p := Pattern{
			ID:               e.ID,
			Name:             e.Name,
			Tier:             tier,
			Score:            scores[e.ID],
			LexicalMatch:     lexMatch[e.ID],
			Gloss:            gloss(e),
			AgentInstruction: e.AgentInstruction,
			Detached:         e.Detached,
			TypeIn:           e.TypeIn,
			TypeOut:          e.TypeOut,
		}
		if fs, ok := corp.fsMap.Lookup(e.ID); ok {
			p.FrameStatus = string(fs.Status)
			p.FrameHandle = fs.Handle
		}
		if n := len(e.CriticalQuestions); n > 0 {
			if n > maxCQs {
				n = maxCQs
			}
			p.CriticalQuestions = e.CriticalQuestions[:n]
		}
		for _, nb := range adjacenciesOf(e, corp.pool, maxAdjacencies) {
			p.Adjacencies = append(p.Adjacencies, Adjacency{ID: nb.ID, Name: nb.Name, Gloss: gloss(nb)})
		}
		patterns = append(patterns, p)
	}

	return &Result{
		Context:        contextStr,
		TopK:           topK,
		LensUsed:       lensUsed,
		Mode:           raw.Mode,
		DegradedReason: raw.DegradedReason,
		Patterns:       patterns,
		Diagnostics:    diag,
	}, nil
}

// ScoreRaw is Score's underlying logic, returning the same
// entries-plus-maps shape the CLI's pre-package implementation used
// internally -- for a caller building its own output shape (lexicon's
// own `partitions`/`council` commands do exactly this: they need raw
// *types.LexEntry access per surfaced atom, not the Pattern struct).
// Prefer Score unless you specifically need this.
func (corp *Corpus) ScoreRaw(ctx context.Context, contextStr string, topK int, noLens bool) (picked []*types.LexEntry, scores map[string]float64, lexMatch map[string]bool, lensUsed bool, diag []string) {
	r := corp.ScoreWithMode(ctx, contextStr, topK, noLens)
	return r.Picked, r.Scores, r.LexMatch, r.LensUsed, r.Diagnostics
}

// RawResult is ScoreRaw's output plus the matching mode (see Result.Mode).
type RawResult struct {
	Picked         []*types.LexEntry
	Scores         map[string]float64
	LexMatch       map[string]bool
	LensUsed       bool
	Mode           string
	DegradedReason string
	Diagnostics    []string
}

// ScoreWithMode is ScoreRaw that also reports how the patterns were chosen.
func (corp *Corpus) ScoreWithMode(ctx context.Context, contextStr string, topK int, noLens bool) RawResult {
	var (
		picked   []*types.LexEntry
		scores   map[string]float64
		lexMatch map[string]bool
		lensUsed bool
		diag     []string
		narrowed bool
		reason   string
		// failClosed is set when the lens should have run but could not,
		// or ran and found nothing. Word matching on the full pool is not
		// a fallback there: a cold read returned five unrelated atoms at
		// one identical score for an off-topic passage and for every
		// passage with the embed host down. So the result is empty, with
		// DegradedReason saying why, the same policy as the hook.
		failClosed bool
	)
	pool, allEntries, fsMap := corp.pool, corp.allEntries, corp.fsMap
	candidatePool := allEntries
	var lensConfidences map[string]float64
	switch {
	case noLens:
	case lens.Disabled():
		reason = "lens switched off (LEXICON_LENS_DISABLED)"
	}
	if !noLens && !lens.Disabled() {
		if c, err := client.New(); err != nil {
			reason = "lens unavailable: no Anthropic API key"
			diag = append(diag, fmt.Sprintf("lens: client init: %v (falling back to lexical full-pool)", err))
		} else {
			lensInput := allEntries
			embedCtx, embedCancel := context.WithTimeout(ctx, ResolveEmbedGateBudget())
			gateRes, gateErr := embedgate.Score(embedCtx, contextStr, allEntries, embedgate.TopK())
			embedCancel()
			switch {
			case errors.Is(gateErr, embedgate.ErrColdCache):
				reason = "prototype cache is cold (run lexicon build-prototypes)"
				diag = append(diag, "embed gate: prototype cache cold (run: lexicon build-prototypes)")
			case gateErr != nil:
				reason = "embedding host unreachable (" + embedgate.OllamaURL() + ")"
				diag = append(diag, fmt.Sprintf("embed gate: %v", gateErr))
			case len(gateRes) > 0:
				if n, active, logMsg := DecideEmbedNarrowing(gateRes, pool, embedgate.Threshold(), len(allEntries)); active && len(n) > 0 {
					diag = append(diag, logMsg)
					lensInput = n
					narrowed = true
				}
			}

			// An embed-gate failure (timeout, cold cache) or a narrowing
			// that didn't fire leaves lensInput at the full pool. lens.Filter
			// has no size guard of its own -- it builds one index string and
			// sends it whole -- so an unnarrowed pool this size (~3.4
			// chars/token, per lens.go's own EstimateTokens comment) reliably
			// blows the 200k-token ceiling and 400s. That failure was always
			// guaranteed, never transient: skip the doomed call and go
			// straight to the lexical fallback that would run anyway, rather
			// than pay for an API round-trip that cannot succeed. A pool
			// small enough to still fit one lens.Filter call (small catalog,
			// or narrowing that DID fire) is unaffected.
			skipLens := !narrowed && len(lens.ChunkPool(lensInput, fullPoolLensBudget)) > 1
			if skipLens {
				diag = append(diag, fmt.Sprintf("lens: skipped, %d entries is too many to send without embedding narrowing", len(lensInput)))
				failClosed = true
			} else {
				lensRes, lensErr := lens.Filter(ctx, contextStr, lensInput, c, false)
				switch {
				case lensErr != nil:
					reason = "lens call failed"
					diag = append(diag, fmt.Sprintf("lens: %v", lensErr))
					failClosed = true
				case len(lensRes.Entries) == 0:
					reason = "lens found nothing relevant"
					diag = append(diag, "lens: nothing relevant")
					failClosed = true
				default:
					diag = append(diag, fmt.Sprintf("lens: %d -> %d candidates", len(lensInput), len(lensRes.Entries)))
					candidatePool = lensRes.Entries
					lensConfidences = lensRes.Confidences
					lensUsed = true
				}
			}
		}
	}

	// The gate's name-token vocab boost (×1.6 when any token of an atom's
	// kebab name appears in the prompt's vocabulary) predates the lens: it
	// was the only relevance signal when the gate scored the whole pool
	// lexically. Once the lens has ranked candidates by mechanism — under
	// an instruction that says lexical overlap is NOT relevance — applying
	// the boost afterward lets a word collision outvote that judgment: on
	// 2026-09-06 document-trace data, 25 of 86 lens-scored passages had a
	// lower-confidence keyword-boosted atom ranked first over a
	// higher-confidence one (Federalist ¶3: 0.45 over 0.82). So the vocab
	// signal is used only on the fallback path, where nothing better exists.
	if failClosed {
		return RawResult{Mode: "none", DegradedReason: reason, Diagnostics: diag}
	}
	var vocab []string
	if !lensUsed {
		vocab = ExtractPromptVocab(contextStr)
	}
	results := gate.Run(gate.Input{
		Pool:         candidatePool,
		Context:      contextStr,
		TopK:         topK,
		WorkingVocab: vocab,
		Confidences:  lensConfidences,
		FrameStatus:  fsMap,
	})
	mode := "lexical"
	switch {
	case lensUsed && narrowed:
		mode, reason = "embed+lens", ""
	case lensUsed:
		mode, reason = "lens", ""
	}
	done := func() RawResult {
		return RawResult{Picked: picked, Scores: scores, LexMatch: lexMatch, LensUsed: lensUsed,
			Mode: mode, DegradedReason: reason, Diagnostics: diag}
	}
	if len(results) == 0 {
		return done()
	}

	picked = make([]*types.LexEntry, 0, len(results))
	scores = make(map[string]float64, len(results))
	lexMatch = make(map[string]bool, len(results))
	for _, r := range results {
		if e := pool[r.PrimitiveID]; e != nil {
			picked = append(picked, e)
			scores[r.PrimitiveID] = r.Score
			lexMatch[r.PrimitiveID] = strings.Contains(r.Reason, "token-in-vocab")
		}
	}
	return done()
}

func gloss(e *types.LexEntry) string {
	if e == nil {
		return ""
	}
	if len(e.CanonicalInstances) > 0 {
		return truncateGreedy(e.CanonicalInstances[0], 140)
	}
	if len(e.Evokes) > 0 {
		return truncateGreedy(e.Evokes[0], 140)
	}
	return ""
}

func truncateGreedy(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}

// adjacenciesOf resolves an atom's related-list to LexEntry pointers,
// skipping self-references and missing pool entries, capped at max.
func adjacenciesOf(e *types.LexEntry, pool map[string]*types.LexEntry, max int) []*types.LexEntry {
	out := make([]*types.LexEntry, 0, max)
	for _, id := range e.Related {
		if id == e.ID {
			continue
		}
		neighbor, ok := pool[id]
		if !ok || neighbor == nil {
			continue
		}
		out = append(out, neighbor)
		if len(out) >= max {
			break
		}
	}
	return out
}
