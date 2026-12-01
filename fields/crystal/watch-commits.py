#!/usr/bin/env python3
"""Flag crystal commits newer than every tracked doc's own last-touch date —
a cheap, mechanical proxy for "not yet reflected anywhere," not a semantic
check. Surfaces candidates for a human mining pass; never mines on its own.

usage: watch-commits.py
State (last commit seen) persists in .watch-state.json next to this script.
"""
import json, os, subprocess, sys

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
# a crystal checkout beside this repo, unless CRYSTAL_REPO points elsewhere
CRYSTAL = os.environ.get("CRYSTAL_REPO") or os.path.join(os.path.dirname(ROOT), "crystal")
STATE = os.path.join(os.path.dirname(os.path.abspath(__file__)), ".watch-state.json")
TRACKED = ["README.md", "PROJECT_BRIEF.md"] + [
    f"docs/{f}" for f in sorted(os.listdir(os.path.join(CRYSTAL, "docs")))
    if f.endswith(".md")
]

def git_date(path):
    out = subprocess.run(
        ["git", "-C", CRYSTAL, "log", "-1", "--format=%ad", "--date=iso-strict", "--", path],
        capture_output=True, text=True).stdout.strip()
    return out or None

def main():
    state = json.load(open(STATE)) if os.path.exists(STATE) else {"last_commit": None}

    doc_dates = {d: git_date(d) for d in TRACKED if os.path.exists(os.path.join(CRYSTAL, d))}
    missing = [d for d in TRACKED if d not in doc_dates]
    if missing:
        print(f"warning: {len(missing)} tracked doc(s) have no git history yet: {', '.join(missing)}", file=sys.stderr)
    newest_doc_date = max(doc_dates.values())

    log_cmd = ["git", "-C", CRYSTAL, "log", "--format=%H|%ad|%s", "--date=iso-strict"]
    log_cmd += [f"{state['last_commit']}..HEAD"] if state["last_commit"] else ["-50"]
    lines = subprocess.run(log_cmd, capture_output=True, text=True).stdout.strip().splitlines()

    candidates = []
    for ln in lines:
        h, date, subj = ln.split("|", 2)
        if date > newest_doc_date:
            candidates.append((h[:8], date, subj))

    print(f"newest tracked doc: {newest_doc_date}  ({len(doc_dates)} docs checked)")
    if not candidates:
        print("no commits postdate every tracked doc — nothing flagged.")
    else:
        print(f"{len(candidates)} commit(s) postdate ALL tracked docs:\n")
        for h, date, subj in candidates:
            print(f"  {h}  {date[:10]}  {subj}")
        print("\nnot a semantic check — a commit can postdate every doc and still be trivial")
        print("(a typo fix, a dependency bump). Read the list, decide what's mining-worthy.")

    if lines:
        json.dump({"last_commit": lines[0].split("|", 1)[0]}, open(STATE, "w"))
    print(f"\nstate saved: next run only checks commits after {lines[0][:8] if lines else state['last_commit']}")

if __name__ == "__main__":
    main()
