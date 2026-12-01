#!/usr/bin/env python3
"""Assemble mined bricks: validate, verify quotes against sidecars, mint ids.

usage: assemble.py <staging_dir> [--write]
Reads every <staging_dir>/*.yaml (top-level `bricks:` list), checks each
brick, and with --write mints an id and writes fields/crystal/bricks/<id>.yaml.
Without --write it only reports.
"""
import glob, os, random, re, sys, yaml

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
BRICKS = os.path.join(ROOT, "fields", "crystal", "bricks")
REFS = os.path.join(ROOT, "refs", "crystal")
ELEMENTS = os.path.join(ROOT, "elements")
ALPHABET = "23456789abcdefghjkmnpqrstuvwxyz"
TYPE_BOTH = {"state", "process", "posture", "frame", "claim", "question", "composition", "structure"}
TYPE_IN = TYPE_BOTH | {"situation"}
TYPE_OUT = TYPE_BOTH | {"typology", "warning"}
REQUIRED = ["name", "type-in", "type-out", "_tier", "status", "field", "source", "claim", "scope",
            "falsifier", "open_question", "bind_hints", "agent-instruction", "evokes", "lineage",
            "canonical-instances", "critical-questions"]

def norm(s):
    s = s.replace("’", "'").replace("‘", "'").replace("“", '"').replace("”", '"')
    s = s.replace("–", "-").replace("—", "-").replace("ﬁ", "fi").replace("ﬂ", "fl")
    return re.sub(r"\s+", " ", s).strip().lower()

def sidecar_text(slug):
    p = os.path.join(REFS, slug + ".txt")
    return norm(open(p, encoding="utf-8", errors="replace").read()) if os.path.exists(p) else None

def existing_ids():
    ids = set()
    for d in (ELEMENTS, BRICKS):
        for f in glob.glob(os.path.join(d, "lex-*.yaml")):
            ids.add(os.path.basename(f)[:-5])
    return ids

def mint(taken):
    while True:
        i = "lex-" + "".join(random.choice(ALPHABET) for _ in range(5))
        if i not in taken:
            taken.add(i)
            return i

TRAIL = re.compile(r"\s*\((?:abstract|sec(?:tion)?|§|fig(?:ure)?|table|thm|theorem|p\.|pp\.|appendix|intro)[^)]*\)\s*$", re.I)

def check(b, slug, text):
    errs = []
    for k in REQUIRED:
        if k not in b or b[k] in (None, "", []):
            errs.append(f"missing {k}")
    if b.get("type-in") not in TYPE_IN: errs.append(f"type-in {b.get('type-in')!r}")
    if b.get("type-out") not in TYPE_OUT: errs.append(f"type-out {b.get('type-out')!r}")
    if b.get("binds"): errs.append("binds must be empty at mining time")
    blob = yaml.dump(b)
    for m in set(re.findall(r"lex-[2-9a-hj-km-np-z]{5}", blob)) - {"lex-xxxxx"}:
        errs.append(f"id written from memory: {m}")
    for ln in b.get("lineage") or []:
        q = TRAIL.sub("", ln.get("quote", "") or "")
        if len(q.split()) > 40: errs.append("quote over 40 words")
        if text is not None and norm(q) not in text:
            errs.append(f"quote not verbatim: {q[:60]!r}")
    for ci in b.get("canonical-instances") or []:
        if str(ci).lower().startswith("hypothetical"): errs.append("hypothetical canonical instance")
    if len((b.get("name") or "").split("-")) > 14: errs.append("name over 14 words")
    return errs

def main():
    staging = sys.argv[1]
    write = "--write" in sys.argv
    taken = existing_ids()
    total = ok = 0
    for f in sorted(glob.glob(os.path.join(staging, "*.yaml"))):
        slug = os.path.basename(f)[:-5]
        text = sidecar_text(slug)
        try:
            doc = yaml.safe_load(open(f, encoding="utf-8"))
        except Exception as e:
            print(f"{slug}: YAML error: {e}"); continue
        bricks = (doc or {}).get("bricks") or []
        print(f"== {slug}: {len(bricks)} bricks" + ("" if text else "  (no sidecar; quotes unchecked)"))
        for b in bricks:
            total += 1
            errs = check(b, slug, text)
            print(f"  {'ok ' if not errs else 'ERR'} {b.get('name')}")
            for e in errs: print(f"       - {e}")
            if not errs:
                ok += 1
                if write:
                    b["id"] = mint(taken)
                    b.setdefault("binds", [])
                    out = os.path.join(BRICKS, b["id"] + ".yaml")
                    with open(out, "w", encoding="utf-8") as fh:
                        yaml.safe_dump(b, fh, sort_keys=False, allow_unicode=True, width=1000)
                    print(f"       -> {os.path.relpath(out, ROOT)}")
    print(f"\n{ok}/{total} bricks pass" + (" (written)" if write else ""))

if __name__ == "__main__":
    main()
