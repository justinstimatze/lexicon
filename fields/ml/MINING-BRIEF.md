# Mining brief: one ML-theory paper into 3 to 5 bricks

You are mining one paper into "bricks" for a field layer that sits on top of
lexicon (a corpus of ~4000 transferable reasoning patterns, "atoms"). A brick is
a field-specific unit: a general move times a citable field object. Each brick
carries one claim from the paper, its scope, the cheapest falsifier, and the
verbatim quotes that ground it. Bricks are NOT copied into the trunk; they live
in `fields/ml/bricks/` and get bound to trunk atoms later by a separate step.

## Read

1. `fields/ml/EXEMPLAR.yaml` — the exact target
   shape and register (read it first, all of it).
2. The paper's plain text, `<SLUG>.txt`
   (read the whole thing; it is converted from PDF, so headings may be spaced like
   "R EFERENCES" and ligatures may be odd).
3. The assemble checker at `fields/ml/assemble.py`
   (lines 1-40 and the `check` function) — it is what accepts or rejects your work.

## Write

One file: `<STAGING_DIR>/<SLUG>.yaml` with a top-level `bricks:` list of 3 to 5
brick mappings. Each brick has every key the exemplar has except `id` (omit it;
ids are minted later) and `binds` (omit it or leave `[]`). Keys, in the exemplar's
order: name, type-in, type-out, _tier, status, field, source, claim, scope,
falsifier, later (optional), bind_hints, agent-instruction, evokes, lineage,
canonical-instances, critical-questions.

Rules the checker enforces:
- type-in is one of: situation, state, process, posture, frame, claim, question,
  composition, structure. type-out is one of: state, process, posture, frame,
  claim, question, composition, structure, typology, warning.
- `_tier: atomic`, `status: under-review`, `field: ml-theory`.
- `source:` has `arxiv` (the id as a quoted string; for a non-arXiv paper use the
  doi string given to you), `cite` (authors, title, venue, year), `date` (YYYY-MM).
- Every lineage `quote` must be VERBATIM from the source text, at most 40 words, and
  may end with a parenthetical locator like "(abstract)" or "(Sec. 3)" which the
  checker strips before matching. Copy-paste from the source text; do not retype from
  memory. The checker normalizes quotes/dashes/ligatures/whitespace and lowercases,
  nothing else. If a sentence is broken across a page header in the source text, pick
  a different sentence.
- `lineage[].text` is the slug given to you, lowercased (e.g. `hahn-2020-self-attention-limits`).
- Never write a `lex-xxxxx`-style id anywhere. Never write "Hypothetical:" in
  canonical-instances — every canonical instance must be a real, specific thing
  from the paper (a named experiment, theorem, figure, table, dataset, number).
- name: kebab-case, at most 14 words, the headline claim only. Qualifiers go in
  agent-instruction.

## What makes a good brick

- The claim is one specific, falsifiable thing the paper establishes, stated so a
  reader who never saw the paper could check it. Not a summary of the paper.
- scope says exactly where it was shown (which model family, dataset, regime,
  assumptions). falsifier is the cheapest experiment or proof that would refute
  it, with a rough cost ("an afternoon on one GPU", "a two-page argument").
- bind_hints are 2-4 short phrases naming the GENERAL move the claim is an
  instance of, in field-neutral words ("a worst-case bound that ignores the
  distribution", "a proxy that improves while the target degrades"). These are
  what lets the brick link to trunk atoms from other fields.
- agent-instruction: when to recognize this, what the mechanism is, where it
  stops applying. Plain prose, second person is fine.
- evokes: 6-10 terms someone in the field would use to reach this idea, including
  named objects (an algorithm, a theorem, a benchmark), not restatements of the name.
- Prefer claims that connect to other subfields (a bridge) over claims that only
  matter inside this paper's setting. If the paper's main result is a bridge
  (privacy <-> online learnability, complexity class <-> architecture), make that
  the first brick.

## Check before you finish

Run, from the repo root:
    python3 fields/ml/assemble.py <STAGING_DIR>
It prints ok/ERR per brick with reasons. Fix every ERR (most are quotes that are
not verbatim: go back to the source text and copy the exact span). Finish only when
every brick prints ok. Report the final checker output and one line per brick
(name + the claim in ten words).
