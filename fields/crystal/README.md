# fields/crystal — crystal-project field layer (experiment)

A layer of field-native bricks over the transferable trunk in `elements/`.
Trunk atoms are moves that transfer across domains. Bricks here are
claims that do not transfer: a specific measured result, from a specific
crystal doc or commit, dated, plus the source's own stated open question
or limitation. The point of the layer is the binding between a brick and
the trunk atoms it instantiates, and the trace of frontier material
(recent papers on verifier-gated cascades and self-improving agents, plus
design notes from related projects) against trunk plus layer — looking for an old
open question meeting a new result, uncited by construction.

Not part of the public catalog. Never copied into `elements/`. Ids use
the trunk's `lex-` format only so the existing loader, embed gate, lens,
and `document-trace` can read the layer unchanged; location is what
separates the two.

Sources: crystal's own docs and commits — `THESIS.md`, `NEXT.md`, `PANEL_FINDINGS.md`,
`README.md`, `PROJECT_BRIEF.md`, and the `internal/step` reframe commit
(56978f5), which is newer than every one of those docs and not yet folded
into any of them.

## Brick schema

Loader-required fields are the trunk's. The extra keys are ignored by
the loader and read by the pilot's own scripts.

```yaml
id: lex-xxxxx                 # minted after review; file name matches
name: <headline claim, kebab-case, 14 words or fewer>
type-in: <situation|state|process|posture|frame|claim|question|composition|structure>
type-out: <state|process|posture|frame|claim|question|composition|structure|typology|warning>
_tier: atomic
status: under-review
field: crystal
source:
  doc: "<path or commit, e.g. docs/THESIS.md or internal/step (commit 56978f5)>"
  cite: "crystal, <doc title or commit subject>"
  date: "2026-07"             # YYYY-MM, the doc/commit's own date
claim: "<the doc's claim, one sentence, as stated>"
scope: "<the regime it was shown in: what corpus, what was measured, what was excluded and why>"
falsifier: "<the cheapest concrete observation that would kill it>"
open_question: "<the source's OWN stated open question, limitation, or next test — not
  your own critique of it. If no doc states one yet but one has been reported elsewhere,
  say so and attribute it as reported, not as a citable file quote.>"
later: ["<later result that narrowed or extended it>"]   # optional
bind_hints: ["<general move it instantiates, in plain words>"]  # no ids
binds: []                     # verified trunk ids, filled by the bind step
agent-instruction: "<mechanism in plain language: when to recognise it, why it happens per the source, what it predicts, where it stops. 3 to 6 sentences.>"
evokes: [<6 to 10 terms: named concepts, colloquial names, phrases from the source>]
lineage:
  - source: primary
    text: <slug>
    citation: "<full citation with doc name or commit>"
    quote: "<verbatim, 40 words or fewer, from the source text>"
canonical-instances:
  - "<the source's own real measurements, with numbers>"
critical-questions:
  - "<2 to 4 questions to ask before applying it>"
```

Rules: every quote verbatim from the source text. Canonical instances
are the source's real measurements, never invented. `bind_hints` are
prose; ids are never written from memory. Scope is the regime measured,
and a brick without a falsifier is not a brick. `open_question` is the
one new field relative to the ML-theory layer: crystal has caught its
own instruments manufacturing confidence more than once (see
`PANEL_FINDINGS.md`'s retraction table), so treat every brick's own
confidence the same way — one more instrument, not a verdict.

## Workflow

1. Plain-text copies of crystal's docs, kept outside the repo, are the sources.
2. Mine: one staging file per source, 3 to 5 bricks each, ids blank.
3. Mint ids, write `bricks/<id>.yaml`.
4. Bind: `bind.py` runs `document-trace` over each brick's claim plus
   mechanism as a two-passage document against the trunk, keeps the
   atoms the lens picks with confidence >= 0.6, and writes `binds:`
   (ids) and `bind_detail:` (confidence, evidence, why).
5. Trace: `document-trace` over frontier material with an elements dir
   that merges trunk and layer; read the empty cells, specifically
   uncited hits on `open_question` bricks.
