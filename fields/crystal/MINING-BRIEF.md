# Mining brief: one crystal source into 3 to 5 bricks

You are mining one crystal-project source (a doc or a commit) into "bricks"
for a field layer that sits on top of lexicon (a corpus of ~4000 transferable
reasoning patterns, "atoms"). A brick is a field-specific unit: a general
move times a citable field object. Each brick carries one claim, its scope,
the cheapest falsifier, the source's OWN stated open question or limitation,
and the verbatim quotes that ground it. Bricks are NOT copied into the trunk;
they live in `fields/crystal/bricks/` and get bound to trunk atoms later by a
separate step.

crystal is a project measuring which parts of agentic coding work can
be mechanically substituted (a rule, a cheaper model, a deterministic check)
versus which parts genuinely need judgment. It has caught its own measuring
instruments manufacturing false confidence more than once — see
crystal's `docs/PANEL_FINDINGS.md` for two retracted headline numbers.
Read every claim with that history in mind: state the scope precisely, don't
round a ceiling up into a result.

## Read

1. `fields/crystal/EXEMPLAR.yaml` — the exact
   target shape and register (read it first, all of it). It is itself mined
   from the freshest source below, so it also tells you what to prioritize.
2. The source's plain text, `<SLUG>.txt`
   (read the whole thing).
3. The assemble checker at `fields/crystal/assemble.py`
   (lines 1-40 and the `check` function) — it is what accepts or rejects your work.

## Sources and what's live in each

- `crystal-step-reframe-commit` (commit 56978f5, 2026-07): the freshest and
  most important source. Reframes the whole project's unit of measurement
  from the tool call's output (deterministic, uninteresting) to the model's
  next move (a step: visible state after call k -> the model's call k+1).
  Carries real numbers (588 transcripts / 362,074 steps; 30.5% shiftable
  ceiling; Grep->Read 82% shiftable vs Bash->Bash 78% authored) and an
  explicit anti-overclaim caveat ("shiftable is a ceiling, not a result").
  This is short (35 lines) — mine it carefully, 3-4 bricks, and don't pad.
- `crystal-thesis`, `crystal-next`, `crystal-readme`, `crystal-project-brief`
  (all dated 2026-06, a month BEFORE the step-reframe commit): the standing
  architecture — verifier-gated cascades, cheapest-first test ladders, a
  demote/recover lattice inequality. Real and durable in parts, but written
  before the step reframe and centered on a tool-call/rule framing the
  project has since moved past. Mine the parts that are still load-bearing
  claims (a measured lattice bound, a named mechanism that still holds), and
  if a passage's framing looks superseded by the step-reframe commit, either
  skip it or note the tension in `open_question` rather than minting it as
  settled.
- `crystal-panel-findings` (2026-06): a retraction table — two headline
  numbers ("~90,000x vs Haiku", "g=0.77 deterministic coverage") that were
  each walked back after re-measurement. This is prime material for a brick
  about the failure mode itself (a benchmark number that conflates two
  different regimes; an in-sample fit read as generalizing) — the retraction
  is the finding, not a footnote to route around.

## Write

One file: `<STAGING_DIR>/<SLUG>.yaml` with a top-level `bricks:` list of 3 to
5 brick mappings. Each brick has every key the exemplar has except `id`
(omit it; ids are minted later) and `binds` (omit it or leave `[]`). Keys, in
the exemplar's order: name, type-in, type-out, _tier, status, field, source,
claim, scope, falsifier, open_question, later (optional), bind_hints,
agent-instruction, evokes, lineage, canonical-instances, critical-questions.

Rules the checker enforces:
- type-in is one of: situation, state, process, posture, frame, claim, question,
  composition, structure. type-out is one of: state, process, posture, frame,
  claim, question, composition, structure, typology, warning.
- `_tier: atomic`, `status: under-review`, `field: crystal`.
- `source:` has `doc` (a path or "internal/step (commit 56978f5)" style
  reference), `cite` (crystal, doc title or commit subject), `date` (YYYY-MM,
  the source's own date — 2026-06 for the docs, 2026-07 for the commit).
- Every lineage `quote` must be VERBATIM from the source text, at most 40 words,
  and may end with a parenthetical locator like "(Sec. 3)" or a heading name,
  which the checker strips before matching. Copy-paste from the source text; do
  not retype from memory. The checker normalizes quotes/dashes/whitespace and
  lowercases, nothing else.
- `lineage[].text` is the slug given to you exactly (e.g.
  `crystal-step-reframe-commit`).
- Never write a `lex-xxxxx`-style id anywhere. Never write "Hypothetical:" in
  canonical-instances — every canonical instance must be a real measurement
  or named event from the source (a number, a named fix, a specific test).
- name: kebab-case, at most 14 words, the headline claim only. Qualifiers go
  in agent-instruction.
- `open_question` is the source's OWN stated open question, limitation, or
  named next test — never your own critique of the claim. If the source is
  silent and you genuinely have nothing to put here, say so plainly in one
  sentence rather than inventing one; assemble.py currently requires the key
  be non-empty, so an honest "not stated in this source" beats a fabricated
  question, but prefer finding a real one — most of these sources state one.

## What makes a good brick

- The claim is one specific, falsifiable thing the source establishes,
  stated so a reader who never saw the source could check it. Not a summary.
- scope says exactly what was measured and what was excluded (a corpus size,
  a specific exclusion like "the model's own stated intent," a stack).
  falsifier is the cheapest concrete check that would refute it.
- bind_hints are 2-4 short phrases naming the GENERAL move the claim is an
  instance of, in field-neutral words ("redefining the unit of measurement
  once the old one turns out to be deterministic," "excluding an actor's own
  stated intent from the evidence used to judge it"). These are what lets
  the brick link to trunk atoms from other fields.
- agent-instruction: when to recognize this, what the mechanism is, where it
  stops applying. Plain prose, second person is fine.
- evokes: 6-10 terms someone working on this project would use to reach this
  idea, including named mechanisms (a fix, a metric, a lattice bound), not
  restatements of the name.
- Prefer claims that connect to other domains (a bridge: measurement design,
  overclaim-correction, unit-of-analysis choice) over claims that only matter
  inside crystal's own stack.

## Check before you finish

Run, from the repo root:
    python3 fields/crystal/assemble.py <STAGING_DIR>
It prints ok/ERR per brick with reasons. Fix every ERR (most are quotes that
are not verbatim: go back to the source text and copy the exact span). Finish
only when every brick prints ok. Report the final checker output and one
line per brick (name + the claim in ten words).
