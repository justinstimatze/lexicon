"""Two-pool result: union of trunk-only and layer-only traces on the same passages,
compared with the single merged-pool trace. usage: union.py trunk.json layer.json merged.json"""
import json, glob, os, sys, collections
ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
bricks = {os.path.basename(p)[:-5] for p in glob.glob(os.path.join(ROOT, "fields/crystal/bricks/lex-*.yaml"))}
T, L, M = [json.load(open(p)) for p in sys.argv[1:4]]
def by_chunk(d):
    h = collections.defaultdict(list)
    for x in d.get("hits", []): h[x["chunk_index"]].append(x)
    return h
Ld = {d["id"]: d for d in L["documents"]}; Md = {d["id"]: d for d in M["documents"]}
tot = collections.Counter()
print("| paper | passages | empty: merged | empty: union | trunk hits >=0.75: merged | union | brick hits: merged | union |")
print("|---|---|---|---|---|---|---|---|")
for t in T["documents"]:
    l, m = Ld[t["id"]], Md[t["id"]]; ht, hl, hm = by_chunk(t), by_chunk(l), by_chunk(m)
    n = len(t["chunks"]); assert n == len(l["chunks"]) == len(m["chunks"])
    e_m = sum(1 for c in t["chunks"] if not hm.get(c["index"]))
    e_u = sum(1 for c in t["chunks"] if not (ht.get(c["index"]) or hl.get(c["index"])))
    tr_m = sum(1 for x in m["hits"] if x["atom_id"] not in bricks and x["confidence"] >= 0.75)
    tr_u = sum(1 for x in t["hits"] if x["confidence"] >= 0.75)
    br_m = sum(1 for x in m["hits"] if x["atom_id"] in bricks)
    br_u = len(l["hits"])
    print(f"| {t['id']} | {n} | {e_m} | {e_u} | {tr_m} | {tr_u} | {br_m} | {br_u} |")
    for k, v in dict(n=n, e_m=e_m, e_u=e_u, tr_m=tr_m, tr_u=tr_u, br_m=br_m, br_u=br_u).items(): tot[k] += v
print(f"| **total** | {tot['n']} | {tot['e_m']} | {tot['e_u']} | {tot['tr_m']} | {tot['tr_u']} | {tot['br_m']} | {tot['br_u']} |")
print(f"\nunion hits total: {sum(len(d['hits']) for d in T['documents']) + sum(len(d['hits']) for d in L['documents'])}; merged: {sum(len(d['hits']) for d in M['documents'])}")
print(f"layer-only trace: {sum(len(d['hits']) for d in L['documents'])} hits on {sum(1 for d in L['documents'] for c in d['chunks'] if by_chunk(d).get(c['index']))} passages; distinct bricks {len({x['atom_id'] for d in L['documents'] for x in d['hits']})} of {len(bricks)}")
