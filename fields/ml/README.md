# fields/ml — ML-theory field layer (experiment)

A layer of field-native bricks over the transferable trunk in `elements/`.
Trunk atoms are moves that transfer across domains. Bricks here are
claims that do not transfer: a specific result, in a specific regime,
from a specific paper, dated. The point of the layer is the binding
between a brick and the trunk atoms it instantiates, and the trace of
frontier papers against trunk plus layer.

Not part of the public catalog. Never copied into `elements/`. Ids use
the trunk's `lex-` format only so the existing loader, embed gate, lens,
and `document-trace` can read the layer unchanged; location is what
separates the two.

Sources: `papers.yaml`. Full texts are kept locally, outside the repo.

## Brick schema

Loader-required fields are the trunk's. The extra keys are ignored by
the loader and read by the pilot's own scripts.

```yaml
id: lex-xxxxx                 # minted after review; file name matches
name: <headline claim, kebab-case, 12 words or fewer>
type-in: <situation|state|process|posture|frame|claim|question|composition|structure>
type-out: <state|process|posture|frame|claim|question|composition|structure|typology|warning>
_tier: atomic
status: under-review
field: ml-theory
source:
  arxiv: "1812.11118"
  cite: "Belkin, Hsu, Ma, Mandal, PNAS 116(32), 2019"
  date: "2018-12"             # arXiv v1
claim: "<the paper's claim, one sentence, as stated>"
scope: "<the regime it was shown in: model class, data, assumptions>"
falsifier: "<the cheapest concrete observation that would kill it>"
later: ["<later result that narrowed or extended it>"]   # optional
bind_hints: ["<general move it instantiates, in plain words>"]  # no ids
binds: []                     # verified trunk ids, filled by the bind step
agent-instruction: "<mechanism in plain language: when to recognise it, why it happens per the paper, what it predicts, where it stops. 3 to 6 sentences.>"
evokes: [<6 to 10 terms: named phenomena, colloquial names, phrases from the paper>]
lineage:
  - source: primary
    text: <slug>
    citation: "<full citation with section or figure>"
    quote: "<verbatim, 40 words or fewer, with section or page>"
canonical-instances:
  - "<the paper's own experiments, real, with numbers>"
critical-questions:
  - "<2 to 4 questions to ask before applying it>"
```

Rules: every quote verbatim from the source text. Canonical instances
are the paper's real experiments, never invented. `bind_hints` are
prose; ids are never written from memory. Scope is the hypotheses, and
a brick without a falsifier is not a brick.

## Workflow

1. `papers.yaml` names the sources.
2. Mine: one staging file per paper, 3 to 5 bricks each, ids blank.
3. Mint ids, write `bricks/<id>.yaml`.
4. Bind: `bind.py` runs `document-trace` over each brick's claim plus
   mechanism as a two-passage document against the trunk, keeps the
   atoms the lens picks with confidence >= 0.6, and writes `binds:`
   (ids) and `bind_detail:` (confidence, evidence, why).
5. Trace: `document-trace` over the frontier papers with an elements dir
   that merges trunk and layer; read the empty cells.
