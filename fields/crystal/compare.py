"""Compare the round-2 merged trace (trunk+layer) against the trunk-only control
on the same passages. usage: compare.py <merged.json> <control.json> [out.md]"""
import json, glob, os, sys, collections
ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
bricks = {os.path.basename(p)[:-5] for p in glob.glob(os.path.join(ROOT, "fields/crystal/bricks/lex-*.yaml"))}
M = json.load(open(sys.argv[1])); C = json.load(open(sys.argv[2]))
out = []
def w(s=""): out.append(s)
def by_chunk(d):
    h = collections.defaultdict(list)
    for x in d.get("hits", []): h[x["chunk_index"]].append(x)
    return h
w("# Layer vs trunk-only control (same passages)\n")
w("| paper | passages | hit: merged | hit: control | layer-only | control-only | both | trunk atoms displaced |")
w("|---|---|---|---|---|---|---|---|")
tot = collections.Counter(); layer_only_cells = []; displaced_all = []
cm = {d["id"]: d for d in C["documents"]}
for d in M["documents"]:
    c = cm[d["id"]]; hm, hc = by_chunk(d), by_chunk(c)
    n = len(d["chunks"]); assert n == len(c["chunks"]), d["id"]
    lo = co = both = disp = 0
    for ch in d["chunks"]:
        i = ch["index"]; m_has, c_has = bool(hm.get(i)), bool(hc.get(i))
        if m_has and c_has: both += 1
        elif m_has: lo += 1; layer_only_cells.append((d["id"], i, ch["excerpt"], hm[i]))
        elif c_has: co += 1
        # trunk atoms the control found on this passage that the merged run lost (crowded out of the gate or outvoted)
        m_atoms = {x["atom_id"] for x in hm.get(i, [])}
        for x in hc.get(i, []):
            if x["atom_id"] not in m_atoms and x["confidence"] >= 0.75:
                disp += 1; displaced_all.append((d["id"], i, x["atom_id"], x["name"], x["confidence"]))
    w(f"| {d['id']} | {n} | {sum(1 for ch in d['chunks'] if hm.get(ch['index']))} | {sum(1 for ch in c['chunks'] if hc.get(ch['index']))} | {lo} | {co} | {both} | {disp} |")
    for k, v in dict(n=n, lo=lo, co=co, both=both, disp=disp).items(): tot[k] += v
w(f"| **total** | {tot['n']} | | | {tot['lo']} | {tot['co']} | {tot['both']} | {tot['disp']} |")
w(f"\nmerged hits {len(M['documents'][0].get('hits', [])) and sum(len(d['hits']) for d in M['documents'])} (bricks {sum(1 for d in M['documents'] for x in d['hits'] if x['atom_id'] in bricks)}); control hits {sum(len(d['hits']) for d in C['documents'])}")
w("\n## Passages that light only with the layer\n")
for paper, i, ex, hits in layer_only_cells:
    w(f"- {paper} [{i}] {ex[:150]}")
    for x in sorted(hits, key=lambda x: -x["confidence"]):
        w(f"  - {'LAYER' if x['atom_id'] in bricks else 'trunk'} {x['atom_id']} @{x['confidence']:.2f} {x['name']}")
w("\n## Trunk atoms (>=0.75 in control) the merged run lost on the same passage\n")
for paper, i, a, name, conf in displaced_all:
    w(f"- {paper} [{i}] {a} @{conf:.2f} {name}")
text = "\n".join(out)
if len(sys.argv) > 3: open(sys.argv[3], "w").write(text); print("wrote", sys.argv[3])
else: print(text)
