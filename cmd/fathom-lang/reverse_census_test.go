package main

import (
	"fmt"
	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// Fixture controls of the LX-43b C2 counter (reverse_census_oracle_test.go).
// They run by default; the census itself is opt-in.

// lx43bReadDir reads a fixture directory the way the counter reads a pair's
// NEW tree.
func lx43bReadDir(t *testing.T, root string, trust string) (compose.Tree, map[string]bool) {
	t.Helper()
	repo, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	tree, readers, err := lx43bReadTree(t, repo, trust)
	if err != nil {
		t.Fatal(err)
	}
	return tree, readers
}

func lx43bWrite(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, text := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestLX43bCounterFixtureControls(t *testing.T) {
	// a.py -> b.py: what depends on b is a, and nothing outside stops.
	tree, readers := lx43bReadDir(t, lx43bWrite(t, map[string]string{"a.py": "import b\n", "b.py": "X = 1\n"}), "")
	c := lx43bCountTree(t, tree, readers, []string{"f:b.py"})
	if !c.A.PerSeedComplete() || !c.A.Joint.Tree || !c.B.PerSeedComplete() {
		t.Fatalf("a.py -> b.py: A per-seed %v joint %v, B per-seed %v, want complete", c.A.PerSeedComplete(), c.A.Joint.Tree, c.B.PerSeedComplete())
	}
	if got := c.A.Joint.Reached; got != 2 {
		t.Fatalf("a.py -> b.py: reached %d, want 2 (b and a)", got)
	}

	// Adding README.md flips it: a file with no dependency reader outside the
	// set carries may stops, and README is the named stopper.
	tree, readers = lx43bReadDir(t, lx43bWrite(t, map[string]string{"a.py": "import b\n", "b.py": "X = 1\n", "README.md": "# r\n"}), "")
	c = lx43bCountTree(t, tree, readers, []string{"f:b.py"})
	if c.A.PerSeedComplete() || c.A.Joint.Tree {
		t.Fatal("README.md outside the set: want the pair incomplete")
	}
	if len(c.A.Joint.May) != 1 || c.A.Joint.May[0].ID != "f:README.md" || c.A.Joint.May[0].Group != lx43bNonCode {
		t.Fatalf("README pair stoppers %+v, want exactly f:README.md in group %s", c.A.Joint.May, lx43bNonCode)
	}
	if !slices.Contains(c.A.Joint.May[0].Codes, "unmeasured-reader") || !slices.Contains(c.A.Joint.May[0].Codes, "unsupported-construct") {
		t.Fatalf("README codes %v, want unsupported-construct and unmeasured-reader", c.A.Joint.May[0].Codes)
	}
	// The counterfactual classes non-code files cannot: only README stopped it.
	if !c.Counter.PerSeedComplete() || !c.Counter.Joint.Tree {
		t.Fatal("README pair under the non-code counterfactual: want complete")
	}
	// K534: the counterfactual drops the non-code stoppers only. A pair stopped
	// by README and by an outside .py whose import is computed stays stopped
	// under it, by the .py alone.
	tree, readers = lx43bReadDir(t, lx43bWrite(t, map[string]string{"a.py": "import b\n", "b.py": "X = 1\n", "README.md": "# r\n",
		"z.py": "import importlib\n\nm = importlib.import_module(name)\n"}), "")
	c = lx43bCountTree(t, tree, readers, []string{"f:b.py"})
	if c.A.PerSeedComplete() || len(c.A.Joint.May) != 2 {
		t.Fatalf("README plus dynamic z.py: A per-seed %v stoppers %+v, want stopped by both", c.A.PerSeedComplete(), c.A.Joint.May)
	}
	if c.Counter.PerSeedComplete() || c.Counter.Joint.Tree || len(c.Counter.Joint.May) != 1 || c.Counter.Joint.May[0].ID != "f:z.py" ||
		c.Counter.Joint.May[0].Group != lx43bCode || !slices.Contains(c.Counter.Joint.May[0].Codes, "dynamic-import") {
		t.Fatalf("README plus dynamic z.py under the non-code counterfactual: per-seed %v joint %v stoppers %+v, want stopped by z.py (code, dynamic-import) alone",
			c.Counter.PerSeedComplete(), c.Counter.Joint.Tree, c.Counter.Joint.May)
	}

	// K533: the walk is unbounded. A chain a.py -> b.py -> c.py seeded at c.py
	// reaches all three; a depth-1 walk would stop at b.py.
	tree, readers = lx43bReadDir(t, lx43bWrite(t, map[string]string{"a.py": "import b\n", "b.py": "import c\n", "c.py": "X = 1\n"}), "")
	c = lx43bCountTree(t, tree, readers, []string{"f:c.py"})
	if got := c.A.PerSeed[0].Reached; got != 3 || !c.A.PerSeedComplete() || !c.A.Joint.Tree {
		t.Fatalf("a.py -> b.py -> c.py from c.py: reached %d tree %v, want 3 and tree_complete", got, c.A.PerSeedComplete())
	}

	// A pair whose only outside stop is classed cannot reads complete: a.py
	// carries only outside-tree and sits outside what depends on b.py. The
	// scalar answer still stops on it (F28-R3), the tree answer does not.
	tree, readers = lx43bReadDir(t, outsideTreeRoot, "")
	c = lx43bCountTree(t, tree, readers, []string{"f:b.py"})
	if !c.A.PerSeedComplete() || !c.A.Joint.Tree || c.A.Joint.Complete || c.A.Joint.Stoppers != 1 || len(c.A.Joint.May) != 0 {
		t.Fatalf("cannot-only pair: tree %v complete %v stoppers %d may %d, want tree complete with one cannot stopper",
			c.A.Joint.Tree, c.A.Joint.Complete, c.A.Joint.Stoppers, len(c.A.Joint.May))
	}

	// A removed file is not a seed: the counter takes seeds from the caller,
	// and lx43bSeeds keeps added, modified and type-changed rows only.
	// K532: seeds are the language's own files; a changed Go file is not a
	// Python seed.
	rows := []diffRow{{status: "A", from: "n.py"}, {status: "M", from: "m.py"}, {status: "D", from: "gone.py"}, {status: "T", from: "t.py"}, {status: "M", from: "x.go"}}
	dialects := map[string]string{"n.py": "python", "m.py": "python", "gone.py": "python", "t.py": "python", "x.go": "go"}
	got := lx43bSeeds(rows, dialects, "python")
	if slices.Contains(got, "f:x.go") {
		t.Fatalf("python seeds %v carry the changed Go file", got)
	}
	if !slices.Equal(got, []string{"f:m.py", "f:n.py", "f:t.py"}) {
		t.Fatalf("seeds %v, want added, modified and type-changed only", got)
	}
	if got := lx43bSeeds(rows, dialects, "go"); !slices.Equal(got, []string{"f:x.go"}) {
		t.Fatalf("go seeds %v, want f:x.go", got)
	}
}

// Count B (load arcs plus config-ref) against count A (K535). Neither bounds the
// other. B follows more arcs, so its reached set holds A's and can pull an A
// stopper inside. B also adds stops: graph.go addDeps computes the
// unmeasured-reader stop and the tree refusal against the followed kinds, so a
// read whose complete_kinds covers the load arcs but not config-ref stops under
// B only, and a followed config-ref arc to a directory declares a node that
// carries directory-dependency. What holds is lx43bBOverA: an A may stopper
// outside B's reached set is a B may stopper. lx43bCountTree asserts it on every
// closure it counts.
func TestLX43bCountBAgainstA(t *testing.T) {
	readers := map[string]bool{"go": true, "javascript": true, "json": true, "python": true, "typescript": true}
	// B above A: the seed is a manifest that a JavaScript file with a dynamic
	// import names by config-ref. Under A the importer is outside and may; under
	// B it is inside.
	above := compose.Tree{
		Inventory: []string{"index.js", "package.json"},
		Deps: []deps.FileDeps{
			{Path: "index.js", Dialect: "javascript", Measured: true, Edges: []deps.Edge{
				{Kind: deps.KindConfigRef, To: "package.json", Resolution: deps.ResolvedFile},
			}, Unknowns: []deps.Unknown{{Code: deps.UnknownDynamicImport, Line: 3}}},
			{Path: "package.json", Dialect: "json", CompleteKinds: []deps.Kind{deps.KindEmbed, deps.KindImport}},
		},
	}
	c := lx43bCountTree(t, above, readers, []string{"f:package.json"})
	if c.A.PerSeedComplete() || !c.B.PerSeedComplete() || c.B.Joint.Reached <= c.A.Joint.Reached {
		t.Fatalf("config-ref into the set: A %v B %v reached A %d B %d, want B complete above A with a larger set",
			c.A.PerSeedComplete(), c.B.PerSeedComplete(), c.A.Joint.Reached, c.B.Joint.Reached)
	}
	// The relation is directional: read the other way round it fails here, so
	// the check lx43bCountTree runs can fire.
	if lx43bBOverA(c.B.Joint, c.A.Joint) == "" {
		t.Fatal("lx43bBOverA with A and B swapped: want a violation (B reaches index.js, A does not)")
	}
	// B below A by a directory node: a followed config-ref arc to a directory
	// declares a node that carries directory-dependency (may) outside the set.
	below := compose.Tree{
		Inventory: []string{"app.go", "lib.go"},
		Deps: []deps.FileDeps{
			{Path: "app.go", Dialect: "go", Measured: true, Complete: true, Edges: []deps.Edge{
				{Kind: deps.KindImport, To: "lib.go", Resolution: deps.ResolvedFile, Line: 1},
				{Kind: deps.KindConfigRef, To: "vendor", Resolution: deps.ResolvedDirectory},
			}, Unknowns: []deps.Unknown{}},
			{Path: "lib.go", Dialect: "go", Measured: true, Complete: true, Edges: []deps.Edge{}, Unknowns: []deps.Unknown{}},
		},
	}
	c = lx43bCountTree(t, below, readers, []string{"f:lib.go"})
	if !c.A.PerSeedComplete() || c.B.PerSeedComplete() || len(c.B.Joint.May) != 1 || c.B.Joint.May[0].ID != "d:vendor/" {
		t.Fatalf("config-ref to a directory: A %v B %v B stoppers %+v, want A complete and B stopped by d:vendor/",
			c.A.PerSeedComplete(), c.B.PerSeedComplete(), c.B.Joint.May)
	}
	// B below A by a stop on a file both graphs hold, with the same reached
	// set: an outside read whose complete_kinds covers the load arcs and not
	// config-ref is unstopped under A and stopped (unmeasured-reader, refused)
	// under B.
	kinds := compose.Tree{
		Inventory: []string{"a.go", "b.go", "conf.json"},
		Deps: []deps.FileDeps{
			{Path: "a.go", Dialect: "go", Measured: true, Complete: true, Edges: []deps.Edge{
				{Kind: deps.KindImport, To: "b.go", Resolution: deps.ResolvedFile, Line: 1},
			}, Unknowns: []deps.Unknown{}},
			{Path: "b.go", Dialect: "go", Measured: true, Complete: true, Edges: []deps.Edge{}, Unknowns: []deps.Unknown{}},
			{Path: "conf.json", Dialect: "json", Edges: []deps.Edge{}, Unknowns: []deps.Unknown{},
				CompleteKinds: []deps.Kind{deps.KindBuildInput, deps.KindEmbed, deps.KindImport}},
		},
	}
	c = lx43bCountTree(t, kinds, readers, []string{"f:b.go"})
	if !c.A.PerSeedComplete() || c.B.PerSeedComplete() || c.A.Joint.Reached != c.B.Joint.Reached ||
		len(c.B.Joint.May) != 1 || c.B.Joint.May[0].ID != "f:conf.json" || !slices.Contains(c.B.Joint.May[0].Codes, "unmeasured-reader") {
		t.Fatalf("complete_kinds without config-ref: A %v B %v reached A %d B %d B stoppers %+v, want A complete and B stopped by f:conf.json on the same set",
			c.A.PerSeedComplete(), c.B.PerSeedComplete(), c.A.Joint.Reached, c.B.Joint.Reached, c.B.Joint.May)
	}
}

// The joint closure against the per-seed gate. In an unbounded reverse walk
// the joint reached set is the union of the per-seed sets and the stoppers of
// a node do not depend on the seeds, so the joint stoppers are the
// intersection of the per-seed stoppers. Every seed complete implies joint
// complete, and the joint answer can be complete when no single seed is.
func TestLX43bJointIsIntersection(t *testing.T) {
	readers := map[string]bool{"python": true}
	file := func(p string, to string, may bool) deps.FileDeps {
		fd := deps.FileDeps{Path: p, Dialect: "python", Measured: true, Complete: !may, Edges: []deps.Edge{}, Unknowns: []deps.Unknown{}}
		if to != "" {
			fd.Edges = append(fd.Edges, deps.Edge{Kind: deps.KindImport, To: to, Resolution: deps.ResolvedFile, Line: 1})
		}
		if may {
			fd.Unknowns = append(fd.Unknowns, deps.Unknown{Code: deps.UnknownDynamicImport, Line: 2})
		}
		return fd
	}
	tree := compose.Tree{
		Inventory: []string{"a.py", "b.py", "x.py", "y.py"},
		Deps:      []deps.FileDeps{file("a.py", "", false), file("b.py", "", false), file("x.py", "b.py", true), file("y.py", "a.py", true)},
	}
	c := lx43bCountTree(t, tree, readers, []string{"f:a.py", "f:b.py"})
	if c.A.PerSeed[0].Tree || c.A.PerSeed[1].Tree || c.A.PerSeedComplete() || !c.A.Joint.Tree {
		t.Fatalf("crossed importers: per-seed %v %v joint %v, want both seeds stopped and the joint answer complete",
			c.A.PerSeed[0].Tree, c.A.PerSeed[1].Tree, c.A.Joint.Tree)
	}
	// lx43bCountTree fails the test itself when the joint stoppers are not the
	// intersection; a pair with one stopper outside every set stays stopped.
	tree.Inventory = append(tree.Inventory, "z.py")
	tree.Deps = append(tree.Deps, file("z.py", "", true))
	c = lx43bCountTree(t, tree, readers, []string{"f:a.py", "f:b.py"})
	if c.A.Joint.Tree || len(c.A.Joint.May) != 1 || c.A.Joint.May[0].ID != "f:z.py" {
		t.Fatalf("z.py outside both sets: joint %v stoppers %+v, want stopped by z.py alone", c.A.Joint.Tree, c.A.Joint.May)
	}
}

// Re-reading with explicit trust preserves measured admission for built-in Go.
func TestLX43bTrustColumnPreservesMeasuredGo(t *testing.T) {
	root := lx43bWrite(t, map[string]string{"go.mod": "module example.test/m\n\ngo 1.22\n", "a.go": "package m\n\nfunc A() {}\n"})
	plain, _ := lx43bReadDir(t, root, "")
	trusted, _ := lx43bReadDir(t, root, "go")
	find := func(tree compose.Tree) deps.FileDeps {
		for _, fd := range tree.Deps {
			if fd.Path == "a.go" {
				return fd
			}
		}
		t.Fatal("a.go not read")
		return deps.FileDeps{}
	}
	for _, tree := range []compose.Tree{plain, trusted} {
		fd := find(tree)
		if !fd.Measured || fd.Trusted || !fd.Complete || len(fd.Unknowns) != 0 {
			t.Fatalf("Go admission changed across the trust column: %+v", fd)
		}
	}
}

// lx43bFakeKinds builds one lx43bKinds from per-seed tree_complete answers and the joint one.
func lx43bFakeKinds(joint bool, perSeed ...bool) lx43bKinds {
	k := lx43bKinds{Joint: lx43bClosure{Tree: joint}}
	for _, ok := range perSeed {
		k.PerSeed = append(k.PerSeed, lx43bClosure{Tree: ok})
	}
	return k
}

func lx43bFakeCount(a lx43bKinds) lx43bCount {
	return lx43bCount{A: a, B: a, Counter: a}
}

// lx43bFakePair is one eligible pair of one language run through the verdict.
func lx43bFakePair(lang string, i int, c lx43bCount) lx43bPair {
	rec := lx43bPair{Repo: "r", Child: fmt.Sprintf("%012d", i), Language: lang, Status: lx43bEligible, Seeds: len(c.A.PerSeed),
		UnreadSeeds: []string{}, Skips: []string{}, Blocking: []string{}, JointA: []lx43bStop{}, JointB: []lx43bStop{}}
	return lx43bVerdict(rec, c, nil)
}

// K563: the official numerator is the per-seed A gate, and the call reads the
// eligible-pair denominator. An eligible pair whose seeds each stop but whose
// joint closure is complete counts under a_joint, not c2_a, and the language
// stays at CEILING.
func TestLX43bVerdictNumeratorIsPerSeedA(t *testing.T) {
	rec := lx43bFakePair("go", 1, lx43bFakeCount(lx43bFakeKinds(true, false, true)))
	if rec.A || !rec.AJoint {
		t.Fatalf("per-seed A %v joint %v, want false and true", rec.A, rec.AJoint)
	}
	_, sums := lx43bReport([]lx43bPair{rec}, 1, 1, nil)
	for _, s := range sums {
		if s.Language != "go" {
			continue
		}
		if s.Eligible != 1 || s.Counts["c2_a"] != 0 || s.Counts["a_joint"] != 1 || s.Verdict != "CEILING" {
			t.Fatalf("go: eligible %d c2_a %d a_joint %d verdict %q, want 1, 0, 1, CEILING", s.Eligible, s.Counts["c2_a"], s.Counts["a_joint"], s.Verdict)
		}
	}
}

// K563: C3 divides by the eligible pairs, not the touching ones. 30 of 100
// eligible pairs clear (30% >= 20%, and >= 30 pairs for C4) while 60 touching
// pairs sit outside the eligible set, so 30 of 160 touching would be 18.75%.
func TestLX43bC3DenominatorIsEligiblePairs(t *testing.T) {
	var recs []lx43bPair
	for i := 0; i < 100; i++ {
		recs = append(recs, lx43bFakePair("python", i, lx43bFakeCount(lx43bFakeKinds(i < 30, i < 30))))
	}
	for i := 0; i < 60; i++ {
		recs = append(recs, lx43bPair{Repo: "r", Child: fmt.Sprintf("x%011d", i), Language: "python", Status: lx43bRemovedOnly, UnreadSeeds: []string{}})
	}
	_, sums := lx43bReport(recs, len(recs), len(recs), nil)
	for _, s := range sums {
		if s.Language != "python" {
			continue
		}
		if s.Eligible != 100 || s.Touching != 160 || s.Counts["c2_a"] != 30 || !s.C3 || !s.C4 || s.Verdict != "GO" {
			t.Fatalf("python: eligible %d touching %d c2_a %d C3 %v C4 %v verdict %q, want 100, 160, 30, true, true, GO",
				s.Eligible, s.Touching, s.Counts["c2_a"], s.C3, s.C4, s.Verdict)
		}
	}
}

// K564: the non-code counterfactual drops non-code stoppers only. A unread,
// directory, code or other stopper keeps the closure incomplete.
func TestLX43bCounterfactualDropsNonCodeOnly(t *testing.T) {
	for _, group := range []string{lx43bUnread, lx43bDirectory, lx43bCode, lx43bOther} {
		x := lx43bClosure{Tree: false, May: []lx43bStop{{ID: "n", Group: group, Codes: []string{"x"}}, {ID: "r", Group: lx43bNonCode, Codes: []string{"unmeasured-reader"}}}}
		y := lx43bCounter(x)
		if y.Tree || len(y.May) != 1 || y.May[0].Group != group {
			t.Fatalf("%s stopper beside a non-code one: tree %v stoppers %+v, want stopped by the %s stopper alone", group, y.Tree, y.May, group)
		}
	}
	if y := lx43bCounter(lx43bClosure{May: []lx43bStop{{ID: "r", Group: lx43bNonCode}}}); !y.Tree || len(y.May) != 0 {
		t.Fatalf("non-code stopper alone: tree %v stoppers %+v, want complete", y.Tree, y.May)
	}
}
