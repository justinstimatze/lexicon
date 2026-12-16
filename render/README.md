# lexicon/render — v0 implementation (Go)

*Per `../render-function-design-v0.md`. Vertical slice — proves the
load → gate → render → CLI loop works for one molecule end-to-end.
Other modes deferred to subsequent passes.*

*Originally TS; rewritten to Go for sibling-ecosystem fit (the
elements-destination tooling is Go, and schema-accretion benefits
from struct-as-source-of-truth).*

## Layout

```
cmd/lexicon/                  CLI binary, one cmd_<name>.go per subcommand
  main.go                       dispatch + .env loader
  cmd_hook.go                   lexicon hook [--defer] (UserPromptSubmit matcher)
  cmd_deliver.go                lexicon deliver (prints a deferred match)
  cmd_read.go                   lexicon read: match a passage, JSON out
  cmd_mcp.go                    lexicon mcp: the MCP server
  cmd_render.go                 lexicon render <id> [--mode --context --why]
  cmd_gate.go                   lexicon gate: lens + word scoring, no embed step
  cmd_build_prototypes.go       lexicon build-prototypes (embedding cache)
  cmd_doctor.go                 lexicon doctor (hook latency + outcomes)
  cmd_lint.go, cmd_db.go        lexicon lint, lexicon db build/lint/query
pkg/lexicon/                  Stable Go API for the read path (see below)
internal/types/               LexEntry, RenderMode, SessionTag, etc.
internal/loader/              YAML reader + min-required-field validation
internal/embedgate/           Ollama embeddings: prompt vs per-atom prototypes
internal/lens/                Claude call that picks patterns from the candidates
internal/gate/                Deterministic filter+rank, context-stance classifier
internal/extrapolate/         Adjacency frontier of a set of atoms
internal/probe/               Disambiguating questions for an ambiguous match
internal/viz/                 Graph, pivot and matrix exports for the web app
internal/session/             Append-only session-log.jsonl writer
internal/db/                  SQLite structural index derived from elements/*.yaml
                              (lexicon db build/query/lint/stats); YAML stays canonical
internal/client/              Anthropic SDK wrapper + .env loader (small interface
                              for testability — narrative_test substitutes a fake)
internal/modes/               One file per render mode (algebraic, meta-
                              explanatory, visual, introspection, narrative)
../elements/                  Extracted YAML entries (lives at repo root, a
                              sibling of render/); canonical source of truth.
```

## Status: v0 vertical slice (Go rewrite landed)

Working modes:
- `algebraic` — raw YAML pretty-print
- `meta-explanatory` — what the entry is + type signature + relations
  + lineage + example + status (pure template, default mode)
- `narrative` — LLM call via anthropic-sdk-go (claude-sonnet-5-5);
  100-300 word second-person deployment-mode prose; weaves critical-
  questions as defeaters; doesn't surface the entry name
- `visual` — mermaid template generator (no LLM); flowchart TD for
  molecules with decomposes-into edges, flowchart LR for atoms with
  related-as-siblings
- `introspection` — first-class mode (not just `--why` flag); atoms-
  deployed, defeaters-as-checkboxes, lineage-verification status

Working subcommands:
- `lexicon render <id> [--mode --context --why]`
- `lexicon gate [--context --vocab --top-k]` (context-dependent
  tier scoring: deployment → molecule first, design → atoms first)
- `lexicon log <vibe> [--count --notes]` — vibes: useful | mixed |
  not-useful | autonomous (autonomous added for follow-on agent
  sessions; doesn't game human-driven gut-check totals)

Deferred to subsequent passes:
- `phenomenological` and `dialogical` modes (require entry-level
  fields not yet present in elements/; per design doc, deferred
  past v0)
- `parable` mode as a first-class form (queued per user pointer +
  triple neurobiological warrant — see `../mattson-2014-spp-grounding.md`,
  `../clark-2013-pp-grounding.md`, lit review for details)

## Quick test

```bash
cd render  # from the repo root

# For narrative mode, drop your key into the gitignored .env:
#   cp .env.example .env  (already done; just edit .env)
#   echo "ANTHROPIC_API_KEY=sk-ant-..." > .env

go run ./cmd/lexicon render lex-kebfa
go run ./cmd/lexicon render lex-kebfa --mode algebraic
go run ./cmd/lexicon render lex-kebfa --mode visual
go run ./cmd/lexicon render lex-kebfa --mode introspection
go run ./cmd/lexicon render lex-kebfa --mode narrative --context "your situation here"
go run ./cmd/lexicon render lex-kebfa --why --context "design conversation"
go run ./cmd/lexicon gate --context "user mid-bind on expert claims"
go run ./cmd/lexicon log autonomous --count 5 --notes "session note"
cat session-log.jsonl

# Or build once:
go build -o lexicon ./cmd/lexicon
./lexicon render lex-kebfa
```

The CLI auto-loads `render/.env` at startup if present. `.env` is
gitignored. Falls back to plain `ANTHROPIC_API_KEY` env var if no
.env file exists.

## Testing

```bash
go test ./...    # all packages
go vet ./...
```

7 test files; no real LLM calls in tests (narrative_test substitutes
a fake client.Client implementation).

## Claude Code hook (use-loop integration)

The `UserPromptSubmit` hook matches every Claude Code prompt against
the catalog and adds the best-matching patterns to Claude's context,
so nobody has to remember to run the CLI mid-conversation.
It is optional, and its usefulness is unmeasured; see
[USAGE.md](../USAGE.md#the-claude-code-hook-optional).

A match takes several seconds: load the elements, embed the prompt,
run the lens. That is too long to hold a prompt for, so the hook runs
in two halves:

- `lexicon hook --defer` runs asynchronously on each prompt, computes
  the match and writes it to `~/.claude/lexicon/pending/<session>.json`.
- `lexicon deliver` runs synchronously on the next prompt, prints the
  pending match if there is one, and deletes it. It loads nothing, so
  it returns at once.

A match therefore arrives one prompt late, labelled with the message
it was matched on. Each session keeps only its newest pending match,
and `deliver` drops one older than 30 minutes.

### Install

1. Build + install the binary on PATH:
   ```bash
   cd render  # from the repo root
   make install   # go install with the git tag baked in
   # → ~/go/bin/lexicon (must be on PATH); lexicon --version prints the tag
   ```

2. Add both halves to `~/.claude/settings.json`:
   ```json
   {
     "hooks": {
       "UserPromptSubmit": [
         {"hooks": [{"type": "command", "async": true,
                     "command": "env LEXICON_ELEMENTS_DIR=/path/to/lexicon/elements lexicon hook --defer"}]},
         {"hooks": [{"type": "command", "timeout": 5,
                     "command": "env LEXICON_ELEMENTS_DIR=/path/to/lexicon/elements lexicon deliver"}]}
       ]
     }
   }
   ```

   `LEXICON_ELEMENTS_DIR` is required because hooks run from whatever
   directory Claude Code is in. If Ollama runs on another machine, add
   `LEXICON_OLLAMA_URL=...` to the `hook --defer` command too (see
   below).

3. Optional skip:
   ```bash
   export LEXICON_SKIP=1   # both halves exit before any work
   ```

### Embeddings and the lens

Matching depends on two services. When the embedding host is down, or
the lens fails or finds nothing relevant, the hook stays silent (see
Behavior below) and `lexicon read` and the MCP server return no
patterns, as `"mode": "none"` with a `degraded_reason`. Word matching
runs only when there is no Anthropic key or you pass `--no-lens`; it
picks far weaker patterns and is reported as `"mode": "lexical"`.

1. **An Ollama host with `nomic-embed-text`** narrows the full catalog
   to about 20 candidates by embedding similarity.
   ```bash
   ollama pull nomic-embed-text            # on the machine running Ollama
   lexicon build-prototypes                # embeds every atom; takes minutes
   ```
   The prototype cache lands in `~/.claude/lexicon/prototypes.gob`
   (`LEXICON_CACHE_DIR` moves it). Rebuild it after changing the model.
   Ollama defaults to `http://localhost:11434`. To use another machine,
   such as a GPU box, set `LEXICON_OLLAMA_URL` in the hook's and MCP
   server's environment and in your shell:
   ```bash
   export LEXICON_OLLAMA_URL=http://gpu-box:11434
   # or a fallback list, tried in order (250 ms connect probe each):
   export LEXICON_OLLAMA_URL=http://gpu-box:11434,http://localhost:11434
   ```
   The remote host's Ollama must listen beyond localhost
   (`OLLAMA_HOST=0.0.0.0`). An unreachable host fails its connect in
   one second, and the match degrades as described above.
2. **An Anthropic API key** runs the semantic lens that picks the
   final patterns from those candidates. Put `ANTHROPIC_API_KEY=...`
   in `~/.claude/lexicon/.env` (or `render/.env`).

| Variable | Default | What it does |
|---|---|---|
| `LEXICON_OLLAMA_URL` | `http://localhost:11434` | Ollama host, or a comma-separated fallback list |
| `LEXICON_EMBED_MODEL` | `nomic-embed-text` | embedding model; rebuild prototypes after changing it |
| `LEXICON_EMBED_KEEP_ALIVE` | `-1` (never unload) | how long Ollama keeps the model loaded |
| `LEXICON_EMBED_GATE_BUDGET_MS` | `6000` | time allowed for the embedding step of a match |
| `LEXICON_EMBED_TIMEOUT_MS` | `60000` | backstop on any single embed call |
| `LEXICON_LENS_DISABLED` | unset | `1` skips the lens |

`lexicon doctor` reports how often the lens was skipped in recent calls.

### Behavior

For each prompt, `hook --defer`:

1. Skips empty prompts, Claude Code's own system events, short
   steering chores ("ok continue"), and prompts that name a `lex-` id,
   since those are about the catalog itself.
2. Narrows the catalog to about 20 candidates by embedding similarity.
3. Has the lens pick from the candidates, with a confidence for each.
   If the top pick is below 0.7, the hook stays silent.
4. If Ollama is unreachable, the prototype cache is cold or the lens
   call fails, pauses matching for the session. `deliver` says so in
   one line, once per outage, and matching resumes by itself. Word
   scoring over the whole catalog (silent below 0.95) runs only when
   the lens is switched off on purpose.
5. Injects up to 3 patterns, each with its name, id, confidence and
   first canonical instance, and only when at least one of them has an
   `agent-instruction`. When the top two are within 0.15 of each other,
   the injection asks Claude to put one distinguishing question to the
   user instead of asserting a pick.

Every error path logs to `~/.claude/lexicon/hook.log` and exits
without output, so a broken lexicon never blocks a turn. Each call
appends timings to `metrics.jsonl` (read by `lexicon doctor`) and each
injection to `fires.jsonl`, both in `~/.claude/lexicon/`.

| Variable | Default | What it does |
|---|---|---|
| `LEXICON_HOOK_TOP_K` | `3` | patterns per injection (1–8) |
| `LEXICON_LENS_MIN_CONFIDENCE` | `0.7` | lens confidence below which the hook stays silent; `0` turns the check off |
| `LEXICON_HOOK_THRESHOLD` | `0.95` | word-score floor when the lens didn't run |
| `LEXICON_AMBIGUITY_GAP` | `0.15` | top-two gap below which the injection asks a question instead |
| `LEXICON_CONTEXT_TURNS` | `0` | also match on this many earlier user turns |
| `LEXICON_DELIVER_MAX_AGE_MS` | `1800000` | `deliver` drops a pending match older than this |
| `LEXICON_CAPTURE_PROMPTS` | unset | `1` stores the full prompt in `fires.jsonl`, not only a 120-character snippet |

### Test the hook

Without `--defer`, `lexicon hook` prints its injection straight away,
which is the easiest way to check a setup:

```bash
echo '{"prompt":"my manager keeps citing an outside consultant as the final word on our architecture","cwd":"/tmp","session_id":"test","hook_event_name":"UserPromptSubmit"}' \
  | LEXICON_ELEMENTS_DIR=$PWD/../elements go run ./cmd/lexicon hook
```

With the embeddings and the lens working, this prints
`hookSpecificOutput` JSON whose priority match is a consultant or
expert-authority pattern, with a lens confidence of 0.7 or more. No
output means the hook stayed silent or failed; the last lines of
`~/.claude/lexicon/hook.log` say which.

## Using lexicon from another Go project

`pkg/lexicon` is a stable, directly-callable API for the same pattern-
match scoring path `lexicon read`/`what-if` runs — for a sibling project
that wants to call this in-process instead of shelling out to the built
binary and parsing its JSON back out.

```go
import lexicon "github.com/justinstimatze/lexicon/render/pkg/lexicon"

corp, err := lexicon.LoadCorpus(renderDir) // load once, reuse across calls
// ...
result, err := corp.Score(ctx, passageText, lexicon.ReadOptions{TopK: 3})
for _, p := range result.Patterns {
    // p.ID, p.Name, p.Score, p.AgentInstruction, p.Adjacencies, ...
}
```

`lexicon.Read(ctx, renderDir, text, opts)` is a one-shot convenience
wrapper (`LoadCorpus` + `Score`) for a caller scoring a single passage
who doesn't need the `Corpus` afterward. Pass `NoLens: true` for a fully
local, lexical-only score with no network dependency.

Until this module is tagged and published, a consumer on the same
machine points at it directly in its own `go.mod`:

```
require github.com/justinstimatze/lexicon/render v0.0.0
replace github.com/justinstimatze/lexicon/render => /path/to/lexicon/render
```

## Design doc

`../render-function-design-v0.md` — multi-mode operation family,
GATE block spec, resolved design questions Q1-Q5.

## Concerns / known debt

`./CONCERNS.md` — known debt, no CI yet.
