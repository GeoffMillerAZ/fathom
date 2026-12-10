package main

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// LX-40d FIX 1 (F75-R2): the stops addDeps puts in the graph, and so every
// scalar answer (complete, the stoppers and their stops), are the
// kind-certification commit's for every dependency read. The tree reading
// (tree_complete, the stopper class) is pinned apart, in
// graph_treerefusal_test.go.

// commitOneDepsStops is addDeps's stop rule at the kind-certification commit
// (52fe049f4), copied there and frozen here: each unknown stops the file in
// commit 1's direction (only order-unmodelled outward, as
// TestGraphStopScalarDirectionIsCommitOnes freezes it), and an incomplete file
// with no inward unknown stops inward with unmeasured-reader for the followed
// kinds its complete_kinds misses. It returns that stop's reason too.
func commitOneDepsStops(fd deps.FileDeps, followed []string) ([]depgraph.Stop, string) {
	stopInward := func(code string) bool { return code != "order-unmodelled" }
	var stops []depgraph.Stop
	for _, u := range fd.Unknowns {
		stops = append(stops, depgraph.Stop{Code: string(u.Code), Line: u.Line, Outward: !stopInward(string(u.Code))})
	}
	reason := ""
	if !fd.Complete && !slices.ContainsFunc(fd.Unknowns, func(u deps.Unknown) bool { return stopInward(string(u.Code)) }) {
		var missing []string
		for _, k := range followed {
			if !slices.Contains(fd.CompleteKinds, deps.Kind(k)) {
				missing = append(missing, k)
			}
		}
		if len(missing) > 0 {
			reason = "the dependency read is incomplete (complete false) and complete_kinds does not cover " + strings.Join(missing, ", ") + ", so an edge of that kind may name a tree file"
			stops = append(stops, depgraph.Stop{Code: "unmeasured-reader", Line: 0})
		}
	}
	return stops, reason
}

// syntheticJSONOutsideTree is the review's shape (F75-R2): a measured JSON
// read, complete false, no complete_kinds, whose one unknown is outside-tree.
// No reader produces it (the JSON reader emits no outside-tree), but addDeps
// must read it as commit 1 did. data.json imports lib.py; y.py stands apart.
func syntheticJSONOutsideTree() graphTree {
	return graphTree{
		Inventory: []string{"data.json", "lib.py", "y.py"},
		Deps: []deps.FileDeps{
			{Path: "data.json", Dialect: "json", Measured: true, Edges: []deps.Edge{
				{Kind: deps.KindImport, To: "lib.py", Resolution: deps.ResolvedFile, Line: 2},
			}, Unknowns: []deps.Unknown{{Code: deps.UnknownOutsideTree, Line: 1}}},
			{Path: "lib.py", Dialect: "python", Measured: true, Complete: true, Edges: []deps.Edge{}, Unknowns: []deps.Unknown{}},
			{Path: "y.py", Dialect: "python", Measured: true, Complete: true, Edges: []deps.Edge{}, Unknowns: []deps.Unknown{}},
		},
	}
}

// scalarStoppers writes each stopper as id=code:line:inward, stops in output
// order: the scalar part of a view's stoppers.
func scalarStoppers(b *graphBuild, ss []depgraph.Stopper) []string {
	var out []string
	for _, s := range b.stoppersOut(ss) {
		var stops []string
		for _, st := range s.Stops {
			stops = append(stops, st.Code+":"+strconv.Itoa(st.Line)+":"+strconv.FormatBool(st.Inward))
		}
		out = append(out, s.ID+"="+strings.Join(stops, ","))
	}
	return out
}

// syntheticViews runs the views over the synthetic shape: forward and reverse
// closures, a cycle search and a path search. Each result carries complete and
// its stoppers.
func syntheticViews(t *testing.T, b *graphBuild) map[string]struct {
	complete bool
	stoppers []depgraph.Stopper
} {
	t.Helper()
	type res = struct {
		complete bool
		stoppers []depgraph.Stopper
	}
	out := map[string]res{}
	for _, c := range []struct {
		name string
		seed string
		opts depgraph.WalkOptions
	}{
		{"closure data.json", "f:data.json", depgraph.WalkOptions{}},
		{"closure -reverse y.py", "f:y.py", depgraph.WalkOptions{Reverse: true}},
		{"closure -reverse -depth 1 y.py", "f:y.py", depgraph.WalkOptions{Reverse: true, Depth: 1}},
		{"closure -reverse lib.py", "f:lib.py", depgraph.WalkOptions{Reverse: true}},
	} {
		r, err := depgraph.Closure(b.g, []string{c.seed}, c.opts)
		if err != nil {
			t.Fatal(err)
		}
		out[c.name] = res{r.Complete, r.Stoppers}
	}
	s, err := depgraph.StronglyConnected(b.g, nil)
	if err != nil {
		t.Fatal(err)
	}
	out["cycles"] = res{s.Complete, s.Stoppers}
	p, err := depgraph.ShortestPath(b.g, "f:data.json", "f:y.py", nil)
	if err != nil {
		t.Fatal(err)
	}
	out["paths data.json y.py"] = res{p.Complete, p.Stoppers}
	return out
}

// The review's synthetic shape: the scalar stops of data.json are exactly
// commit 1's (one inward outside-tree stop, no unmeasured-reader), and so is
// every view's complete and stopper list.
func TestDepsScalarStopsSyntheticJSONOutsideTree(t *testing.T) {
	b := newGraphBuild()
	b.kinds = graphKinds{Deps: true, DepsKinds: []string{"import"}}
	b.addDeps([]deps.FileDeps{{Path: "data.json", Dialect: "json", Measured: true,
		Unknowns: []deps.Unknown{{Code: deps.UnknownOutsideTree, Line: 1}}}})
	if got, want := b.nodes["f:data.json"], []depgraph.Stop{{Code: "outside-tree", Line: 1}}; !slices.Equal(got, want) {
		t.Fatalf("data.json scalar stops %v, want commit 1's %v", got, want)
	}

	b = buildGraph(syntheticJSONOutsideTree(), graphKinds{Deps: true, DepsKinds: []string{"import"}}, lang.CapabilityMatrix{})
	d := "f:data.json=outside-tree:1:true"
	want := map[string]struct {
		complete bool
		stoppers []string
	}{ // commit 1
		"closure data.json":              {false, []string{d}},
		"closure -reverse y.py":          {false, []string{d}},
		"closure -reverse -depth 1 y.py": {false, []string{d}},
		"closure -reverse lib.py":        {true, nil},
		"cycles":                         {false, []string{d}},
		"paths data.json y.py":           {false, []string{d}},
	}
	for name, r := range syntheticViews(t, b) {
		w := want[name]
		if got := scalarStoppers(b, r.stoppers); r.complete != w.complete || !slices.Equal(got, w.stoppers) {
			t.Errorf("%s: complete %v stoppers %v, want commit 1's %v %v", name, r.complete, got, w.complete, w.stoppers)
		}
	}
}

// depsUnknownPool is every deps unknown code, every code of the stop table
// and one unclassed code: the unknowns a random read draws from.
func depsUnknownPool() []string {
	pool := []string{
		string(deps.UnknownDynamicImport), string(deps.UnknownComputedPath), string(deps.UnknownUnresolvedAlias),
		string(deps.UnknownMissingConfig), string(deps.UnknownUnboundedGlob), string(deps.UnknownUnsupportedConstruct),
		string(deps.UnknownParseError), string(deps.UnknownUnmeasuredReader), string(deps.UnknownExternalUnpinned),
		string(deps.UnknownReadLimit), string(deps.UnknownOutsideTree), "some-future-code",
	}
	for _, row := range graphStopCodes {
		pool = append(pool, row.Code)
	}
	slices.Sort(pool)
	return slices.Compact(pool)
}

// randomDepsReads draws one to four reads with distinct paths over the
// dialects json, python and typescript: random measured, trusted and complete
// flags, complete_kinds nil, empty or a random subset of every kind, a random
// subset of the unknown pool (an outside-tree unknown often, order-unmodelled
// alone sometimes), and random
// import or embed edges between the reads. It also draws the followed kinds:
// nil (the load arcs) or a random non-empty subset.
func randomDepsReads(rng *rand.Rand, pool []string) ([]deps.FileDeps, []string) {
	n := 1 + rng.IntN(4)
	paths := make([]string, n)
	dialects := []string{"json", "python", "typescript"}
	exts := map[string]string{"json": ".json", "python": ".py", "typescript": ".ts"}
	reads := make([]deps.FileDeps, n)
	for k := range n {
		dialect := dialects[rng.IntN(len(dialects))]
		paths[k] = "r" + strconv.Itoa(k) + exts[dialect]
		fd := deps.FileDeps{Path: paths[k], Dialect: dialect, Measured: rng.IntN(2) == 0, Trusted: rng.IntN(4) == 0,
			Complete: rng.IntN(4) == 0, Edges: []deps.Edge{}, Unknowns: []deps.Unknown{}}
		switch rng.IntN(3) {
		case 1:
			fd.CompleteKinds = []deps.Kind{}
		case 2:
			for _, k := range depsKindNames {
				if rng.IntN(2) == 0 {
					fd.CompleteKinds = append(fd.CompleteKinds, deps.Kind(k))
				}
			}
			if fd.CompleteKinds == nil {
				fd.CompleteKinds = []deps.Kind{}
			}
		}
		if rng.IntN(2) == 0 {
			fd.Unknowns = append(fd.Unknowns, deps.Unknown{Code: deps.UnknownOutsideTree, Line: 1 + rng.IntN(3)})
		}
		for _, code := range pool {
			if rng.IntN(len(pool)/2) == 0 {
				fd.Unknowns = append(fd.Unknowns, deps.Unknown{Code: deps.UnknownCode(code), Line: rng.IntN(4)})
			}
		}
		if rng.IntN(8) == 0 { // a cannot code that is not held inward, alone
			fd.Unknowns = []deps.Unknown{{Code: "order-unmodelled", Line: 1 + rng.IntN(3)}}
		}
		reads[k] = fd
	}
	for range rng.IntN(2 * n) {
		from, to := rng.IntN(n), rng.IntN(n)
		kind := deps.KindImport
		if rng.IntN(3) == 0 {
			kind = deps.KindEmbed
		}
		reads[from].Edges = append(reads[from].Edges, deps.Edge{Kind: kind, To: paths[to], Resolution: deps.ResolvedFile, Line: 5 + rng.IntN(3)})
	}
	var followed []string
	if rng.IntN(3) > 0 {
		for _, k := range depsKindNames {
			if rng.IntN(2) == 0 {
				followed = append(followed, k)
			}
		}
		if followed == nil {
			followed = []string{"import"}
		}
	}
	return reads, followed
}

// scopedStopInput projects a synthetic read onto the unknowns relevant to the
// walk before applying the frozen stop oracles. Leave the original read intact.
func scopedStopInput(fd deps.FileDeps, followed []string) deps.FileDeps {
	uncovered := make(map[string]bool, len(followed))
	for _, kind := range followed {
		uncovered[kind] = true
	}
	for _, kind := range fd.CompleteKinds {
		delete(uncovered, string(kind))
	}
	if len(uncovered) == 0 && len(followed) > 0 {
		fd.Unknowns = nil
	}
	return fd
}

// The scalar property: after applying the kind scope, addDeps gives exactly the
// stops, in order, and the unmeasured-reader reason that commit 1's frozen
// rule gives. The draw must reach the reads where the r2 rule differed: an
// incomplete read whose only unknowns are outside-tree with an uncovered
// followed kind, measured or trusted or not, kind-scoped or not.
func TestDepsScalarStopsAreCommitOnesOnRandomReads(t *testing.T) {
	pool := depsUnknownPool()
	outsideOnly := 0
	for i := range 4000 {
		rng := rand.New(rand.NewPCG(0x4C5840D1, uint64(i)))
		reads, followedSel := randomDepsReads(rng, pool)
		kinds := graphKinds{Deps: true, DepsKinds: followedSel}
		b := buildGraph(graphTree{Deps: reads}, kinds, lang.CapabilityMatrix{})
		for _, fd := range reads {
			id := "f:" + fd.Path
			want, reason := commitOneDepsStops(scopedStopInput(fd, kinds.followedDepsKinds()), kinds.followedDepsKinds())
			if got := b.nodes[id]; !slices.Equal(got, want) {
				t.Fatalf("draw %d %+v followed %v: stops %v, want commit 1's %v", i, fd, kinds.followedDepsKinds(), got, want)
			}
			if got := b.reasons[stopKey(id, "unmeasured-reader", 0)]; reason != "" && got != reason {
				t.Fatalf("draw %d %s: unmeasured-reader reason %q, want commit 1's %q", i, fd.Path, got, reason)
			}
			if !fd.Complete && len(fd.Unknowns) > 0 && !slices.ContainsFunc(fd.Unknowns, func(u deps.Unknown) bool { return u.Code != deps.UnknownOutsideTree }) &&
				slices.ContainsFunc(kinds.followedDepsKinds(), func(k string) bool { return !slices.Contains(fd.CompleteKinds, deps.Kind(k)) }) {
				outsideOnly++
			}
		}
	}
	if outsideOnly < 100 {
		t.Fatalf("only %d incomplete reads with only outside-tree unknowns and an uncovered kind were drawn", outsideOnly)
	}
}
