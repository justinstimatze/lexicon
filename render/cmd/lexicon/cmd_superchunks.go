package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/justinstimatze/lexicon/render/internal/loader"
	"github.com/justinstimatze/lexicon/render/internal/types"
)

// superchunkBase is docs/superchunks.json: the frozen, hand-named layering
// (families > groups > clusters) and the atom -> cluster assignment it was
// computed on. The base never changes when atoms are added, so the names
// stay attached to the groups they were written for.
type superchunkBase struct {
	Families []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"families"`
	Groups []struct {
		ID     string `json:"id"`
		Family string `json:"family"`
		Name   string `json:"name"`
		Note   string `json:"note"`
	} `json:"groups"`
	Clusters []struct {
		ID    string `json:"id"`
		Group string `json:"group"`
	} `json:"clusters"`
	Atoms map[string]string `json:"atoms"`
}

type superchunkCluster struct {
	ID    string   `json:"id"`
	Atoms []string `json:"atoms"`
}

type superchunkGroup struct {
	ID       string              `json:"id"`
	Name     string              `json:"name"`
	Note     string              `json:"note,omitempty"`
	Size     int                 `json:"size"`
	Clusters []superchunkCluster `json:"clusters"`
}

type superchunkFamily struct {
	ID     string            `json:"id"`
	Name   string            `json:"name"`
	Size   int               `json:"size"`
	Groups []superchunkGroup `json:"groups"`
}

type superchunkOut struct {
	Families []superchunkFamily `json:"families"`
	// Placed counts atoms missing from the base that a neighbour vote
	// assigned; Unplaced lists the ones with no placed neighbour.
	Placed   int      `json:"placed"`
	Unplaced []string `json:"unplaced"`
}

func cmdSuperchunks(renderDir string, args []string) {
	fl := flag.NewFlagSet("superchunks", flag.ExitOnError)
	base := fl.String("base", filepath.Join(renderDir, "..", "docs", "superchunks.json"), "frozen layering to place atoms into")
	out := fl.String("out", "", "write JSON here (default stdout)")
	if err := fl.Parse(args); err != nil {
		fatal("parse flags: %s", err)
	}
	elementsDir := os.Getenv("LEXICON_ELEMENTS_DIR")
	if elementsDir == "" {
		elementsDir = filepath.Join(renderDir, loader.DefaultElementsDir)
	}
	pool, err := loader.LoadAll(elementsDir)
	if err != nil {
		fatal("load elements: %s", err)
	}
	raw, err := os.ReadFile(*base)
	if err != nil {
		fatal("read base: %s", err)
	}
	var b superchunkBase
	if err := json.Unmarshal(raw, &b); err != nil {
		fatal("parse base: %s", err)
	}
	res := buildSuperchunks(pool, &b)
	data, err := json.Marshal(res)
	if err != nil {
		fatal("marshal: %s", err)
	}
	if *out == "" {
		_, _ = os.Stdout.Write(data)
		fmt.Println()
		return
	}
	if err := os.WriteFile(*out, data, 0o644); err != nil {
		fatal("write: %s", err)
	}
	fmt.Printf("wrote %s (%d families, %d placed by neighbour vote, %d unplaced)\n", *out, len(res.Families), res.Placed, len(res.Unplaced))
}

// buildSuperchunks keeps every base assignment for an atom that is still
// in the corpus and not deprecated, then places the rest: each round, an
// unplaced atom joins the cluster most of its already-placed related: or
// decomposes-into neighbours sit in (ties to the lower cluster id). Rounds
// repeat until nothing moves, so an atom linked only to new atoms is
// reached once they are placed.
func buildSuperchunks(pool map[string]*types.LexEntry, b *superchunkBase) superchunkOut {
	ids := make([]string, 0, len(pool))
	for id, e := range pool {
		if e.Status != "deprecated" {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	in := make(map[string]bool, len(ids))
	for _, id := range ids {
		in[id] = true
	}
	adj := map[string]map[string]bool{}
	link := func(a, c string) {
		if a == c || !in[a] || !in[c] {
			return
		}
		if adj[a] == nil {
			adj[a] = map[string]bool{}
		}
		if adj[c] == nil {
			adj[c] = map[string]bool{}
		}
		adj[a][c], adj[c][a] = true, true
	}
	inDeg := map[string]int{}
	for _, id := range ids {
		for _, r := range pool[id].Related {
			link(id, r)
			if in[r] {
				inDeg[r]++
			}
		}
		for _, r := range pool[id].DecomposesInto {
			link(id, r)
		}
	}

	known := map[string]bool{}
	for _, c := range b.Clusters {
		known[c.ID] = true
	}
	cluster := map[string]string{}
	for _, id := range ids {
		if k, ok := b.Atoms[id]; ok && known[k] {
			cluster[id] = k
		}
	}
	placed := 0
	for {
		moves := map[string]string{}
		for _, id := range ids {
			if cluster[id] != "" {
				continue
			}
			votes := map[string]int{}
			for n := range adj[id] {
				if k := cluster[n]; k != "" {
					votes[k]++
				}
			}
			best, bestN := "", 0
			for k, n := range votes {
				if n > bestN || (n == bestN && k < best) {
					best, bestN = k, n
				}
			}
			if best != "" {
				moves[id] = best
			}
		}
		if len(moves) == 0 {
			break
		}
		for id, k := range moves {
			cluster[id] = k
		}
		placed += len(moves)
	}

	members := map[string][]string{}
	var unplaced []string
	for _, id := range ids {
		if k := cluster[id]; k != "" {
			members[k] = append(members[k], id)
		} else {
			unplaced = append(unplaced, id)
		}
	}
	byHub := func(xs []string) {
		sort.Slice(xs, func(i, j int) bool {
			if inDeg[xs[i]] != inDeg[xs[j]] {
				return inDeg[xs[i]] > inDeg[xs[j]]
			}
			return xs[i] < xs[j]
		})
	}

	groups := map[string]*superchunkGroup{}
	var groupOrder []string
	for _, g := range b.Groups {
		groups[g.ID] = &superchunkGroup{ID: g.ID, Name: g.Name, Note: g.Note}
		groupOrder = append(groupOrder, g.ID)
	}
	for _, c := range b.Clusters {
		g := groups[c.Group]
		xs := members[c.ID]
		if g == nil || len(xs) == 0 {
			continue
		}
		byHub(xs)
		g.Clusters = append(g.Clusters, superchunkCluster{ID: c.ID, Atoms: xs})
		g.Size += len(xs)
	}

	res := superchunkOut{Placed: placed, Unplaced: unplaced}
	for _, f := range b.Families {
		fam := superchunkFamily{ID: f.ID, Name: f.Name}
		for _, gid := range groupOrder {
			bg := groups[gid]
			if bg.Size == 0 {
				continue
			}
			var gf string
			for _, g := range b.Groups {
				if g.ID == gid {
					gf = g.Family
				}
			}
			if gf != f.ID {
				continue
			}
			sort.SliceStable(bg.Clusters, func(i, j int) bool { return len(bg.Clusters[i].Atoms) > len(bg.Clusters[j].Atoms) })
			fam.Groups = append(fam.Groups, *bg)
			fam.Size += bg.Size
		}
		sort.SliceStable(fam.Groups, func(i, j int) bool { return fam.Groups[i].Size > fam.Groups[j].Size })
		res.Families = append(res.Families, fam)
	}
	sort.SliceStable(res.Families, func(i, j int) bool { return res.Families[i].Size > res.Families[j].Size })
	return res
}
