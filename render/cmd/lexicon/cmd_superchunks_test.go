package main

import (
	"encoding/json"
	"testing"

	"github.com/justinstimatze/lexicon/render/internal/types"
)

func TestBuildSuperchunksPlacement(t *testing.T) {
	var b superchunkBase
	if err := json.Unmarshal([]byte(`{
	 "families":[{"id":"f1","name":"F"}],
	 "groups":[{"id":"g1","family":"f1","name":"G"}],
	 "clusters":[{"id":"k1","group":"g1"},{"id":"k2","group":"g1"}],
	 "atoms":{"a":"k1","b":"k1","c":"k2","gone":"k1","old":"k2"}}`), &b); err != nil {
		t.Fatal(err)
	}
	pool := map[string]*types.LexEntry{
		"a":    {ID: "a", Status: "active"},
		"b":    {ID: "b", Status: "active"},
		"c":    {ID: "c", Status: "active"},
		"old":  {ID: "old", Status: "deprecated"},
		"new":  {ID: "new", Status: "active", Related: []string{"a", "b", "c"}}, // 2 votes k1, 1 vote k2
		"next": {ID: "next", Status: "active", Related: []string{"new"}},        // reached in round two
		"lone": {ID: "lone", Status: "active"},
	}
	res := buildSuperchunks(pool, &b)
	where := map[string]string{}
	for _, f := range res.Families {
		for _, g := range f.Groups {
			for _, c := range g.Clusters {
				for _, id := range c.Atoms {
					where[id] = c.ID
				}
			}
		}
	}
	want := map[string]string{"a": "k1", "b": "k1", "c": "k2", "new": "k1", "next": "k1"}
	for id, k := range want {
		if where[id] != k {
			t.Errorf("%s: got cluster %q, want %q", id, where[id], k)
		}
	}
	if _, ok := where["old"]; ok {
		t.Error("deprecated atom was placed")
	}
	if res.Placed != 2 || len(res.Unplaced) != 1 || res.Unplaced[0] != "lone" {
		t.Errorf("placed=%d unplaced=%v, want 2 and [lone]", res.Placed, res.Unplaced)
	}
}
