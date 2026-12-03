// Package embedgate is lexicon's cheap-first semantic gate. It embeds the user
// prompt with a local ollama model and returns the top-K atoms by cosine
// similarity to per-atom PROTOTYPE vectors. Prototypes are computed once
// (cache-on-disk; invalidated by model+elements hash) and held in memory for
// the process lifetime. Tuned RECALL-FIRST: a false trip costs one Haiku-lens
// call which then rejects, so the gate errs toward letting smoke through.
//
// Pattern lifted from sibling project cupel (github.com/justinstimatze/cupel,
// cmd/cupel/gate.go). cupel uses one prototype per ~10 engines; lexicon
// uses one prototype per ~250+ atoms. Same shape, different N.
package embedgate

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/justinstimatze/lexicon/render/internal/types"
)

// DefaultThreshold is the cosine cutoff below which the gate emits silence
// (no candidates pass to the lens). 0.58 confirmed by V56 (e) held-out probe
// re-calibration after extending the corpus with V53.2 atoms (lex-ymckb/0294/
// 0295). See render/internal/embedgate/probe.go:
//
//	POS (32 prompts × 17 gold atoms): top-1 sim 0.581–0.810, p50=0.674
//	NEG (7 ordinary prompts):         top-1 sim 0.501–0.608, p50=0.547
//	POS min (0.581) brackets the threshold from above; NEG max (0.608) brackets
//	from below — they OVERLAP, so the gate cannot be both 100%-POS-recall and
//	100%-NEG-silence on this corpus. Corpus extension maintained the same
//	overlap region, validating the V54.1 threshold against a wider sample.
//
// V208: below-threshold no longer hard-silences (cmd_hook.go falls through to
// the full-pool lens instead, matching every other fail-soft path in the
// hook). A "false silence" now just means the fallback path runs instead of
// the cheap narrowed path — never a lost atom. That changes the calibration
// tradeoff: the old comment here reasoned T=0.61 was "wrong" because it lost
// 4 POS outright; with the safety net in place, T=0.61 just routes those 4
// POS through the (cache-eligible, still cheap at real call volume) full-pool
// lens instead, while fully silencing the NEG corpus at the narrow-path
// entry. Re-run of V208 c against the current 1024-atom elements (up from
// ~250-300 at the original V56 calibration) found the POS/NEG overlap region
// essentially unchanged (POS floor 0.581, NEG ceiling 0.608) despite the ~4x
// elements growth — narrowing the gate's raw recall window is a separate,
// still-open question (calib's own `gold in top-20: 29/32` finding), not
// something this threshold controls.
//
// To re-calibrate against a richer corpus: set LEXICON_CALIB_CORPUS=/path.json
// (see probe.go for shape) and re-run `lexicon calib -v`.
const DefaultThreshold = 0.61

// DefaultTopK is the number of candidate atoms passed to the lens on a trip.
// Cupel passes 1 (its lens classifies among ~10 engines). Lexicon classifies
// among the whole elements — three orders of magnitude more — and the lens
// needs to discriminate; 20 gives it enough context to rank without inflating
// prompt size.
const DefaultTopK = 20

// Result is one ranked atom from the embedding gate.
type Result struct {
	AtomID string
	Score  float64 // cosine similarity in [-1, 1]; for normalized vectors typically [0, 1]
}

// Threshold reads LEXICON_GATE_THRESHOLD or returns DefaultThreshold.
func Threshold() float64 {
	if v := os.Getenv("LEXICON_GATE_THRESHOLD"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return DefaultThreshold
}

// TopK reads LEXICON_GATE_TOP_K or returns DefaultTopK.
func TopK() int {
	if v := os.Getenv("LEXICON_GATE_TOP_K"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return DefaultTopK
}

// maxPrototypeChars caps prototype length. Some lexicon canonical-instances run
// 1000+ chars (heavy cross-domain entries like lex-s2pjj). nomic-embed-text has
// an 8k-token context but very long inputs slow batch embedding and bloat the
// on-disk cache without proportional semantic gain. ~1200 chars covers
// name + all evokes + most of the canonical-instance for the vast majority of atoms.
const maxPrototypeChars = 1200

// PrototypeText is the single-instance embedding input for an atom: name +
// evokes + first canonical-instance, truncated
// to maxPrototypeChars on a word boundary. Kept for callers that only need
// one representative text; the embedding path itself uses PrototypeTexts,
// which scores against ALL of an atom's instances rather than just the
// first — an atom whose first instance happens to be its most archaic or
// niche example (e.g. lex-33w6z leading with a Hávamál myth ahead of its own
// far more transferable "negotiation concessions" / "microservices vs
// monolith" instances) shouldn't have its overall matchability capped by
// that ordering. Root-caused via lexicon calib -v (2026-08-25): of 7 POS
// probe misses, only 2 were close-to-cutoff; the rest ranged to rank 1022,
// and at least one (lex-33w6z) missed on BOTH its calibration prompts while
// carrying multiple well-anchored later instances.
func PrototypeText(e *types.LexEntry) string {
	if len(e.CanonicalInstances) == 0 {
		return buildPrototypeText(e, "")
	}
	return buildPrototypeText(e, e.CanonicalInstances[0])
}

// PrototypeTexts returns one embeddable text per canonical-instance (name +
// evokes + that instance, each independently truncated). Atoms with zero
// canonical-instances (shouldn't happen per schema — required, ≥1 — but
// handled) get a single name(+evokes)-only fallback text so they still get a
// usable vector rather than silently dropping out of the gate.
func PrototypeTexts(e *types.LexEntry) []string {
	if len(e.CanonicalInstances) == 0 {
		return []string{buildPrototypeText(e, "")}
	}
	out := make([]string, len(e.CanonicalInstances))
	for i, inst := range e.CanonicalInstances {
		out[i] = buildPrototypeText(e, inst)
	}
	return out
}

func buildPrototypeText(e *types.LexEntry, instance string) string {
	var b strings.Builder
	// Evokes go before the instance: they are the atom's short alternate
	// phrasings, and placed last they were the part the length cap cut off
	// whenever an instance ran long.
	b.WriteString(e.Name)
	if len(e.Evokes) > 0 {
		b.WriteByte('\n')
		b.WriteString(strings.Join(e.Evokes, ", "))
	}
	if instance != "" {
		b.WriteByte('\n')
		b.WriteString(instance)
	}
	s := b.String()
	if len(s) <= maxPrototypeChars {
		return s
	}
	// Truncate on the last whitespace before the cap so we don't split a word.
	cut := maxPrototypeChars
	for i := maxPrototypeChars - 1; i > maxPrototypeChars-100 && i > 0; i-- {
		if s[i] == ' ' || s[i] == '\n' {
			cut = i
			break
		}
	}
	return s[:cut]
}

// protoEntry is one atom's cached prototype set: the content-hash it was
// embedded from (so a per-atom edit invalidates only that atom, not the
// whole cache) plus one L2-normalized vector per canonical-instance
// (PrototypeTexts). Score takes the atom's BEST (max-cosine) vector against
// a query — see BestCosine — rather than a single vector, so the atom's
// overall matchability isn't capped by whichever instance happens to be
// listed first.
type protoEntry struct {
	Hash    string      `json:"hash"`
	Vectors [][]float64 `json:"vectors"`
}

// protoTextsHash combines an atom's PrototypeTexts into one content
// fingerprint. Any instance changing (added, edited, removed) invalidates
// the whole atom's cached vector set and it's fully re-embedded — coarser
// than per-instance invalidation, but instances rarely change independently
// of each other within one editing pass, and this keeps the cache format and
// Score's scoring loop simple.
func protoTextsHash(texts []string) string {
	return protoHash(strings.Join(texts, "\x00"))
}

// protoCache is the on-disk JSON shape. Entries are keyed by atom ID, each
// carrying its own content hash. A per-atom key (rather than a whole-elements
// hash) means adding or editing N atoms in a 1000+-atom elements invalidates
// only those N entries. The whole-elements-hash design this replaced meant
// every mining-pass commit invalidated the ENTIRE cache: LoadOrBuildPrototypes
// would then need several minutes to re-embed everything, and a mining session
// commits new atoms faster than that rebuild completes -- so the hook was
// chronically stuck on the slow full-pool-lens fallback (diagnosed via
// dispatch from a sibling session, msg-0d5dd49e, 2026-07-14). Only a Model
// mismatch invalidates wholesale, since embeddings from different models
// aren't comparable.
type protoCache struct {
	Model   string                `json:"model"`
	Entries map[string]protoEntry `json:"entries"`
}

// diskCache is the on-disk form: gob with float32 vectors. The earlier
// float64 JSON file was 216 MB and every hook run parsed all of it, which
// put each run near 500 MB resident; float32 keeps cosine scores well
// inside the precision the gate's thresholds use.
type diskCache struct {
	Model   string
	Entries map[string]diskEntry
}

type diskEntry struct {
	Hash    string
	Vectors [][]float32
}

// The file is a stream of gob messages: one diskHeader, then one diskRecord
// per atom. Decoding one record at a time keeps the decoder's buffer to a
// single atom instead of the whole file.
type diskHeader struct {
	Model string
	N     int
}

type diskRecord struct {
	ID      string
	Hash    string
	Vectors [][]float32
}

func cacheDir() string {
	dir := os.Getenv("LEXICON_CACHE_DIR")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".claude", "lexicon")
	}
	_ = os.MkdirAll(dir, 0o700)
	return dir
}

// CachePath returns the on-disk cache location. ~/.claude/lexicon/prototypes.gob
// by default; LEXICON_CACHE_DIR overrides the parent.
func CachePath() string { return filepath.Join(cacheDir(), "prototypes.gob") }

// legacyCachePath is the float64 JSON cache that prototypes.gob replaced.
// readCache migrates it once and then deletes it.
func legacyCachePath() string { return filepath.Join(cacheDir(), "prototypes.json") }

// protoHash returns the content fingerprint for one atom's prototype text. A
// cached entry stays valid only while this hash matches what it was embedded
// from.
func protoHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])[:16]
}

// readCache loads the on-disk cache, or a zero-value cache if the file is
// absent, corrupt, or was built under a different embed model.
func readCache() protoCache {
	dc := readDisk()
	pc := protoCache{Model: dc.Model, Entries: make(map[string]protoEntry, len(dc.Entries))}
	for id, e := range dc.Entries {
		vs := make([][]float64, len(e.Vectors))
		for i, v := range e.Vectors {
			w := make([]float64, len(v))
			for j, x := range v {
				w[j] = float64(x)
			}
			vs[i] = w
		}
		pc.Entries[id] = protoEntry{Hash: e.Hash, Vectors: vs}
	}
	return pc
}

// readDisk loads the cache as stored (float32), or an empty cache if the
// file is absent, corrupt, or from another embed model. The hook scores
// straight from this form, so it never holds a float64 copy of the set.
func readDisk() diskCache {
	empty := diskCache{Model: EmbedModel(), Entries: map[string]diskEntry{}}
	f, err := os.Open(CachePath())
	if errors.Is(err, fs.ErrNotExist) {
		if pc, ok := migrateLegacyCache(); ok {
			return toDisk(pc)
		}
		return empty
	}
	if err != nil {
		return empty
	}
	defer f.Close()
	dec := gob.NewDecoder(bufio.NewReaderSize(f, 1<<16))
	var h diskHeader
	if dec.Decode(&h) != nil || h.Model != EmbedModel() {
		return empty
	}
	dc := diskCache{Model: h.Model, Entries: make(map[string]diskEntry, h.N)}
	for i := 0; i < h.N; i++ {
		var r diskRecord
		if dec.Decode(&r) != nil {
			return empty
		}
		dc.Entries[r.ID] = diskEntry{Hash: r.Hash, Vectors: r.Vectors}
	}
	return dc
}

func toDisk(pc protoCache) diskCache {
	dc := diskCache{Model: pc.Model, Entries: make(map[string]diskEntry, len(pc.Entries))}
	for id, e := range pc.Entries {
		vs := make([][]float32, len(e.Vectors))
		for i, v := range e.Vectors {
			w := make([]float32, len(v))
			for j, x := range v {
				w[j] = float32(x)
			}
			vs[i] = w
		}
		dc.Entries[id] = diskEntry{Hash: e.Hash, Vectors: vs}
	}
	return dc
}

// migrateLegacyCache reads a prototypes.json left by an older build,
// rewrites it as prototypes.gob, and removes the JSON once the gob is in
// place. A JSON built under another model is left alone and ignored.
func migrateLegacyCache() (protoCache, bool) {
	b, err := os.ReadFile(legacyCachePath())
	if err != nil {
		return protoCache{}, false
	}
	var pc protoCache
	if json.Unmarshal(b, &pc) != nil || pc.Model != EmbedModel() {
		return protoCache{}, false
	}
	if pc.Entries == nil {
		pc.Entries = map[string]protoEntry{}
	}
	if persistCache(pc) == nil {
		_ = os.Remove(legacyCachePath())
	}
	return pc, true
}

// LoadOrBuildPrototypes returns the per-atom prototype vectors. Atoms whose
// cached entry already matches their current content hash cost zero ollama
// round trips; only new or edited atoms are embedded.
//
// This is the OFF-PATH builder, invoked by `lexicon build-prototypes` (and
// calib/replay) — never by the hook. The hook reads the cache via Score, which
// is warm-only and never builds (building 700+ prototypes is a minutes-long
// ollama job that must not touch the blocking UserPromptSubmit path). The
// per-batch persist makes that minutes-long build RESUMABLE: each completed
// ollama batch is written immediately, so an interrupted build (Ctrl-C, a
// dropped ollama connection, or a context deadline) keeps the work already done
// and the next invocation fills in only what's missing, rather than restarting
// from zero. Callers that pass a deadline-free context build everything in one
// pass; the incremental persist is purely insurance against interruption.
//
// Best-effort contract: the returned map is whatever has been embedded so far
// (possibly a subset if the build was cut short). An error is returned only
// when nothing at all is available (empty cache + a build that couldn't run),
// which `build-prototypes` surfaces with an ollama-down hint.
func LoadOrBuildPrototypes(ctx context.Context, atoms []*types.LexEntry) (map[string][][]float64, error) {
	pc := readCache()

	// Seed from whatever entries already match their atom's current content
	// hash; a stale or absent entry just means that one atom needs embedding,
	// not that the whole cache is discarded.
	cached := make(map[string][][]float64, len(atoms))
	type missingAtom struct {
		id    string
		texts []string
	}
	missing := make([]missingAtom, 0)
	for _, a := range atoms {
		texts := PrototypeTexts(a)
		if len(texts) == 0 {
			continue
		}
		h := protoTextsHash(texts)
		if e, ok := pc.Entries[a.ID]; ok && e.Hash == h && len(e.Vectors) == len(texts) {
			cached[a.ID] = e.Vectors
			continue
		}
		missing = append(missing, missingAtom{id: a.ID, texts: texts})
	}
	if len(missing) == 0 {
		return cached, nil // warm + complete
	}

	// Flatten to a single (id, text) stream so batching is purely a function
	// of total text count, not atom count -- an atom with many instances
	// doesn't get special-cased, it just contributes that many items to the
	// same batch stream everything else uses.
	flatIDs := make([]string, 0)
	flatTexts := make([]string, 0)
	for _, m := range missing {
		for _, t := range m.texts {
			flatIDs = append(flatIDs, m.id)
			flatTexts = append(flatTexts, t)
		}
	}

	// Embed the missing prototypes one ollama batch at a time, persisting after
	// each so a deadline (or an ollama dropout) mid-build keeps the work already
	// done. Chunking at batchSize matches EmbedTexts's own internal batch, so
	// each EmbedTexts call here is a single round trip and a natural save point.
	// An atom's vectors only land in the persisted cache once ALL of its texts
	// have arrived (checked below) — a deadline that cuts off mid-atom must not
	// persist a partial, hash-matching-but-incomplete entry that Score would
	// silently under-score against.
	perAtomVecs := make(map[string][][]float64, len(missing))
	var buildErr error
	for i := 0; i < len(flatTexts); i += batchSize {
		end := i + batchSize
		if end > len(flatTexts) {
			end = len(flatTexts)
		}
		vecs, err := EmbedTexts(ctx, flatTexts[i:end])
		if err != nil {
			buildErr = err
			break
		}
		for j, v := range vecs {
			id := flatIDs[i+j]
			perAtomVecs[id] = append(perAtomVecs[id], v)
		}
		for _, m := range missing {
			if _, done := cached[m.id]; done {
				continue
			}
			if len(perAtomVecs[m.id]) == len(m.texts) {
				h := protoTextsHash(m.texts)
				pc.Entries[m.id] = protoEntry{Hash: h, Vectors: perAtomVecs[m.id]}
				cached[m.id] = perAtomVecs[m.id]
			}
		}
		_ = persistCache(pc)
	}

	if buildErr != nil && len(cached) > 0 {
		// Partial result is still returned (best-effort), but say so: a
		// silently short cache makes every downstream rank look plausible.
		fmt.Fprintf(os.Stderr, "embedgate: build stopped with %d of %d atoms embedded: %v\n", len(cached), len(atoms), buildErr)
	}
	if len(cached) == 0 {
		if buildErr != nil {
			return nil, fmt.Errorf("embedgate: build prototypes: %w", buildErr)
		}
		return nil, nil
	}
	return cached, nil
}

// persistCache writes the prototype cache atomically (temp file + rename) so
// a deadline-cut or a concurrent hook process can never observe a torn JSON
// file. Best-effort: any IO error is swallowed — the cache is a latency
// optimization, not a source of truth, and the in-memory vectors are already
// usable for this call.
func persistCache(pc protoCache) error {
	dc := toDisk(pc)
	dir := filepath.Dir(CachePath())
	tmp, err := os.CreateTemp(dir, "prototypes-*.gob.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	w := bufio.NewWriterSize(tmp, 1<<20)
	enc := gob.NewEncoder(w)
	err = enc.Encode(diskHeader{Model: dc.Model, N: len(dc.Entries)})
	ids := make([]string, 0, len(dc.Entries))
	for id := range dc.Entries {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if err != nil {
			break
		}
		e := dc.Entries[id]
		err = enc.Encode(diskRecord{ID: id, Hash: e.Hash, Vectors: e.Vectors})
	}
	if err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := w.Flush(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, CachePath()); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// ErrColdCache means NO atom in the pool has a valid cached prototype (empty
// cache, wrong model, or every entry stale) — so the gate has nothing at all
// to score against. It is NOT an error condition in the usual sense: the
// caller (the hook) treats it as "skip the gate, hand the full pool to the
// lens." A cache that's merely PARTIAL (most atoms valid, a handful new or
// edited) does not trigger this — Score narrows to the valid subset instead.
// The cache is (re)built OFF the blocking path with `lexicon build-prototypes`;
// see Score.
var ErrColdCache = errors.New("embedgate: prototype cache cold (run: lexicon build-prototypes)")

// loadCachedPrototypes reads the on-disk prototype cache WITHOUT embedding
// anything, and returns only the entries whose stored hash still matches each
// atom's current content. Atoms that are new, edited, or never embedded are
// simply absent from the returned map rather than invalidating the rest —
// Score narrows to whatever subset IS valid. Returns nil only when NOTHING is
// valid (empty cache, wrong model, or every entry stale), which is the
// wholesale-cold signal callers still need.
// memoCache is the parsed prototype cache held for the process lifetime,
// keyed on the file's size and mtime so a rebuilt cache is picked up
// without a restart. readCache itself re-reads the file every call —
// fine for the hook, which scores one prompt per process, but a batch
// caller (document-trace, calib, partitions) was re-parsing a ~200MB JSON
// per passage: several seconds of CPU and a transient allocation of the
// whole vector set, per chunk, per worker. Only the read path memoizes;
// LoadOrBuildPrototypes mutates and rewrites the map and keeps the raw
// reader.
var (
	memoMu    sync.Mutex
	memoCache *diskCache
	memoSize  int64
	memoMod   time.Time
)

func readCacheMemo() diskCache {
	fi, err := os.Stat(CachePath())
	if err != nil {
		return readDisk()
	}
	memoMu.Lock()
	defer memoMu.Unlock()
	if memoCache != nil && fi.Size() == memoSize && fi.ModTime().Equal(memoMod) {
		return *memoCache
	}
	dc := readDisk()
	memoCache, memoSize, memoMod = &dc, fi.Size(), fi.ModTime()
	return dc
}

func loadCachedPrototypes(atoms []*types.LexEntry) map[string][][]float64 {
	v32 := loadCachedPrototypes32(atoms)
	if v32 == nil {
		return nil
	}
	out := make(map[string][][]float64, len(v32))
	for id, vs := range v32 {
		w := make([][]float64, len(vs))
		for i, v := range vs {
			w[i] = make([]float64, len(v))
			for j, x := range v {
				w[i][j] = float64(x)
			}
		}
		out[id] = w
	}
	return out
}

// loadCachedPrototypes32 is loadCachedPrototypes without the float64 copy;
// Score uses it so a hook run holds the vector set once, as stored.
func loadCachedPrototypes32(atoms []*types.LexEntry) map[string][][]float32 {
	pc := readCacheMemo()
	if len(pc.Entries) == 0 {
		return nil
	}
	out := make(map[string][][]float32, len(atoms))
	for _, a := range atoms {
		e, ok := pc.Entries[a.ID]
		texts := PrototypeTexts(a)
		// A hash match alone is not enough: entries with a matching hash and
		// null vectors exist in older caches, and trusting them dropped those
		// atoms from scoring and kept the build from ever refilling them.
		if !ok || e.Hash != protoTextsHash(texts) || len(e.Vectors) != len(texts) {
			continue
		}
		out[a.ID] = e.Vectors
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// Score embeds the prompt and returns the top-K atoms by cosine similarity to
// their prototypes.
//
// WARM-ONLY by design. Score reads the prototype cache but NEVER builds it.
// Building is a multi-batch, minutes-long ollama job (one embed per atom; ~5min
// for 700+ atoms on a single-runner box), and it must never run on the blocking
// UserPromptSubmit hook path — doing so is what produced the pathological
// multi-minute hook stalls (the harness kills the hook at 30s and discards its
// output). On a cold cache Score returns ErrColdCache and the caller falls back
// to the full-pool lens; the cache is (re)built off-path by
// `lexicon build-prototypes`. The only embedding Score does is the single user
// prompt — a fast one-shot that honors ctx's deadline.
func Score(ctx context.Context, prompt string, atoms []*types.LexEntry, k int) ([]Result, error) {
	if k <= 0 {
		k = DefaultTopK
	}
	protos := loadCachedPrototypes32(atoms)
	if len(protos) == 0 {
		return nil, ErrColdCache
	}
	pv, err := EmbedTexts(ctx, []string{prompt})
	if err != nil {
		return nil, fmt.Errorf("embedgate: embed prompt: %w", err)
	}
	scores := make([]Result, 0, len(atoms))
	for _, a := range atoms {
		vecs, ok := protos[a.ID]
		if !ok {
			continue
		}
		scores = append(scores, Result{AtomID: a.ID, Score: bestCosine32(pv[0], vecs)})
	}
	sort.Slice(scores, func(i, j int) bool { return scores[i].Score > scores[j].Score })
	if len(scores) > k {
		scores = scores[:k]
	}
	return scores, nil
}

// bestCosine32 is BestCosine over float32 prototype vectors.
func bestCosine32(query []float64, vectors [][]float32) float64 {
	best := -2.0
	for _, v := range vectors {
		if len(v) != len(query) {
			continue
		}
		var dot float64
		for i, x := range v {
			dot += query[i] * float64(x)
		}
		if dot > best {
			best = dot
		}
	}
	return best
}
