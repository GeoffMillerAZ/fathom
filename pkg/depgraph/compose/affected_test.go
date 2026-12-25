package compose

import (
	"errors"
	"fmt"
	"maps"
	"math/rand"
	"reflect"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func affected(t *testing.T, b *Graph, changed ...string) Affected {
	t.Helper()
	got, err := ComputeAffected(b, changed, nil)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func affectedPaths(files []AffectedFile) []string {
	out := []string{}
	for _, f := range files {
		out = append(out, f.Path)
	}
	return out
}

func stopperIDs(ss []StopperOut) []string {
	out := []string{}
	for _, s := range ss {
		out = append(out, s.ID)
	}
	return out
}

func TestComputeAffectedSeededTrees(t *testing.T) {
	goTree := map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.22\n",
		"lib/lib.go":    "package lib\n\nfunc F() {}\n",
		"lib/l_test.go": "package lib\n\nimport \"testing\"\n\nfunc TestF(t *testing.T) { F() }\n",
		"use/use.go":    "package use\n\nimport \"example.com/m/lib\"\n\nfunc G() { lib.F() }\n",
		"other/o.go":    "package other\n",
	}
	for _, c := range []struct {
		name                             string
		files                            map[string]string
		kinds                            Kinds
		changed                          []string
		core, widened, stoppers, outside []string
	}{
		{
			name:    "whole reads give an exact core",
			files:   map[string]string{"a.ts": "import './b';\n", "b.ts": "import './c';\n", "c.ts": "export {};\n", "d.ts": "export {};\n"},
			kinds:   importOnly,
			changed: []string{"c.ts"},
			core:    []string{"a.ts", "b.ts", "c.ts"}, widened: []string{}, stoppers: []string{},
		},
		{
			// h.ts hides an arc, so it and its importer may be affected. k.ts is known
			// to import the change, and what else it hides keeps it out of the core.
			name: "a hidden arc widens",
			files: map[string]string{
				"c.ts": "export {};\n", "h.ts": "import(process.argv[2]);\n", "i.ts": "import './h';\n",
				"k.ts": "import './c';\nimport(process.argv[2]);\n", "z.ts": "export {};\n",
			},
			kinds:   importOnly,
			changed: []string{"c.ts"},
			core:    []string{"c.ts"}, widened: []string{"h.ts", "i.ts", "k.ts"}, stoppers: []string{"f:h.ts", "f:k.ts"},
		},
		{
			name:    "what the changed file hides is not a stopper",
			files:   map[string]string{"a.ts": "import './h';\n", "h.ts": "import(process.argv[2]);\n", "z.ts": "export {};\n"},
			kinds:   importOnly,
			changed: []string{"h.ts"},
			core:    []string{"a.ts", "h.ts"}, widened: []string{}, stoppers: []string{},
		},
		{
			name:    "a name outside the tree cannot hide",
			files:   map[string]string{"a.py": "import os\nimport b\n", "b.py": "x = 1\n", "c.py": "import os\n"},
			kinds:   importOnly,
			changed: []string{"b.py"},
			core:    []string{"a.py", "b.py"}, widened: []string{}, stoppers: []string{},
		},
		{
			name:    "a deleted file widens to every file",
			files:   map[string]string{"a.py": "import gone\n", "c.py": "x = 1\n"},
			kinds:   importOnly,
			changed: []string{"gone.py"},
			core:    []string{"gone.py"}, widened: []string{"a.py", "c.py"}, stoppers: []string{"f:gone.py"},
		},
		{
			name: "Go packages and their tests", files: goTree, kinds: Kinds{Deps: true}, changed: []string{"lib/lib.go"},
			core: []string{"lib/l_test.go", "lib/lib.go", "use/use.go"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := affected(t, loadReach(t, c.files, c.kinds), c.changed...)
			if core := affectedPaths(got.Core); !slices.Equal(core, c.core) {
				t.Errorf("core %v, want %v", core, c.core)
			}
			if c.widened == nil {
				if slices.Contains(affectedPaths(got.Widened), "other/o.go") {
					t.Errorf("widened %v holds an unrelated file", affectedPaths(got.Widened))
				}
				return
			}
			if widened := affectedPaths(got.Widened); !slices.Equal(widened, c.widened) {
				t.Errorf("widened %v, want %v", widened, c.widened)
			}
			if ids := stopperIDs(got.Stoppers); !slices.Equal(ids, c.stoppers) {
				t.Errorf("stoppers %v, want %v", ids, c.stoppers)
			}
			for _, s := range got.Stoppers {
				if s.Class != classMay || len(s.Stops) == 0 {
					t.Errorf("stopper without a ground: %+v", s)
				}
			}
		})
	}
}

// A stop code the table does not know may hide an arc.
func TestComputeAffectedUnknownCodeWidens(t *testing.T) {
	for code, widens := range map[string]bool{"a-code-from-later": true, "outside-tree": false} {
		b := newGraph()
		b.kinds = importOnly
		b.addFile("changed")
		b.addFile("other")
		b.stop("f:other", code, 1, "")
		b.finish()
		got := affected(t, b, "changed")
		if (len(got.Widened) == 1) != widens || (len(got.Stoppers) == 1) != widens {
			t.Errorf("%s: widened %v stoppers %v, want widening %v", code, got.Widened, got.Stoppers, widens)
		}
	}
}

// A candidate arc rests on an equal name, so it widens and never enters the
// core. An arc to a symbol of the changed file counts.
func TestComputeAffectedCandidateAndSymbolArcs(t *testing.T) {
	b := newGraph()
	b.kinds = Kinds{ImageName: true}
	for _, p := range []string{"changed", "candidate", "certain", "other"} {
		b.addFile(p)
	}
	symbol := b.addSymbol("changed", b.symRef("changed", "job"))
	b.arc("f:candidate", symbol, arcImageName, 1, "")
	b.arc("f:certain", symbol, "order", 1, "")
	b.finish()
	got := affected(t, b, "changed")
	if core, widened := affectedPaths(got.Core), affectedPaths(got.Widened); !slices.Equal(core, []string{"certain", "changed"}) || !slices.Equal(widened, []string{"candidate"}) {
		t.Errorf("core %v widened %v", core, widened)
	}
	if slices.ContainsFunc(got.Widened, func(f AffectedFile) bool { return f.Reached }) {
		t.Errorf("an image-name arc marks a file: %+v", got.Widened)
	}
	if len(got.Stoppers) != 0 || !slices.Equal(got.UnvouchedKinds, []string{"image-name"}) {
		t.Errorf("unvouched %v", got.UnvouchedKinds)
	}
}

// A symbol key can hold text of the file, so a stopper names the file.
func TestComputeAffectedStoppersNameFiles(t *testing.T) {
	b := newGraph()
	b.kinds = Kinds{Order: true}
	b.addFile("changed")
	for _, key := range []string{"one", "two"} {
		b.stop(b.addSymbol("other", b.symRef("other", key)), "order-unresolved", 3, "no-target")
	}
	b.stop("f:other", "capability-partial", 0, "")
	b.finish()
	got := affected(t, b, "changed")
	want := []StopperOut{{ID: "f:other", Class: classMay, Stops: []StopOut{{Code: "capability-partial", Inward: true}, {Code: "order-unresolved", Line: 3, Reason: "no-target", Inward: true}}}}
	if !reflect.DeepEqual(got.Stoppers, want) || !slices.Equal(affectedPaths(got.Widened), []string{"other"}) {
		t.Errorf("stoppers %+v widened %v", got.Stoppers, got.Widened)
	}
}

func TestComputeAffectedNamesWhatItDoesNotProve(t *testing.T) {
	files := map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.22\n", "a/a.go": "package a\n", "b/b.go": "package b\n",
	}
	clean := map[string]string{"a.ts": "export {};\n", "b.ts": "export {};\n"}
	if got := affected(t, loadReach(t, clean, importOnly), "a.ts"); len(got.UnvouchedKinds) != 0 || len(got.UnfollowedKinds) != 0 {
		t.Errorf("import: unvouched %v unfollowed %v", got.UnvouchedKinds, got.UnfollowedKinds)
	}
	got := affected(t, loadReach(t, files, Kinds{Deps: true}), "go.mod")
	if !slices.Equal(got.UnvouchedKinds, []string{"build-input", "embed"}) || !slices.Equal(got.UnfollowedKinds, []string{"config-ref"}) {
		t.Errorf("load arcs: unvouched %v unfollowed %v", got.UnvouchedKinds, got.UnfollowedKinds)
	}
}

// A skipped arc into a directory counts for the superset files below it, and only
// when it comes from outside the superset. A feeder that was not selected is named.
func TestComputeAffectedNamesUnreadArcs(t *testing.T) {
	files := map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.22\n", "a/a.go": "package a\n", "b/b.go": "package b\n\nimport \"example.com/m/a\"\n\nvar _ = a.X\n",
	}
	for _, c := range []struct {
		name               string
		kinds              Kinds
		changed            string
		unfollowed, unread []string
	}{
		{"a skipped package import", Kinds{Deps: true, DepsKinds: []string{"build-input"}}, "a/a.go", []string{"config-ref", "import"}, []string{"build-context", "image-name", "links", "order"}},
		{"no import of the changed package", Kinds{Deps: true, DepsKinds: []string{"build-input"}}, "b/b.go", []string{"config-ref"}, []string{"build-context", "image-name", "links", "order"}},
		{"the import is followed", Kinds{Deps: true, DepsKinds: []string{"config-ref", "import"}}, "a/a.go", []string{}, []string{"build-context", "image-name", "links", "order"}},
	} {
		got := affected(t, loadReach(t, files, c.kinds), c.changed)
		if !slices.Equal(got.UnfollowedKinds, c.unfollowed) || !slices.Equal(got.UnreadFeeders, c.unread) {
			t.Errorf("%s: unfollowed %v unread %v, want %v %v; superset %v %v", c.name, got.UnfollowedKinds, got.UnreadFeeders, c.unfollowed, c.unread, affectedPaths(got.Core), affectedPaths(got.Widened))
		}
	}
	for _, c := range []struct {
		kinds  Kinds
		unread []string
	}{
		{Kinds{Links: true}, []string{"build-context", "deps", "image-name", "order"}},
		{Kinds{Order: true}, []string{"build-context", "deps", "image-name", "links"}},
		{Kinds{Links: true, Order: true, BuildContext: true, ImageName: true}, []string{"deps"}},
	} {
		b := newGraph()
		b.kinds = c.kinds
		b.addFile("changed")
		b.finish()
		if got := affected(t, b, "changed"); !slices.Equal(got.UnreadFeeders, c.unread) || !slices.Equal(got.UnfollowedKinds, DepsKindNames()) {
			t.Errorf("%v: unread %v unfollowed %v, want %v and every deps kind", c.kinds.Names(), got.UnreadFeeders, got.UnfollowedKinds, c.unread)
		}
	}
}

func TestComputeAffectedMarksRoles(t *testing.T) {
	b := loadReach(t, map[string]string{"a.ts": "export {};\n", "a.test.ts": "import './a';\n", "b.test.ts": "import './a';\n"}, importOnly)
	got, err := ComputeAffected(b, []string{"a.ts"}, []view.FileRole{{Path: "a.test.ts", Role: view.RoleTest}, {Path: "a.ts", Unknown: "why"}})
	if err != nil {
		t.Fatal(err)
	}
	want := []AffectedFile{{Path: "a.test.ts", Role: view.RoleTest}, {Path: "a.ts", RoleUnknown: "why"}, {Path: "b.test.ts", RoleUnknown: "the file was not classified"}}
	if !reflect.DeepEqual(got.Core, want) {
		t.Errorf("core %+v, want %+v", got.Core, want)
	}
}

func TestComputeAffectedRefusals(t *testing.T) {
	b := loadReach(t, map[string]string{"a.ts": "export {};\n"}, importOnly)
	var input InputError
	if _, err := ComputeAffected(b, []string{"../a.ts"}, nil); !errors.As(err, &input) {
		t.Errorf("a path out of the tree: %v", err)
	}
	b.roots = map[string]*Graph{}
	if _, err := ComputeAffected(b, []string{"a.ts"}, nil); !errors.As(err, &input) {
		t.Errorf("a multi-root graph: %v", err)
	}
	if got := affected(t, loadReach(t, map[string]string{"a.ts": "export {};\n"}, importOnly)); len(got.Core) != 0 || got.Core == nil || got.Changed == nil {
		t.Errorf("no changed file: %+v", got)
	}
}

// The operator property. Every arc of a random tree is written, some as a
// computed import the reader cannot place. The superset holds everything the
// real arcs reach, and the core holds only that. Then each written arc of an
// unchanged file goes: hidden, the file's coverage drops and it is a named
// stopper, and deleted, the answer is the answer of the smaller tree.
func TestComputeAffectedArcDeletionProperty(t *testing.T) {
	const n = 6
	name := func(i int) string { return fmt.Sprintf("m%d.ts", i) }
	type arcs = map[[2]int]bool
	check := func(label string, all, read arcs, changed []int) (*Graph, Affected) {
		files, hides := map[string]string{}, map[int]bool{}
		for i := range n {
			body := "export {};\n"
			for j := range n {
				switch arc := [2]int{i, j}; {
				case read[arc]:
					body += fmt.Sprintf("import './m%d';\n", j)
				case all[arc]:
					hides[i] = true
					body += "import(process.argv[2]);\n"
				}
			}
			files[name(i)] = body
		}
		isSeed := func(i int) bool { return slices.Contains(changed, i) }
		reaching := func(over arcs, targets []int) []string {
			var out []string
			for i := range n {
				dist := distances(n, over, i)
				if slices.ContainsFunc(targets, func(j int) bool { return dist[j] >= 0 }) {
					out = append(out, name(i))
				}
			}
			return out
		}
		exact := maps.Clone(read)
		maps.DeleteFunc(exact, func(a [2]int, _ bool) bool { return hides[a[0]] })
		wide := slices.Clone(changed)
		stoppers := []string{}
		for i := range n {
			if hides[i] {
				wide = append(wide, i)
				if !isSeed(i) {
					stoppers = append(stoppers, "f:"+name(i))
				}
			}
		}
		var seeds []string
		for _, i := range changed {
			seeds = append(seeds, name(i))
		}
		b := loadReach(t, files, importOnly)
		got := affected(t, b, seeds...)
		core := affectedPaths(got.Core)
		superset := slices.Sorted(slices.Values(slices.Concat(core, affectedPaths(got.Widened))))
		truth := reaching(all, changed)
		if want := reaching(exact, changed); !slices.Equal(core, want) {
			t.Fatalf("%s: core %v, want %v", label, core, want)
		}
		if want := reaching(read, wide); !slices.Equal(superset, want) {
			t.Fatalf("%s: superset %v, want %v", label, superset, want)
		}
		for _, p := range core {
			if !slices.Contains(truth, p) {
				t.Fatalf("%s: %s is in the core and nothing real reaches the change", label, p)
			}
		}
		for _, p := range truth {
			if !slices.Contains(superset, p) {
				t.Fatalf("%s: missed %s", label, p)
			}
		}
		if ids := stopperIDs(got.Stoppers); !slices.Equal(ids, stoppers) || len(got.UnvouchedKinds) != 0 {
			t.Fatalf("%s: stoppers %v, want %v, unvouched %v", label, ids, stoppers, got.UnvouchedKinds)
		}
		return b, got
	}
	hidden, changedAnswers, widened := 0, 0, 0
	for seed := range int64(12) {
		r := rand.New(rand.NewSource(seed))
		all, read := arcs{}, arcs{}
		for i := range n {
			for j := range n {
				if i != j && r.Intn(5) == 0 {
					all[[2]int{i, j}] = true
					if r.Intn(8) != 0 {
						read[[2]int{i, j}] = true
					}
				}
			}
		}
		changed := r.Perm(n)[:1+r.Intn(2)]
		base, before := check(fmt.Sprintf("seed %d", seed), all, read, changed)
		widened += len(before.Widened)
		for i := range n {
			for j := range n {
				arc := [2]int{i, j}
				id := coverageKey{"f:" + name(i), "import"}
				if !read[arc] || slices.Contains(changed, i) || base.coverage[id].State != coverage.Vouched {
					continue
				}
				less := maps.Clone(read)
				delete(less, arc)
				b, after := check(fmt.Sprintf("seed %d arc %v hidden", seed, arc), all, less, changed)
				if b.coverage[id].State == coverage.Vouched || reflect.DeepEqual(after, before) {
					t.Fatalf("seed %d arc %v: hidden, and neither the coverage nor the answer moved", seed, arc)
				}
				hidden++
				fewer := maps.Clone(all)
				delete(fewer, arc)
				if _, after := check(fmt.Sprintf("seed %d arc %v deleted", seed, arc), fewer, less, changed); !reflect.DeepEqual(after, before) {
					changedAnswers++
				}
			}
		}
	}
	if hidden == 0 || changedAnswers == 0 || widened == 0 {
		t.Fatalf("the seeds prove nothing: %d hidden, %d changed answers, %d widened", hidden, changedAnswers, widened)
	}
}

// b.py imports the changed file and holds a computed import, so it and its test
// are widened by a written import. c.py is widened only by its own stop.
func TestAffectedMarksReached(t *testing.T) {
	b := loadReach(t, map[string]string{
		"pkg/__init__.py": "",
		"pkg/a.py":        "X = 1\n",
		"pkg/b.py":        "import importlib\nfrom .a import X\n\ndef load(n):\n    return importlib.import_module(n)\n",
		"tests/test_b.py": "from pkg.b import X\n",
		"c.py":            "import importlib\n\ndef load(n):\n    return importlib.import_module(n)\n",
	}, importOnly)
	got := affected(t, b, "pkg/a.py")
	if core := affectedPaths(got.Core); !slices.Equal(core, []string{"pkg/a.py"}) {
		t.Errorf("core %v", core)
	}
	marks := map[string]bool{}
	for _, f := range got.Widened {
		marks[f.Path] = f.Reached
	}
	if want := map[string]bool{"c.py": false, "pkg/b.py": true, "tests/test_b.py": true}; !maps.Equal(marks, want) {
		t.Errorf("widened marks %v, want %v", marks, want)
	}
	// A changed file that is not in the tree has no arc to read.
	for _, f := range affected(t, b, "pkg/gone.py").Widened {
		if f.Reached {
			t.Errorf("%s is marked for a file that is not in the tree", f.Path)
		}
	}
}

// pytest loads a conftest.py for every test at or below its folder, so a test
// that imports nothing still rests on what its conftest.py reaches.
func TestComputeAffectedConftestWidensTests(t *testing.T) {
	b := loadReach(t, map[string]string{
		"pkg/a.py":                "X = 1\n",
		"tests/conftest.py":       "from pkg.a import X\n",
		"tests/test_plain.py":     "def test_x(env):\n    pass\n",
		"tests/sub/plain_test.py": "def test_y(env):\n    pass\n",
		"tests/helper.py":         "Y = 2\n",
		"other/test_other.py":     "def test_z():\n    pass\n",
	}, importOnly)
	got := affected(t, b, "pkg/a.py")
	all := append(affectedPaths(got.Core), affectedPaths(got.Widened)...)
	slices.Sort(all)
	want := []string{"pkg/a.py", "tests/conftest.py", "tests/sub/plain_test.py", "tests/test_plain.py"}
	if !slices.Equal(all, want) {
		t.Errorf("superset %v, want %v", all, want)
	}
}
