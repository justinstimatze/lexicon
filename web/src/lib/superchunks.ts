import data from "@/data/superchunks.json"

// Which family and group an atom sits in on the Map tab. Built once from
// the same generated file the Map tab reads (`lexicon superchunks`).
export interface Placement {
  family: string
  group: string
}

const byAtom = new Map<string, Placement>()
for (const f of data.families) {
  for (const g of f.groups) {
    for (const c of g.clusters) {
      for (const id of c.atoms) byAtom.set(id, { family: f.name, group: g.name })
    }
  }
}

export function placementOf(id: string): Placement | undefined {
  return byAtom.get(id)
}

export function humanize(name: string): string {
  return name.replace(/-/g, " ")
}
