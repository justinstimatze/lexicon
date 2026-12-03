# Changelog

Releases are git tags; the tag is the only version string. Earlier tags
(v0.1.2 through v0.1.5, all 2026-08-31) predate this file and were
Pages deploys of the web app with no separate notes.

## v0.3.0 — 2026-12-02

### Added

- **Map tab**: the catalog grouped the way a vocabulary is, in families,
  then groups, then clusters, built from the links between entries
  rather than their topics. The layering is frozen in
  `docs/superchunks.json` with hand-written names, and `lexicon
  superchunks` places new atoms into it by a vote of their linked
  neighbours. Filters and open groups live in the URL.
- **Scale tab and `part-count`**: every active atom says how many
  parties its mechanism needs (one mind, two, a group, a population),
  and the Scale tab lays the catalog out by that size.
- **`detached:`** on every active atom: the mechanism retold as an
  outside observer would see it, with roles only and no motive or blame.
  The atom card leads with it, and `read` returns it.
- **`lexicon --version`**, from the git tag (`make install` bakes it in;
  a plain `go install` reports the module version or VCS revision).
- About 100 new atoms from new primary sources and a group-scale mining
  pass, plus ML-theory and crystal field layers.

### Changed

- **Matching fails closed.** When the embedding host is unreachable, or
  the lens fails or finds nothing relevant, the hook stays silent and
  says so once per outage, and `read` and MCP's `lexicon_read` return no
  patterns, with `mode: "none"` and a `degraded_reason`. Before, all
  three fell back to word matching, which in a cold read returned
  unrelated patterns for every passage with the host down. Word matching
  now runs only with `--no-lens`, `LEXICON_LENS_DISABLED` or no API key,
  reported as `mode: "lexical"`.
- `read` reports which path chose its patterns (`mode`: `embed+lens`,
  `lens`, `lexical`, `none`), and waits up to 30 s for the embedding
  host instead of 6 s, since it is off any keystroke path.
- The lens answers through a forced strict tool call, so its output
  shape is enforced by the API instead of parsed out of free text.
- `LEXICON_OLLAMA_URL` takes a list of fallback hosts, and the embed
  gate fails fast when a host is off.
- The prototype cache is a streamed float32 gob: the hook's memory went
  from about 530 MB to 160 MB and its embed step from about 10 s to 3.5 s.
- Render's models moved to Sonnet 5.5 and Haiku 5.5.

### Fixed

- Frame-status labels (navigational, mixed, constitutive) had matched
  nothing since the id renumbering, because the register was keyed on
  old ids and read from a gitignored file. It is now embedded in the
  binary under current ids, so constitutive atoms are down-weighted
  again and `read` labels them.
- Phone layout: the tabs wrap instead of being cut off, and the Map
  lists its families by name under the share bar.

## v0.2.0 — 2026-09-07

### Added

- **Trace tab** in the web app: five public-domain texts (Federalist
  No. 10, Common Sense, A Modest Proposal, the Gettysburg Address, the
  Cross of Gold speech) read passage by passage against the whole
  catalog. Three coordinated columns: the text with the words that
  carry each match marked in place, a panel for the selected passage
  (pattern, confidence, one sentence on why, where else it fires), and
  a graph of the passage's neighbourhood or an arc diagram of the whole
  text where every dot is one pattern firing in one passage. Selection
  lives in the URL.
- **`lexicon document-trace`**, the precompute behind that tab. Each
  passage is judged by a passage-specific lens that returns a
  confidence, a verbatim evidence span, and a one-sentence why per
  pick; ranking is by confidence alone, a passage may carry nothing,
  and there is no keyword fallback. Each passage is judged against two
  embed-gate pools (50 and 80 candidates) and the picks are merged by
  agreement. `-reanchor` re-locates quotes in an existing output and
  `-merge` folds outputs, neither needing an API call.
- **Catalog loading with progress.** The web app fetches the catalog as
  a JSON asset with a progress bar instead of bundling it into a JS
  chunk, and says what it is waiting on.
- This changelog.

### Changed

- **`lexicon read` and the MCP `lexicon_read` tool** no longer apply the
  name-token keyword boost once the lens has ranked candidates. The
  boost predates the lens and was letting a word collision outrank the
  lens's own confidence; it still applies on the no-lens path, where it
  is the only signal. Every consumer's ranking changes with this.
- The hook lens prompt's JSON example uses placeholder ids rather than
  live atom ids, which a model could echo into a pick.
- The embed gate keeps its parsed prototype file in memory for the
  process instead of re-reading it on every call.
- The Greene power-tactics label (`lex-ppm3j`) now says what the family
  is for: recognizing a catalog tactic in deployment is evidence about
  the deployer, and the tell is legibility.
- `scripts/build-web.sh` never regenerates the Trace data on its own;
  the committed file ships unless `LEXICON_REGEN_TRACE=1`.

### Corpus

- 3696 → 3983 atoms since v0.1.5, across roughly ninety mining and
  promotion passes: Lakoff's *Moral Politics* chapter by chapter, Réti's
  *Modern Ideas in Chess*, *The Dictator's Handbook*, Altshuller,
  Merton's strain typology, the Arthashastra's weak-king section and the
  Thirty-Six Stratagems as molecules, Arrow's theorem and Sen's liberal
  paradox as molecules, Boyd, Chomsky on Skinner, and a run of
  experience-design sources (Es Devlin, Mars College, the Latitude
  Society, Wasteland Weekend).
