package compose

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// r2Cannot is the stop table's cannot class at r2, frozen.
var r2Cannot = map[string]bool{"outside-tree": true, "order-unmodelled": true}

// r2DepsStops is addDeps's stop rule at r2 (8570024fb), copied there and
// frozen here: each unknown stops the file in the scalar direction (only
// order-unmodelled outward), and an incomplete read that is not explained,
// with no unknown classed may, stops inward with unmeasured-reader for the
// followed kinds its complete_kinds misses. Explained: measured or trusted,
// with unknowns, no complete_kinds, and a dialect whose complete is all-kind
// (every dialect but json).
func r2DepsStops(fd deps.FileDeps, followed []string) []depgraph.Stop {
	var stops []depgraph.Stop
	for _, u := range fd.Unknowns {
		stops = append(stops, depgraph.Stop{Code: string(u.Code), Line: u.Line, Outward: u.Code == "order-unmodelled"})
	}
	explained := fd.Dialect != "json" && fd.CompleteKinds == nil && len(fd.Unknowns) > 0 && (fd.Measured || fd.Trusted)
	if !fd.Complete && !explained && !slices.ContainsFunc(fd.Unknowns, func(u deps.Unknown) bool { return !r2Cannot[string(u.Code)] }) {
		for _, k := range followed {
			if !slices.Contains(fd.CompleteKinds, deps.Kind(k)) {
				return append(stops, depgraph.Stop{Code: "unmeasured-reader", Line: 0})
			}
		}
	}
	return stops
}

// r2Class is r2's stopper class: may when one of its stops is classed may.
func r2Class(s depgraph.Stopper) string {
	if slices.ContainsFunc(s.Stops, func(st depgraph.Stop) bool { return !r2Cannot[st.Code] }) {
		return classMay
	}
	return classCannot
}

// The review's synthetic shape through the views: the scalar answers are
// commit 1's (TestDepsScalarStopsSyntheticJSONOutsideTree), and the tree
// reading is r2's: data.json is refused, so every stopper reads may and no
// answer it stops is tree_complete. Then K381 in its tree home: a JSON read
// whose only unknown is classed cannot is may under every kind selection,
// whether its scalar rule adds unmeasured-reader (order-unmodelled) or not
// (outside-tree).
func TestTreeRefusesUnexplainedRead(t *testing.T) {
	b := BuildGraph(syntheticJSONOutsideTree(), Kinds{Deps: true, DepsKinds: []string{"import"}}, lang.CapabilityMatrix{})
	if _, explained := b.treeExplained[stopKey("f:data.json", "unmeasured-reader", 0)]; !b.treeRefused["f:data.json"] || explained {
		t.Fatalf("data.json: tree refused %v explained %v, want refused", b.treeRefused["f:data.json"], explained)
	}
	for name, r := range syntheticViews(t, b) {
		wantTree := name == "closure -reverse lib.py" // no stopper
		if got := b.TreeComplete(r.stoppers); got != wantTree {
			t.Errorf("%s: tree_complete %v, want r2's %v", name, got, wantTree)
		}
		for _, s := range b.StoppersOut(r.stoppers) {
			if s.Class != classMay {
				t.Errorf("%s: stopper %s class %q, want r2's may", name, s.ID, s.Class)
			}
		}
	}
	var cannot []string
	for _, row := range graphStopCodes {
		if row.Class == classCannot {
			cannot = append(cannot, row.Code)
		}
	}
	if len(cannot) < 2 {
		t.Fatalf("cannot codes %v: want outside-tree and order-unmodelled", cannot)
	}
	for _, code := range cannot {
		for _, kinds := range [][]string{nil, {"import"}, {"embed", "import"}, {"config-ref"}} {
			b := newGraph()
			b.kinds = Kinds{Deps: true, DepsKinds: kinds}
			b.addDeps([]deps.FileDeps{{Path: "y.json", Dialect: "json", Measured: true, Edges: []deps.Edge{},
				Unknowns: []deps.Unknown{{Code: deps.UnknownCode(code), Line: 1}}}})
			if c := b.stopperClass(depgraph.Stopper{ID: "f:y.json", Stops: b.nodes["f:y.json"]}); c != classMay {
				t.Fatalf("%s, followed %v: a kind-scoped read whose unknowns are all classed cannot must read may, got %s: %v", code, kinds, c, b.nodes["f:y.json"])
			}
		}
	}
}

// The converse: a measured Python read whose only unknown is classed cannot
// and not held inward (order-unmodelled; no reader emits it as a deps
// unknown). Commit 1's rule stops it inward with unmeasured-reader, and the
// scalar answers keep that stop; r2 counted the read explained and added none,
// so the tree reading ignores the stop: every stopper reads cannot and every
// answer is tree_complete, as in r2.
func TestTreeExplainedReadIgnoresScalarUnmeasured(t *testing.T) {
	tree := Tree{
		Inventory: []string{"f.py", "lib.py", "y.py"},
		Deps: []deps.FileDeps{
			{Path: "f.py", Dialect: "python", Measured: true, Edges: []deps.Edge{
				{Kind: deps.KindImport, To: "lib.py", Resolution: deps.ResolvedFile, Line: 1},
			}, Unknowns: []deps.Unknown{{Code: "order-unmodelled", Line: 2}}},
			{Path: "lib.py", Dialect: "python", Measured: true, Complete: true, Edges: []deps.Edge{}, Unknowns: []deps.Unknown{}},
			{Path: "y.py", Dialect: "python", Measured: true, Complete: true, Edges: []deps.Edge{}, Unknowns: []deps.Unknown{}},
		},
	}
	b := BuildGraph(tree, Kinds{Deps: true, DepsKinds: []string{"import"}}, lang.CapabilityMatrix{})
	if want := []depgraph.Stop{{Code: "order-unmodelled", Line: 2, Outward: true}, {Code: "unmeasured-reader"}}; !slices.Equal(b.nodes["f:f.py"], want) {
		t.Fatalf("f.py scalar stops %v, want commit 1's %v", b.nodes["f:f.py"], want)
	}
	if explained := b.treeExplained[stopKey("f:f.py", "unmeasured-reader", 0)]; b.treeRefused["f:f.py"] || !explained {
		t.Fatalf("f.py: tree refused %v explained %v, want explained", b.treeRefused["f:f.py"], explained)
	}
	for _, c := range []struct {
		seed     string
		opts     depgraph.WalkOptions
		complete bool     // commit 1
		stoppers []string // commit 1
	}{
		{"f:f.py", depgraph.WalkOptions{}, false, []string{"f:f.py=order-unmodelled:2:false,unmeasured-reader:0:true"}},
		{"f:y.py", depgraph.WalkOptions{Reverse: true}, false, []string{"f:f.py=unmeasured-reader:0:true"}},
	} {
		r, err := depgraph.Closure(b.g, []string{c.seed}, c.opts)
		if err != nil {
			t.Fatal(err)
		}
		if got := scalarStoppers(b, r.Stoppers); r.Complete != c.complete || !slices.Equal(got, c.stoppers) {
			t.Errorf("%s reverse=%v: complete %v stoppers %v, want commit 1's %v %v", c.seed, c.opts.Reverse, r.Complete, got, c.complete, c.stoppers)
		}
		if !b.TreeComplete(r.Stoppers) {
			t.Errorf("%s reverse=%v: tree_complete false, want r2's true", c.seed, c.opts.Reverse)
		}
		for _, s := range b.StoppersOut(r.Stoppers) {
			if s.Class != classCannot {
				t.Errorf("%s reverse=%v: stopper %s class %q, want cannot", c.seed, c.opts.Reverse, s.ID, s.Class)
			}
		}
	}
}

// The tree property: on random reads (graph_scalarstops_test.go's draw), the
// tree reading equals r2's frozen rule after applying the kind scope.
// Each read file's class equals r2's;
// in every view (forward and reverse closures, bounded and not, a cycle
// search, a path search) tree_complete equals r2's, every r2 stopper is a
// stopper with r2's class, and a stopper r2 did not have (commit 1's scalar
// stop on a read r2 counted explained) reads cannot. The draw must reach both
// cases where the two rules part.
func TestTreeReadingIsR2sOnRandomReads(t *testing.T) {
	pool := depsUnknownPool()
	refusedOnly, explainedOnly := 0, 0
	for i := range 4000 {
		rng := rand.New(rand.NewPCG(0x4C5840D2, uint64(i)))
		reads, followedSel := randomDepsReads(rng, pool)
		kinds := Kinds{Deps: true, DepsKinds: followedSel}
		b := BuildGraph(Tree{Deps: reads}, kinds, lang.CapabilityMatrix{})
		r2Stops := map[string][]depgraph.Stop{}
		for _, fd := range reads {
			id := "f:" + fd.Path
			scoped := scopedStopInput(fd, kinds.FollowedDepsKinds())
			r2Stops[id] = r2DepsStops(scoped, kinds.FollowedDepsKinds())
			if len(r2Stops[id]) > 0 || len(b.nodes[id]) > 0 {
				got := b.stopperClass(depgraph.Stopper{ID: id, Stops: b.nodes[id]})
				if want := r2Class(depgraph.Stopper{ID: id, Stops: r2Stops[id]}); got != want {
					t.Fatalf("draw %d %+v followed %v: class %s, r2's %s (stops %v, r2's %v)", i, fd, kinds.FollowedDepsKinds(), got, want, b.nodes[id], r2Stops[id])
				}
			}
			hasUR := func(ss []depgraph.Stop) bool { return slices.Contains(ss, depgraph.Stop{Code: "unmeasured-reader"}) }
			c1, _ := commitOneDepsStops(scoped, kinds.FollowedDepsKinds())
			switch {
			case hasUR(r2Stops[id]) && !hasUR(c1):
				refusedOnly++
			case hasUR(c1) && !hasUR(r2Stops[id]):
				explainedOnly++
			}
		}
		r2g := depgraph.Digraph{Arcs: b.g.Arcs}
		for _, n := range b.g.Nodes {
			if st, ok := r2Stops[n.ID]; ok {
				n.Stops = st
			}
			r2g.Nodes = append(r2g.Nodes, n)
		}
		check := func(view string, ss, r2ss []depgraph.Stopper) {
			if got, want := b.TreeComplete(ss), r2TreeComplete(r2ss); got != want {
				t.Fatalf("draw %d %s: tree_complete %v, r2's %v (stoppers %+v, r2's %+v)", i, view, got, want, ss, r2ss)
			}
			class := map[string]string{}
			for _, s := range ss {
				class[s.ID] = b.stopperClass(s)
			}
			for _, s := range r2ss {
				got, ok := class[s.ID]
				if !ok || got != r2Class(s) {
					t.Fatalf("draw %d %s: r2 stopper %s class %s, here %q (present %v)", i, view, s.ID, r2Class(s), got, ok)
				}
				delete(class, s.ID)
			}
			for id, c := range class {
				if c != classCannot {
					t.Fatalf("draw %d %s: stopper %s r2 did not have reads %s, want cannot", i, view, id, c)
				}
			}
		}
		for _, fd := range reads {
			seed := []string{"f:" + fd.Path}
			for _, depth := range []int{0, 1} {
				for _, rev := range []bool{false, true} {
					opts := depgraph.WalkOptions{Reverse: rev, Depth: depth}
					r, err := depgraph.Closure(b.g, seed, opts)
					if err != nil {
						t.Fatal(err)
					}
					r2, err := depgraph.Closure(r2g, seed, opts)
					if err != nil {
						t.Fatal(err)
					}
					check(fmt.Sprintf("closure %s depth %d reverse %v", seed[0], depth, rev), r.Stoppers, r2.Stoppers)
				}
			}
		}
		s, err := depgraph.StronglyConnected(b.g, nil)
		if err != nil {
			t.Fatal(err)
		}
		s2, err := depgraph.StronglyConnected(r2g, nil)
		if err != nil {
			t.Fatal(err)
		}
		check("cycles", s.Stoppers, s2.Stoppers)
		from, to := "f:"+reads[0].Path, "f:"+reads[len(reads)-1].Path
		p, err := depgraph.ShortestPath(b.g, from, to, nil)
		if err != nil {
			t.Fatal(err)
		}
		p2, err := depgraph.ShortestPath(r2g, from, to, nil)
		if err != nil {
			t.Fatal(err)
		}
		check("paths", p.Stoppers, p2.Stoppers)
	}
	if refusedOnly < 100 || explainedOnly < 20 {
		t.Fatalf("drawn: %d reads r2 stopped and commit 1 did not, %d commit 1 stopped and r2 did not; want both", refusedOnly, explainedOnly)
	}
}

// r2TreeComplete is r2's tree_complete: no stopper is may by r2Class.
func r2TreeComplete(ss []depgraph.Stopper) bool {
	return !slices.ContainsFunc(ss, func(s depgraph.Stopper) bool { return r2Class(s) == classMay })
}

// K471: two reads of one path share one node, and depgraph merges equal stops.
// The class skips only the unmeasured-reader stop (line 0) that addDeps added
// for an explained read, and only while no other cause put that stop there: a
// second read carrying an unmeasured-reader unknown at line 0 makes the class
// may in either order. Two explained reads, or an explained read beside a
// clean one, stay cannot. The scalar stops are commit 1's per read, in order.
func TestTreeClassSoundOverDuplicatePathReads(t *testing.T) {
	explained := deps.FileDeps{Path: "f.py", Dialect: "python", Measured: true, Edges: []deps.Edge{},
		Unknowns: []deps.Unknown{{Code: "order-unmodelled", Line: 2}}}
	unmeasured := deps.FileDeps{Path: "f.py", Dialect: "python", Measured: true, Complete: true, Edges: []deps.Edge{},
		Unknowns: []deps.Unknown{{Code: deps.UnknownUnmeasuredReader, Line: 0}}}
	clean := deps.FileDeps{Path: "f.py", Dialect: "python", Measured: true, Complete: true, Edges: []deps.Edge{}, Unknowns: []deps.Unknown{}}
	for _, c := range []struct {
		name  string
		reads []deps.FileDeps
		want  string
	}{
		{"explained, then an unmeasured-reader unknown", []deps.FileDeps{explained, unmeasured}, classMay},
		{"an unmeasured-reader unknown, then explained", []deps.FileDeps{unmeasured, explained}, classMay},
		{"explained twice", []deps.FileDeps{explained, explained}, classCannot},
		{"explained, then clean", []deps.FileDeps{explained, clean}, classCannot},
		{"clean, then explained", []deps.FileDeps{clean, explained}, classCannot},
	} {
		kinds := Kinds{Deps: true, DepsKinds: []string{"import"}}
		b := BuildGraph(Tree{Inventory: []string{"f.py"}, Deps: c.reads}, kinds, lang.CapabilityMatrix{})
		var want []depgraph.Stop
		for _, fd := range c.reads {
			s, _ := commitOneDepsStops(fd, kinds.FollowedDepsKinds())
			want = append(want, s...)
		}
		if !slices.Equal(b.nodes["f:f.py"], want) {
			t.Fatalf("%s: scalar stops %v, want commit 1's %v", c.name, b.nodes["f:f.py"], want)
		}
		r, err := depgraph.Closure(b.g, []string{"f:f.py"}, depgraph.WalkOptions{})
		if err != nil {
			t.Fatal(err)
		}
		out := b.StoppersOut(r.Stoppers)
		if len(out) != 1 || out[0].ID != "f:f.py" || out[0].Class != c.want {
			t.Errorf("%s: stoppers %+v, want f:f.py class %s", c.name, out, c.want)
		}
		if got := b.TreeComplete(r.Stoppers); got != (c.want == classCannot) {
			t.Errorf("%s: tree_complete %v, want %v", c.name, got, c.want == classCannot)
		}
	}
}

// duplicatePathReads gives reads a second or third read of the same path and
// dialect (K471), each placed at a random position: one carrying an
// unmeasured-reader unknown at line 0, one of the explained shape (measured,
// incomplete, no complete_kinds, order-unmodelled alone), or a random read.
func duplicatePathReads(rng *rand.Rand, reads []deps.FileDeps, pool []string) []deps.FileDeps {
	out := slices.Clone(reads)
	for _, fd := range reads {
		for range 2 {
			if rng.IntN(2) != 0 {
				continue
			}
			d := deps.FileDeps{Path: fd.Path, Dialect: fd.Dialect, Edges: []deps.Edge{}, Unknowns: []deps.Unknown{}}
			switch rng.IntN(4) {
			case 0:
				d.Measured, d.Complete = rng.IntN(2) == 0, rng.IntN(2) == 0
				d.Unknowns = []deps.Unknown{{Code: deps.UnknownUnmeasuredReader, Line: 0}}
			case 1:
				d.Measured = true
				d.Unknowns = []deps.Unknown{{Code: "order-unmodelled", Line: 1 + rng.IntN(3)}}
			default:
				d.Measured, d.Trusted, d.Complete = rng.IntN(2) == 0, rng.IntN(4) == 0, rng.IntN(4) == 0
				if rng.IntN(2) == 0 {
					d.CompleteKinds = []deps.Kind{}
					for _, k := range depsKindNames {
						if rng.IntN(2) == 0 {
							d.CompleteKinds = append(d.CompleteKinds, deps.Kind(k))
						}
					}
				}
				for _, code := range pool {
					if rng.IntN(len(pool)/2) == 0 {
						d.Unknowns = append(d.Unknowns, deps.Unknown{Code: deps.UnknownCode(code), Line: rng.IntN(4)})
					}
				}
			}
			out = slices.Insert(out, rng.IntN(len(out)+1), d)
		}
	}
	return out
}

// The tree property over several reads of one path (K471): on random reads
// with duplicated paths, apply the kind scope per read before taking each
// node's scalar stops in commit 1's read order. Its class is sound: may whenever any read of the node is
// unexplained and stops under r2's rule, or carries an unknown classed may,
// and cannot otherwise. The draw must reach a node where an explained read's
// own unmeasured-reader stop meets a read carrying that unknown at line 0.
func TestTreeClassSoundOnRandomDuplicatePathReads(t *testing.T) {
	pool := depsUnknownPool()
	met := 0
	for i := range 4000 {
		rng := rand.New(rand.NewPCG(0x4C5840D3, uint64(i)))
		reads, followedSel := randomDepsReads(rng, pool)
		reads = duplicatePathReads(rng, reads, pool)
		kinds := Kinds{Deps: true, DepsKinds: followedSel}
		followed := kinds.FollowedDepsKinds()
		b := BuildGraph(Tree{Deps: reads}, kinds, lang.CapabilityMatrix{})
		scalar := map[string][]depgraph.Stop{}
		may := map[string]bool{}
		ownStop, carries := map[string]bool{}, map[string]bool{}
		for _, fd := range reads {
			id := "f:" + fd.Path
			fd = scopedStopInput(fd, followed)
			c1, _ := commitOneDepsStops(fd, followed)
			scalar[id] = append(scalar[id], c1...)
			// Each rule adds at most one stop to the read's unknowns.
			r2Stopped := len(r2DepsStops(fd, followed)) > len(fd.Unknowns)
			if r2Stopped || slices.ContainsFunc(fd.Unknowns, func(u deps.Unknown) bool { return stopClassMay(string(u.Code)) }) {
				may[id] = true
			}
			if len(c1) > len(fd.Unknowns) && !r2Stopped {
				ownStop[id] = true
			}
			if slices.ContainsFunc(fd.Unknowns, func(u deps.Unknown) bool { return u.Code == deps.UnknownUnmeasuredReader && u.Line == 0 }) {
				carries[id] = true
			}
		}
		for id, want := range scalar {
			if !slices.Equal(b.nodes[id], want) {
				t.Fatalf("draw %d %s: scalar stops %v, want commit 1's %v", i, id, b.nodes[id], want)
			}
			if len(want) == 0 {
				continue
			}
			wantClass := classCannot
			if may[id] {
				wantClass = classMay
			}
			if got := b.stopperClass(depgraph.Stopper{ID: id, Stops: b.nodes[id]}); got != wantClass {
				t.Fatalf("draw %d %s: class %s, want %s (stops %v, reads %+v)", i, id, got, wantClass, b.nodes[id], reads)
			}
			if ownStop[id] && carries[id] {
				met++
			}
		}
	}
	if met < 20 {
		t.Fatalf("drawn: %d nodes where an explained read's own unmeasured-reader stop meets that unknown at line 0; want at least 20", met)
	}
	t.Logf("%d nodes met the K471 shape", met)
}

// A stopper is classed may exactly when it was refused for the tree or holds a
// may code that no explained read accounts for.
func TestStopperClassMatchesMayCodes(t *testing.T) {
	rng := rand.New(rand.NewPCG(8, 8))
	pool := depsUnknownPool()
	for i := range 500 {
		reads, _ := randomDepsReads(rng, pool)
		b := BuildGraph(Tree{Deps: reads}, Kinds{Deps: true}, lang0())
		for _, n := range b.g.Nodes {
			if len(n.Stops) == 0 {
				continue
			}
			may := b.treeRefused[n.ID] || slices.ContainsFunc(n.Stops, func(st depgraph.Stop) bool {
				return stopClassMay(st.Code) && !b.treeExplained[stopKey(n.ID, st.Code, st.Line)]
			})
			if got := b.stopperClass(depgraph.Stopper{ID: n.ID, Stops: n.Stops}); (got == classMay) != may {
				t.Fatalf("tree %d: stopper %s is classed %s, may codes say %v", i, n.ID, got, may)
			}
		}
	}
}
