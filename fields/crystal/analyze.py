"""Summarize a document-trace run: per-paper hit table, most-hit atoms, brick fires, empty cells.
usage: analyze.py [trace.json] [out.md]   (trace defaults to fields/crystal/.trace/trace.json; no out.md prints)
"""
import json, glob, os, collections, sys
ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
args = [a for a in sys.argv[1:]]
TRACE = next((a for a in args if a.endswith(".json")), os.path.join(ROOT, "fields/crystal/.trace/trace.json"))
OUT = next((a for a in args if a.endswith(".md")), None)
trace = json.load(open(TRACE))
bricks = {os.path.basename(p)[:-5] for p in glob.glob(os.path.join(ROOT, "fields/crystal/bricks/lex-*.yaml"))}
import yaml
brick_meta = {}
for p in glob.glob(os.path.join(ROOT, "fields/crystal/bricks/lex-*.yaml")):
    b = yaml.safe_load(open(p)); brick_meta[b["id"]] = b
lines = []
def w(s=""): lines.append(s)
tot = collections.Counter(); atom_hits = collections.Counter(); atom_name = {}
brick_fires = collections.defaultdict(list); empty = collections.defaultdict(list)
w("# Frontier trace summary\n")
w("| paper | chunks | traced | any hit | brick hit | trunk-only | empty |")
w("|---|---|---|---|---|---|---|")
for d in trace["documents"]:
    hits_by_chunk = collections.defaultdict(list)
    for h in d.get("hits", []):
        hits_by_chunk[h["chunk_index"]].append(h)
        atom_hits[h["atom_id"]] += 1; atom_name[h["atom_id"]] = h["name"]
        if h["atom_id"] in bricks:
            ch = d["chunks"][h["chunk_index"]]
            brick_fires[h["atom_id"]].append((d["id"], h["confidence"], ch["excerpt"], h.get("why", ""), h.get("evidence", "")))
    n = len(d["chunks"]); traced = sum(1 for c in d["chunks"] if c.get("traced", True))
    anyhit = sum(1 for c in d["chunks"] if hits_by_chunk.get(c["index"]))
    brickhit = sum(1 for c in d["chunks"] if any(h["atom_id"] in bricks for h in hits_by_chunk.get(c["index"], [])))
    trunkonly = anyhit - brickhit
    emp = [c for c in d["chunks"] if c.get("traced", True) and not hits_by_chunk.get(c["index"])]
    empty[d["id"]] = emp
    w(f"| {d['id']} | {n} | {traced} | {anyhit} | {brickhit} | {trunkonly} | {len(emp)} |")
    for k, v in dict(chunks=n, traced=traced, anyhit=anyhit, brickhit=brickhit, trunkonly=trunkonly, empty=len(emp)).items(): tot[k] += v
w(f"| **total** | {tot['chunks']} | {tot['traced']} | {tot['anyhit']} | {tot['brickhit']} | {tot['trunkonly']} | {tot['empty']} |")
w()
n_brick_atoms = sum(1 for a in atom_hits if a in bricks); n_trunk_atoms = len(atom_hits) - n_brick_atoms
w(f"distinct atoms hit: {len(atom_hits)} ({n_brick_atoms} layer bricks, {n_trunk_atoms} trunk atoms); total hits {sum(atom_hits.values())}, of which brick hits {sum(v for a, v in atom_hits.items() if a in bricks)}")
w("\n## Most-hit atoms\n")
for a, c in atom_hits.most_common(25):
    w(f"- {c:3d}  {'LAYER' if a in bricks else 'trunk'}  {a}  {atom_name[a]}")
w("\n## Bricks that fired on frontier papers\n")
for a, fires in sorted(brick_fires.items(), key=lambda kv: -len(kv[1])):
    w(f"### {a} {brick_meta[a]['name']}  (source {brick_meta[a]['source'].get('arxiv') or brick_meta[a]['source'].get('cite')})  fires={len(fires)}")
    for paper, conf, ex, why, ev in sorted(fires, key=lambda x: -x[1]):
        w(f"- {paper} @ {conf:.2f}\n  - evidence: {ev[:200]}\n  - why: {why[:240]}")
    w()
w(f"\n## Bricks that never fired: {len(bricks - set(brick_fires))} of {len(bricks)}\n")
for a in sorted(bricks - set(brick_fires)):
    w(f"- {a} {brick_meta[a]['name']}")
w("\n## Empty cells (traced, no hit at >= 0.6)\n")
for paper, emp in empty.items():
    w(f"### {paper}: {len(emp)} empty")
    for c in emp:
        w(f"- [{c['index']}] {c['excerpt'][:220]}")
    w()
text = "\n".join(lines)
if OUT:
    open(OUT, "w").write(text); print("wrote", OUT, len(lines), "lines")
else:
    print(text)
