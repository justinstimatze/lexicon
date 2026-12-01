#!/usr/bin/env python3
"""Explain why verify-quotes.py flagged a span: noise in the source text, or a real edit in the atom.

For each span the checker flags, cover it with maximal word runs (3+ words) found in the source, then
report two things:

  GAP   atom words no run covers: a reworded or invented phrase, or OCR damage in the source.
  JUMP  two consecutive runs that are not contiguous in the source: a splice, or a skip with no "...".
        Runs are placed by a shortest path over every occurrence of each run, so a common phrase that
        also appears elsewhere in the book does not cause a false jump. A skip passes only when the
        skipped source text is digits (page and footnote numbers) or a string of 5+ letters that
        recurs 3+ times in the book (a running head). Any other skipped letters are a JUMP, however
        short: a silently dropped "not" is two letters.
        TIGHT marks a jump whose runs are back-to-back in the atom, so the atom deleted source text
        without changing any of its own words.

Spans are already split at "..." and [glosses] by the checker, so a disclosed skip never reaches this.
Before trusting a clean result on a new source, replay a synthetic edit (copy an atom, delete one
word mid-quote, probe the copy) to see that the probe still catches it.

usage: quote-splice-probe.py <atom-id>...      (or pass ids on stdin with "-")
"""
import importlib.util
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
spec = importlib.util.spec_from_file_location("vq", os.path.join(ROOT, "scripts", "verify-quotes.py"))
vq = importlib.util.module_from_spec(spec)
spec.loader.exec_module(vq)
vq.OCR_ENABLED = False

WIN = 160          # max despaced chars a skip may span and still pass as page furniture
MIN_RUN = 3        # shortest word run that counts as a match


def D(s):
    return vq.despace(vq.norm(s))


def runs_of(words, sf):
    """Greedy maximal runs. Returns (runs, gaps): runs are (start, end, despaced text)."""
    runs, gaps, cur, i = [], [], [], 0
    while i < len(words):
        k = i
        while k < len(words) and D(" ".join(words[i:k + 1])) in sf:
            k += 1
        if k - i >= MIN_RUN:
            if cur:
                gaps.append(" ".join(cur)); cur = []
            runs.append((i, k, D(" ".join(words[i:k]))))
            i = k
        else:
            cur.append(words[i]); i += 1
    if cur:
        gaps.append(" ".join(cur))
    return runs, gaps


def jumps_of(words, runs, sf):
    def occ(t):
        out, p = [], sf.find(t)
        while p >= 0 and len(out) < 300:
            out.append(p); p = sf.find(t, p + 1)
        return out

    memo = {}

    def ok(p, L, q):
        off = q - (p + L)
        if off < 0 or off > WIN:
            return False
        if off == 0:
            return True
        chunk = sf[p + L:q]
        if chunk not in memo:
            bare = re.sub(r"[0-9]+", "", chunk)
            memo[chunk] = (not bare) or (len(bare) >= 5 and sf.count(bare) >= 3)
        return memo[chunk]

    occs = [occ(t) for _, _, t in runs]
    best, back = [(0, None)] * len(occs[0]), []
    for r in range(1, len(runs)):
        L = len(runs[r - 1][2]); nb, bk = [], []
        for q in occs[r]:
            c, arg = min((best[j][0] + (0 if ok(p, L, q) else 1), j) for j, p in enumerate(occs[r - 1]))
            nb.append((c, arg)); bk.append(arg)
        best = nb; back.append(bk)
    j = min(range(len(best)), key=lambda x: best[x][0])
    if best[j][0] == 0:
        return []
    path = [j]
    for bk in reversed(back):
        path.append(bk[path[-1]])
    path.reverse()
    js = []
    for r in range(1, len(runs)):
        p, q = occs[r - 1][path[r - 1]], occs[r][path[r]]; L = len(runs[r - 1][2])
        if not ok(p, L, q):
            off = q - (p + L)
            js.append([r, off, True, sf[p + L:q][:90] if 0 < off <= 400 else "", runs[r - 1][1] == runs[r][0]])
    # A short run placed far away with the next run bouncing straight back is one local glitch
    # (two OCR breaks close together), not a splice.
    for x in range(len(js) - 1):
        r, off = js[x][:2]; r2, off2 = js[x + 1][:2]
        if r2 == r + 1 and abs(off + off2 + len(runs[r][2])) <= WIN + len(runs[r][2]) and runs[r][1] - runs[r][0] < 8:
            js[x][2] = js[x + 1][2] = False
    out = []
    for r, off, keep, skipped, tight in js:
        if keep:
            a = runs[r][0]
            out.append(f"   JUMP before word {a}: ...{' '.join(words[max(0, a - 6):a])} || {' '.join(words[a:a + 6])}"
                       f"  ({off:+d} chars){' TIGHT' if tight else ''}{(' skips: ' + skipped) if skipped else ''}")
    return out


def main(ids):
    idx = vq.build_ref_index()
    srcs = {}
    for aid in ids:
        d = vq.load_atom(os.path.join(ROOT, "elements", aid + ".yaml"))
        flagged, *_ = vq.check_atom(d, idx)
        for ref, bad, kind in flagged:
            if kind == "between":
                continue
            rn = ref.split("  (")[0]
            if rn not in srcs:
                hits = vq.glob.glob(os.path.join(ROOT, "refs", "**", rn), recursive=True)
                srcs[rn] = vq.despace(vq.norm(vq.extract(hits[0], ocr=False), is_source=True)) if hits else None
            sf = srcs[rn]
            words = bad.split()
            print(f"{aid} [{kind}] vs {rn} ({len(words)}w): {bad[:90]}")
            if not sf:
                print("   (source not on disk)"); continue
            runs, gaps = runs_of(words, sf)
            for g in gaps:
                print(f"   GAP: {g[:120]}")
            if len(runs) >= 2:
                for line in jumps_of(words, runs, sf):
                    print(line)
            if not gaps and (len(runs) < 2 or not jumps_of(words, runs, sf)):
                print("   clean: every word covered, runs contiguous (source-side noise)")


if __name__ == "__main__":
    args = sys.argv[1:]
    if args == ["-"]:
        args = sys.stdin.read().split()
    if not args:
        sys.exit(__doc__)
    main(args)
