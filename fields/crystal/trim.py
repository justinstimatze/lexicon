#!/usr/bin/env python3
"""Trim a pdftotext sidecar to abstract+introduction and conclusion/discussion
for tracing: the first HEAD non-empty lines, plus the span from the last
Conclusion/Discussion/Limitations heading to References (at most TAIL lines).
Then drops boilerplate paragraphs: title/author blocks, tables of contents,
reviewer checklists, acknowledgments, reference lists, figure axis soup, and
stubs under eight words.
usage: trim.py <sidecar.txt> <out.txt> [HEAD=180] [TAIL=120]
"""
import re, sys

def spaced(word):
    # pdftotext renders small-caps headings with a space after the initial: "R EFERENCES"
    return r"\s?".join(re.escape(c) for c in word)

HEADING = re.compile(r"^\s*(\d+(\.\d+)*\.?\s+)?(%s|%s|%s)( and [A-Za-z ]+)?\s*$"
                     % (spaced("Conclusion") + "s?", spaced("Discussion"), spaced("Limitations")), re.I)
REFS = re.compile(r"^\s*(\d+\.?\s+)?(%s|%s)\s*$" % (spaced("References"), spaced("Bibliography")), re.I)
DROP_START = re.compile(r"^(\[\.\.\.\]\s*)?(\d+(\.\d+)*\.?\s+)?(%s|%s|%s|%s|%s|%s)\b"
                        % (spaced("Acknowledgments"), spaced("Acknowledgements"), spaced("Author Contributions"),
                           spaced("References"), spaced("Bibliography"), spaced("Disclosure of Funding")), re.I)
AUTHOR_CUES = re.compile(r"@|\bUniversit|\bInstitute\b|\bDepartment\b|arXiv:\d|\bCorrespondence\b|\bEqual contribution\b|[A-Za-z]\d{1,2}(,\d)*\s*,|[†∗♠♢♡]|\bDeepMind\b|\bResearch\b")
CHECKLIST = re.compile(r"Justification:|The answer NA means|Guidelines:|NeurIPS Paper Checklist", re.I)

def boilerplate(par, idx):
    words = par.split()
    if len(words) < 8:
        return "stub"
    if CHECKLIST.search(par):
        return "checklist"
    if par.count(". . .") >= 3 or par.count("....") >= 3:
        return "toc"
    if DROP_START.match(par):
        return "backmatter"
    digits = sum(c.isdigit() or c in " ." for c in par)
    if digits / max(len(par), 1) > 0.6:
        return "axis-soup"
    if idx == 0 and "abstract" not in par.lower() and len(AUTHOR_CUES.findall(par)) >= 2:
        return "title-block"
    return None

def main():
    src, dst = sys.argv[1], sys.argv[2]
    head_n = int(sys.argv[3]) if len(sys.argv) > 3 else 180
    tail_n = int(sys.argv[4]) if len(sys.argv) > 4 else 120
    raw = open(src, encoding="utf-8", errors="replace").read().split("\n")
    lines = [re.sub(r"\s+$", "", l) for l in raw]
    nonempty = [i for i, l in enumerate(lines) if l.strip()]
    head_end = nonempty[min(head_n, len(nonempty)) - 1] + 1
    head = lines[:head_end]
    starts = [i for i, l in enumerate(lines) if HEADING.match(l) and i > head_end]
    tail = []
    if starts:
        s = starts[-1]
        e = next((i for i in range(s, len(lines)) if REFS.match(lines[i])), len(lines))
        tail = [l for l in lines[s:e] if True][:tail_n]
    out = head + ["", "", "[...]", "", ""] + tail if tail else head
    # collapse pdftotext's hard-wrapped lines into paragraphs: blank line = break
    paras, cur = [], []
    for l in out:
        if l.strip():
            cur.append(l.strip())
        elif cur:
            paras.append(" ".join(cur)); cur = []
    if cur: paras.append(" ".join(cur))
    kept, dropped, in_refs = [], {}, False
    for i, par in enumerate(paras):
        why = boilerplate(par, i)
        if why == "backmatter" and re.match(r"^(\[\.\.\.\]\s*)?(\d+\.?\s+)?(R\s?eferences|B\s?ibliography)", par, re.I):
            in_refs = True
        if in_refs:
            why = why or "after-references"
        if why:
            dropped[why] = dropped.get(why, 0) + 1
        else:
            kept.append(par)
    open(dst, "w", encoding="utf-8").write("\n\n".join(kept) + "\n")
    drop_s = ", ".join(f"{k} {v}" for k, v in sorted(dropped.items()))
    print(f"{src.split('/')[-1]}: head {len(head)} lines, tail {len(tail)} lines, {len(paras)} paragraphs, kept {len(kept)}" + (f" (dropped: {drop_s})" if dropped else ""))

if __name__ == "__main__":
    main()
