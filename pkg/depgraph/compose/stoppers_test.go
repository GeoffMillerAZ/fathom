package compose

import (
	"cmp"
	"context"
	"fmt"
	"math/rand"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// seededGraph is a random graph of files, symbols and directories. Some files
// are named by an arc and never declared, so they are unread.
func seededGraph(seed int64) (*Graph, []string) {
	r := rand.New(rand.NewSource(seed))
	codes := []string{"dynamic-import", "outside-tree", "order-unmodelled", "parse-error"}
	b := newGraph()
	var ids []string
	for i := range 6 + r.Intn(8) {
		p := fmt.Sprintf("f%02d.py", i)
		ids = append(ids, b.fileRef(p))
		if r.Intn(3) == 0 {
			ids = append(ids, b.symRef(p, "k"))
		}
	}
	ids = append(ids, b.dirRef("dir"))
	for _, id := range ids {
		if r.Intn(8) > 0 {
			b.declare(id)
		}
		for range max(0, r.Intn(5)-2) {
			b.stop(id, codes[r.Intn(len(codes))], 1+r.Intn(3), "")
		}
	}
	for range len(ids) {
		b.arc(ids[r.Intn(len(ids))], ids[r.Intn(len(ids))], "import", 1, "")
	}
	b.finish()
	return b, ids
}

// recountStoppers restates the unbounded stopper rule without the engine. It
// returns the stop codes that block target, by the file they are read from.
func recountStoppers(g depgraph.Digraph, target string, reverse bool) map[string][]string {
	stops := map[string][]depgraph.Stop{target: {{Code: depgraph.StopNotRead}}}
	for _, a := range g.Arcs {
		stops[a.From] = []depgraph.Stop{{Code: depgraph.StopNotRead}}
		stops[a.To] = []depgraph.Stop{{Code: depgraph.StopNotRead}}
	}
	for _, n := range g.Nodes {
		stops[n.ID] = n.Stops
	}
	in := map[string]bool{target: true}
	for grew := true; grew; {
		grew = false
		for _, a := range g.Arcs {
			from, to := a.From, a.To
			if reverse {
				from, to = to, from
			}
			if in[from] && !in[to] {
				in[to], grew = true, true
			}
		}
	}
	out := map[string][]string{}
	for id, ss := range stops {
		for _, s := range ss {
			if in[id] == reverse || reverse && s.Outward {
				continue
			}
			key := id
			if rest, ok := strings.CutPrefix(id, "s:"); ok {
				p, _, _ := strings.Cut(rest, "#")
				key = "f:" + p
			}
			out[key] = append(out[key], s.Code)
		}
	}
	return out
}

func TestRankStoppersMatchesBruteForceRecount(t *testing.T) {
	blocked, freed, shared := 0, 0, 0
	for seed := range int64(300) {
		b, ids := seededGraph(seed)
		for _, reverse := range []bool{false, true} {
			got, err := RankStoppers(b, append(slices.Clone(ids), ids[0]), depgraph.WalkOptions{Reverse: reverse})
			if err != nil {
				t.Fatal(err)
			}
			recount := func(g depgraph.Digraph) (complete int, blocks map[string]int, codes map[string][]string) {
				blocks, codes = map[string]int{}, map[string][]string{}
				for _, id := range ids {
					found := recountStoppers(g, id, reverse)
					if len(found) == 0 {
						complete++
					}
					for key, cs := range found {
						blocks[key]++
						codes[key] = append(codes[key], cs...)
					}
				}
				return complete, blocks, codes
			}
			complete, blocks, codes := recount(b.Digraph())
			if got.Verdicts != len(ids) || got.CompleteVerdicts != complete || len(got.Stoppers) != len(blocks) {
				t.Fatalf("seed %d reverse %v: %d of %d complete with %d stoppers, want %d of %d with %d", seed, reverse,
					got.CompleteVerdicts, got.Verdicts, len(got.Stoppers), complete, len(ids), len(blocks))
			}
			for _, s := range got.Stoppers {
				slices.Sort(codes[s.ID])
				if want := slices.Compact(codes[s.ID]); s.Blocks != blocks[s.ID] || !slices.Equal(s.Codes, want) {
					t.Errorf("seed %d reverse %v %s: blocks %d codes %v, want %d %v", seed, reverse, s.ID, s.Blocks, s.Codes, blocks[s.ID], want)
				}
				// Read the group: its nodes keep their arcs and lose their stops.
				read := depgraph.Digraph{Arcs: b.Digraph().Arcs}
				declared := map[string]bool{}
				in := func(id string) bool {
					return id == s.ID || s.Kind == "file" && strings.HasPrefix(id, "s:"+s.Path+"#")
				}
				for _, n := range b.Digraph().Nodes {
					declared[n.ID] = true
					if in(n.ID) {
						n.Stops = nil
					}
					read.Nodes = append(read.Nodes, n)
				}
				for _, id := range ids {
					if in(id) && !declared[id] {
						read.Nodes = append(read.Nodes, depgraph.Node{ID: id})
					}
				}
				after, _, _ := recount(read)
				if after-complete != s.Unblocks {
					t.Errorf("seed %d reverse %v %s: unblocks %d, reading it completes %d", seed, reverse, s.ID, s.Unblocks, after-complete)
				}
				blocked += s.Blocks
				freed += s.Unblocks
				if s.Blocks > s.Unblocks {
					shared++
				}
			}
			if !slices.IsSortedFunc(got.Stoppers, func(x, y RankedStopper) int {
				return cmp.Or(cmp.Compare(y.Unblocks, x.Unblocks), cmp.Compare(y.Blocks, x.Blocks), cmp.Compare(x.ID, y.ID))
			}) {
				t.Errorf("seed %d reverse %v: not ranked: %+v", seed, reverse, got.Stoppers)
			}
			again, err := RankStoppers(b, ids, depgraph.WalkOptions{Reverse: reverse})
			if err != nil || !reflect.DeepEqual(again, got) {
				t.Errorf("seed %d reverse %v: a rerun or a repeated target changed the answer", seed, reverse)
			}
		}
	}
	if blocked == 0 || freed == 0 || shared == 0 {
		t.Errorf("the seeds exercise nothing: blocked %d freed %d shared %d", blocked, freed, shared)
	}
}

// The top stopper is the file past the file limit. Reading it under a larger
// limit completes as many more verdicts as its row counts.
func TestRankStoppersReadingTheTopRaisesTheCompleteShare(t *testing.T) {
	root := writeTree(t, map[string]string{
		"a.ts":      "import { s } from \"./shared\";\nexport const a = s;\n",
		"b.ts":      "import { s } from \"./shared\";\nexport const b = s;\n",
		"c.ts":      "import { s } from \"./shared\";\nexport const c = s;\nexport const load = (p: string) => import(p);\n",
		"d.ts":      "export const d = 1;\n",
		"shared.ts": "export const s = 1;\n",
	})
	rank := func(files int) StopperRank {
		t.Helper()
		repo, err := os.OpenRoot(root)
		if err != nil {
			t.Fatal(err)
		}
		defer repo.Close()
		reader, err := deps.New()
		if err != nil {
			t.Fatal(err)
		}
		limits := defaultLimits()
		limits.Files = files
		_, b, err := Load(context.Background(), repo, LoadOptions{ReadOptions: ReadOptions{Kinds: Kinds{Deps: true}, Limits: limits, Reader: reader}})
		if err != nil {
			t.Fatal(err)
		}
		got, err := RankStoppers(b, []string{"f:a.ts", "f:b.ts", "f:c.ts", "f:d.ts"}, depgraph.WalkOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	before, after := rank(4), rank(5)
	want := StopperRank{Verdicts: 4, CompleteVerdicts: 1, Stoppers: []RankedStopper{
		{ID: "f:shared.ts", Kind: "file", Path: "shared.ts", Codes: []string{"not-read"}, Class: "may", Reasons: []string{"file-limit"}, Blocks: 3, Unblocks: 2},
		{ID: "f:c.ts", Kind: "file", Path: "c.ts", Codes: []string{"dynamic-import"}, Class: "may", Reasons: []string{}, Blocks: 1, Unblocks: 0},
	}}
	if !reflect.DeepEqual(before, want) {
		t.Fatalf("before the read:\n%+v\nwant\n%+v", before, want)
	}
	if got := after.CompleteVerdicts - before.CompleteVerdicts; got != before.Stoppers[0].Unblocks {
		t.Errorf("reading the top stopper completed %d more verdicts, its row counts %d", got, before.Stoppers[0].Unblocks)
	}
}

func TestRankStoppersEmptyAndRefused(t *testing.T) {
	b, ids := seededGraph(1)
	got, err := RankStoppers(b, nil, depgraph.WalkOptions{})
	if err != nil || got.Verdicts != 0 || got.CompleteVerdicts != 0 || got.Stoppers == nil {
		t.Errorf("no target: %+v, %v", got, err)
	}
	if _, err := RankStoppers(b, ids, depgraph.WalkOptions{Depth: -1}); err == nil {
		t.Error("a negative depth was accepted")
	}
}

// Model separate source files that share a few imports. Most targets
// traverse only a fraction of the graph, especially going forward.
func BenchmarkRankStoppersBatch(b *testing.B) {
	g := newGraph()
	files := make([]string, 1024)
	for i := range files {
		files[i] = g.addFile(fmt.Sprintf("src/%04d.ts", i))
		if i%31 == 0 {
			g.stop(files[i], "dynamic-import", 1, "computed path")
		}
		if i > 0 {
			g.arc(files[i], files[i/2], "import", 1, "")
			g.arc(files[i], files[i/3], "import", 2, "")
		}
	}
	g.finish()
	targets := files[len(files)-256:]
	for _, reverse := range []bool{false, true} {
		b.Run(fmt.Sprintf("reverse=%t", reverse), func(b *testing.B) {
			for b.Loop() {
				r, err := RankStoppers(g, targets, depgraph.WalkOptions{Reverse: reverse})
				if err != nil || r.Verdicts != len(targets) || len(r.Stoppers) == 0 {
					b.Fatalf("empty ranking or error: %v", err)
				}
			}
		})
	}
}

func TestRankStoppersStitchedSymbolReasons(t *testing.T) {
	root := func(name string, partial bool) Root {
		g := newGraph()
		g.addFile("a.go")
		for _, key := range []string{"A", "B"} {
			id := g.symRef("a.go", key)
			g.stop(id, "order-unmodelled", 0, "no order model")
			if partial && key == "B" {
				g.stop(id, "parse-error", 3, "incomplete parse")
			}
		}
		g.finish()
		return Root{Name: name, Graph: g}
	}
	g, err := StitchRoots([]Root{root("right", false), root("left", true)})
	if err != nil {
		t.Fatal(err)
	}
	targets := []string{"left:s:a.go#A", "left:s:a.go#B", "right:s:a.go#A", "right:s:a.go#A"}
	rank, err := RankStoppers(g, targets, depgraph.WalkOptions{})
	if err != nil || rank.Verdicts != 3 || rank.CompleteVerdicts != 0 || len(rank.Stoppers) != 2 {
		t.Fatalf("rank %+v: %v", rank, err)
	}
	a, b := rank.Stoppers[0], rank.Stoppers[1]
	if a.ID != "left:f:a.go" || a.Blocks != 2 || a.Unblocks != 2 || a.Class != "may" ||
		!slices.Equal(a.Reasons, []string{"incomplete parse", "no order model"}) ||
		b.ID != "right:f:a.go" || b.Blocks != 1 || b.Unblocks != 1 || b.Class != "cannot" ||
		!slices.Equal(b.Reasons, []string{"no order model"}) {
		t.Fatalf("crossed roots or dropped grounds: %+v", rank)
	}
}
