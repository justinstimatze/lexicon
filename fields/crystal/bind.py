#!/usr/bin/env python3
"""Bind step: treat each brick's claim plus mechanism as a passage and run
`lexicon document-trace` over all of them against the trunk. The trace's
passage lens returns, per brick, up to three trunk atoms with a lens
confidence, an evidence span, and a one-line why, or nothing. Hits are
written into each brick's `binds:` (ids) and `bind_detail:`.

usage: bind.py [--min-conf 0.6] [--candidates 50] [--workers 2]
Runs from render/ so the API key in render/.env is loaded by the binary.
Needs ollama up for the embed gate.
"""
import glob, json, os, subprocess, sys, yaml

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
RENDER = os.path.join(ROOT, "render")
BRICKS = os.path.join(ROOT, "fields", "crystal", "bricks")
ELEMENTS = os.path.join(ROOT, "elements")
WORK = os.environ.get("BIND_WORKDIR") or os.path.join(ROOT, "fields", "crystal", ".bind")

def arg(name, default):
    a = sys.argv
    return a[a.index(name) + 1] if name in a else default

def main():
    min_conf = float(arg("--min-conf", "0.6"))
    candidates = arg("--candidates", "50")
    workers = arg("--workers", "2")
    os.makedirs(WORK, exist_ok=True)
    only = [x for x in arg("--only", "").split(",") if x]
    rewrite = "--rewrite" in sys.argv  # re-apply an existing trace.json, no document-trace run
    files = sorted(glob.glob(os.path.join(BRICKS, "lex-*.yaml")))
    if only:
        files = [f for f in files if os.path.basename(f)[:-5] in only]
    bricks = {}
    docs = []
    for f in files:
        b = yaml.safe_load(open(f, encoding="utf-8"))
        bricks[b["id"]] = (f, b)
        tf = os.path.join(WORK, b["id"] + ".txt")
        with open(tf, "w", encoding="utf-8") as fh:
            fh.write(f"{b['claim']}\n\n{b['agent-instruction']}\n")
        docs.append({"id": b["id"], "title": b["name"], "author": b["source"]["cite"],
                     "year": int(str(b["source"]["date"])[:4]),
                     "source_url": "crystal:" + str(b["source"].get("doc") or b["source"].get("arxiv", "")),
                     "text_file": b["id"] + ".txt"})
    manifest = os.path.join(WORK, "manifest.json")
    json.dump({"documents": docs}, open(manifest, "w"), indent=1)
    out = os.path.join(WORK, "trace.json" if not only else "trace-only.json")
    env = dict(os.environ)
    env.setdefault("LEXICON_EMBED_GATE_BUDGET_MS", "60000")
    env.setdefault("LEXICON_LENS_TIMEOUT_MS", "90000")
    cmd = [os.path.join(RENDER, "lexicon"), "document-trace", "-manifest", manifest, "-out", out,
           "-candidates", candidates, "-min-confidence", str(min_conf), "-single-floor", str(min_conf),
           "-min-words", "1", "-workers", workers]
    if not rewrite:
        print("running:", " ".join(cmd), flush=True)
        r = subprocess.run(cmd, cwd=RENDER, env=env, text=True, capture_output=True)
        sys.stderr.write(r.stderr[-4000:])
        if r.returncode != 0:
            print("document-trace failed", r.returncode, flush=True); sys.exit(1)
    trace = json.load(open(out))
    n_bound = n_hits = 0
    for d in trace["documents"]:
        f, b = bricks[d["id"]]
        # The claim and the mechanism are traced as two passages, so one atom
        # can be picked twice; keep the higher-confidence pick and count passages.
        best = {}
        for h in d.get("hits", []):
            exists = os.path.exists(os.path.join(ELEMENTS, h["atom_id"] + ".yaml"))
            if not exists:
                continue
            cur = best.get(h["atom_id"])
            if cur is None or h["confidence"] > cur["confidence"]:
                best[h["atom_id"]] = {"id": h["atom_id"], "name": h["name"], "tier": h.get("tier"),
                                      "confidence": h["confidence"], "why": h.get("why", ""),
                                      "evidence": h.get("evidence", ""), "gate_rank": h.get("gate_rank"),
                                      "passages": (cur or {}).get("passages", 0) + 1}
            else:
                cur["passages"] += 1
        detail = sorted(best.values(), key=lambda x: -x["confidence"])
        b["binds"] = [x["id"] for x in detail]
        b["bind_detail"] = detail
        untraced = [c for c in d.get("chunks", []) if not c.get("traced", True)]
        if untraced:
            b["bind_note"] = untraced[0].get("trace_note", "untraced")
        else:
            b.pop("bind_note", None)
        with open(f, "w", encoding="utf-8") as fh:
            yaml.safe_dump(b, fh, sort_keys=False, allow_unicode=True, width=1000)
        n_hits += len(detail); n_bound += bool(detail)
        print(f"{b['id']}  {len(detail)} binds  " + "; ".join(f"{x['id']}@{x['confidence']:.2f} {x['name'][:44]}" for x in detail), flush=True)
    print(f"\n{n_bound}/{len(files)} bricks bound, {n_hits} binds total", flush=True)

if __name__ == "__main__":
    main()
