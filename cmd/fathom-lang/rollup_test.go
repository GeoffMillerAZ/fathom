package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func runRollupTest(t *testing.T, root string, extra ...string) rollupReport {
	t.Helper()
	var out, errw bytes.Buffer
	args := append([]string{"rollup", "-root", root}, extra...)
	code := run(context.Background(), args, nil, &out, &errw)
	var doc rollupReport
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil || code != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q: %v", code, &out, &errw, err)
	}
	return doc
}

func writeRollupTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func rollupUnitByID(t *testing.T, doc rollupReport, id string) rollupUnit {
	t.Helper()
	for _, u := range doc.Units {
		if u.ID == id {
			return u
		}
	}
	t.Fatalf("missing unit %s in %v", id, rollupIDs(doc))
	return rollupUnit{}
}

func rollupIDs(doc rollupReport) []string {
	var ids []string
	for _, u := range doc.Units {
		ids = append(ids, u.ID)
	}
	return ids
}

func rollupHasCause(u rollupUnit, code string) bool {
	return slices.ContainsFunc(u.Incomplete, func(c rollupCause) bool { return c.Code == code })
}

func TestRollupGoPartition(t *testing.T) {
	root := writeRollupTree(t, map[string]string{
		"go.mod":                "module example.com/m\n\ngo 1.24\n",
		"m.go":                  "package m\n\nimport \"example.com/m/sub\"\n\nvar _ = sub.X\n",
		"m2.go":                 "package m\n",
		"m_test.go":             "package m\n",
		"x_test.go":             "package m_test\n\nimport \"example.com/m\"\n\nvar _ = m.Y\n",
		"sub/s.go":              "package sub\n\nconst X = 1\n",
		"plat/p.go":             "package plat\n",
		"plat/p_windows.go":     "package plat\n",
		"tagged/t.go":           "//go:build linux\n\npackage tagged\n",
		"two/a.go":              "package a\n",
		"two/b.go":              "package b\n",
		"testdata/td.go":        "package td\n",
		"lib/vendor/v/v.go":     "package v\n",
		"_hidden/h.go":          "package h\n",
		"sub/_skip.go":          "package sub\n",
		"inner/go.mod":          "module example.com/inner\n\ngo 1.24\n",
		"inner/i.go":            "package inner\n",
		"inner/deep/d.go":       "package deep\n",
		"README.md":             "text\n",
		"sub/notes.txt":         "text\n",
		"inner/deep/d_test.go":  "package deep\n",
		"plat/q_amd64_test.go":  "package plat\n",
		"two/two_test.go":       "package a\n",
		"cgo/c.go":              "package cgo\n\nimport \"C\"\n",
		"oddtest/o.go":          "package oddtest\n",
		"oddtest/o_test.go":     "package other_test\n",
		"onlytest/only_test.go": "package onlytest\n",
	})
	if err := os.Symlink("m.go", filepath.Join(root, "link.go")); err != nil {
		t.Fatal(err)
	}
	doc := runRollupTest(t, root, "-trust-unmeasured", "go")

	pkg := rollupUnitByID(t, doc, "go-package:example.com/m")
	if !slices.Equal(pkg.Members, []string{"m.go", "m2.go"}) || pkg.Module != "go-module:example.com/m" || pkg.Dir != "." {
		t.Errorf("root package %+v", pkg)
	}
	test := rollupUnitByID(t, doc, "go-test:example.com/m[test]")
	if !slices.Equal(test.Members, []string{"m_test.go", "x_test.go"}) {
		t.Errorf("root test unit %+v", test)
	}
	if got := rollupUnitByID(t, doc, "go-package:example.com/inner/deep"); got.Module != "go-module:example.com/inner" {
		t.Errorf("nested module package %+v", got)
	}
	if got := rollupUnitByID(t, doc, "go-test:example.com/inner/deep[test]"); !slices.Equal(got.Members, []string{"inner/deep/d_test.go"}) {
		t.Errorf("nested test unit %+v", got)
	}
	if got := rollupUnitByID(t, doc, "go-test:example.com/m/onlytest[test]"); !slices.Equal(got.Members, []string{"onlytest/only_test.go"}) {
		t.Errorf("test-only directory %+v", got)
	}
	for name, reason := range map[string]string{
		"testdata/td.go": rollupExcludedDir, "lib/vendor/v/v.go": rollupExcludedDir,
		"_hidden/h.go": rollupExcludedDir, "sub/_skip.go": rollupExcludedName,
	} {
		if got := rollupUnitByID(t, doc, "file:"+name); got.Reason != reason || got.Kind != rollupFile {
			t.Errorf("%s: %+v, want reason %s", name, got, reason)
		}
	}
	mod := rollupUnitByID(t, doc, "go-module:example.com/m")
	if mod.Dir != "." || slices.Contains(mod.Packages, "go-package:example.com/inner") || !slices.Contains(mod.Packages, "go-test:example.com/m[test]") {
		t.Errorf("module %+v", mod)
	}

	// Rule 6: a constrained or target-suffixed file, a cgo import or a second
	// package clause makes both units of the directory incomplete.
	for id, code := range map[string]string{
		"go-package:example.com/m/plat":       rollupTargetSuffix,
		"go-test:example.com/m/plat[test]":    rollupTargetSuffix,
		"go-package:example.com/m/tagged":     rollupBuildConstraint,
		"go-package:example.com/m/two":        rollupPackageClause,
		"go-test:example.com/m/two[test]":     rollupPackageClause,
		"go-package:example.com/m/cgo":        rollupCgoImport,
		"go-test:example.com/m/oddtest[test]": rollupPackageClause,
		"go-package:example.com/m/oddtest":    rollupPackageClause,
		"go-package:example.com/m":            rollupSkippedMember, // the symlink
		"go-module:example.com/m":             rollupMemberIncomplete,
	} {
		if u := rollupUnitByID(t, doc, id); !rollupHasCause(u, code) || u.Complete {
			t.Errorf("%s: want incomplete with %s, got %+v", id, code, u)
		}
	}
	// No rule 6 or rule 8 condition: these read complete under trust.
	for _, id := range []string{"go-package:example.com/m/sub", "go-package:example.com/inner"} {
		if u := rollupUnitByID(t, doc, id); !u.Complete {
			t.Errorf("%s: want complete, got %+v", id, u)
		}
	}
	// Here the reader charges a test file of the target directory to its
	// importer (D2), so only member causes may appear.
	for _, id := range []string{
		"go-package:example.com/inner/deep", "go-test:example.com/inner/deep[test]",
		"go-test:example.com/m/onlytest[test]", "go-module:example.com/inner",
	} {
		for _, c := range rollupUnitByID(t, doc, id).Incomplete {
			if c.Code != rollupMemberIncomplete {
				t.Errorf("%s: unexpected cause %+v", id, c)
			}
		}
	}
	if !slices.ContainsFunc(doc.Skipped, func(s rollupSkip) bool { return s.Path == "link.go" && s.Reason == "symlink" }) {
		t.Errorf("symlink not listed as skipped: %+v", doc.Skipped)
	}

	// Rule 7 and 10: the import of sub is one unit edge; the external test's
	// import of its own package is a test-to-package edge; same-package
	// build inputs are internal.
	if !slices.ContainsFunc(doc.Edges, func(e rollupEdge) bool {
		return e.From == "go-package:example.com/m" && e.To == "go-package:example.com/m/sub" && e.Kind == "import" && e.FileEdges == 1 && e.Files == 1
	}) {
		t.Errorf("missing package import edge: %+v", doc.Edges)
	}
	if !slices.ContainsFunc(doc.Edges, func(e rollupEdge) bool {
		return e.From == "go-test:example.com/m[test]" && e.To == "go-package:example.com/m"
	}) {
		t.Errorf("missing test-to-package edge: %+v", doc.Edges)
	}
	if !slices.ContainsFunc(doc.WithinUnit, func(c rollupCount) bool {
		return c.Unit == "go-package:example.com/m" && c.Kind == "build-input" && c.FileEdges == 2 && c.Files == 2
	}) {
		t.Errorf("missing internal build inputs: %+v", doc.WithinUnit)
	}
	for _, e := range doc.Edges {
		if e.From == e.To {
			t.Errorf("internal edge reported as a unit edge: %+v", e)
		}
	}
	if !slices.IsSortedFunc(doc.Units, func(a, b rollupUnit) int { return strings.Compare(a.ID, b.ID) }) {
		t.Error("units are not sorted by id")
	}
}

func TestRollupUntrustedGoIsNeverComplete(t *testing.T) {
	root := writeRollupTree(t, map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.24\n",
		"m.go":   "package m\n",
		// A module whose directory rule 2 excludes holds no package unit,
		// though the Go tool lists its package from inside it.
		"testdata/fix/go.mod": "module example.com/fix\n",
		"testdata/fix/a.go":   "package fix\n",
		"_tools/go.mod":       "module example.com/tools\n",
		"_tools/t.go":         "package tools\n",
		// A module with no Go file at all.
		"empty/go.mod": "module example.com/empty\n",
	})
	for _, extra := range [][]string{nil, {"-trust-unmeasured", "go"}} {
		doc := runRollupTest(t, root, extra...)
		for _, u := range doc.Units {
			if u.Complete && extra == nil {
				t.Errorf("%s reads complete without admission or trust: %+v", u.ID, u)
			}
		}
		if u := rollupUnitByID(t, doc, "go-package:example.com/m"); extra == nil && !rollupHasCause(u, rollupMemberIncomplete) {
			t.Errorf("untrusted package lacks its member cause: %+v", u)
		}
		for id, codes := range map[string][]string{
			"go-module:example.com/fix":   {rollupNoMembers, rollupExcludedDir},
			"go-module:example.com/tools": {rollupNoMembers, rollupExcludedDir},
			"go-module:example.com/empty": {rollupNoMembers},
		} {
			u := rollupUnitByID(t, doc, id)
			if u.Complete {
				t.Errorf("%v: %s reads complete with no package: %+v", extra, id, u)
			}
			for _, code := range codes {
				if !rollupHasCause(u, code) {
					t.Errorf("%v: %s lacks %s: %+v", extra, id, code, u)
				}
			}
			if id == "go-module:example.com/empty" && rollupHasCause(u, rollupExcludedDir) {
				t.Errorf("%s: a module outside any excluded directory reads excluded: %+v", id, u)
			}
		}
	}
}

func TestRollupNoModuleAndExternalPins(t *testing.T) {
	root := writeRollupTree(t, map[string]string{
		"loose.go":     "package loose\n\nimport \"fmt\"\n\nvar _ = fmt.Sprint\n",
		"m/go.mod":     "module example.com/m\n\ngo 1.24\n\nrequire example.com/ext v1.2.3\n",
		"m/m.go":       "package m\n\nimport \"example.com/ext/x\"\n\nvar _ = x.Y\n",
		"m/go.sum":     "",
		"m/sub/s.go":   "package sub\n",
		"m/broken.txt": "",
	})
	doc := runRollupTest(t, root, "-trust-unmeasured", "go")
	if got := rollupUnitByID(t, doc, "file:loose.go"); got.Reason != rollupNoGoModule {
		t.Errorf("loose file %+v", got)
	}
	for _, u := range doc.Units {
		if u.Kind == rollupExternal {
			if u.Complete || len(u.Members) != 0 {
				t.Errorf("external unit claims completeness or members: %+v", u)
			}
			if strings.HasPrefix(u.Key, "go:") && len(u.Pins) != 0 {
				t.Errorf("Go external unit carries a pin: %+v", u)
			}
		}
	}
	if !slices.ContainsFunc(doc.Edges, func(e rollupEdge) bool {
		return e.From == "go-package:example.com/m" && strings.HasPrefix(e.To, "ext:go:example.com/ext")
	}) {
		t.Errorf("missing external edge: %+v", doc.Edges)
	}
}

func TestRollupDependentsUseUnitEdges(t *testing.T) {
	root := writeRollupTree(t, map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.24\n",
		"a/a.go":      "package a\n\nimport \"example.com/m/b\"\n\nvar _ = b.X\n",
		"b/b.go":      "package b\n\nimport \"example.com/m/c\"\n\nconst X = c.X\n",
		"c/c.go":      "package c\n\nconst X = 1\n",
		"c/c_test.go": "package c\n",
		"b/b_test.go": "package b_test\n\nimport \"example.com/m/a\"\n\nvar _ = a.Z\n",
	})
	doc := runRollupTest(t, root, "-trust-unmeasured", "go", "-dependents", "go-package:example.com/m/c")
	// The test unit of c depends on c, and of b on b and a; a test unit is
	// never a dependency, so nothing propagates past it.
	want := []string{"go-package:example.com/m/a", "go-package:example.com/m/b", "go-test:example.com/m/b[test]", "go-test:example.com/m/c[test]"}
	if doc.Dependents == nil || !slices.Equal(doc.Dependents.Units, want) || doc.Dependents.Of != "go-package:example.com/m/c" {
		t.Errorf("dependents %+v, want %v", doc.Dependents, want)
	}
}

// TestRollupDependentsCompleteness: the reverse closure states whether it is
// the whole answer. It is complete only when every Go unit reads complete and
// no edge is unresolved, which is wider than the exact reverse rule and sound.
func TestRollupDependentsCompleteness(t *testing.T) {
	base := map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.24\n",
		"a/a.go": "package a\n\nimport \"example.com/m/b\"\n\nvar _ = b.X\n",
		"b/b.go": "package b\n\nconst X = 1\n",
	}
	withOutside := maps.Clone(base)
	// An incomplete unit outside the closure of b.
	withOutside["z/z.go"] = "//go:build linux\n\npackage z\n"
	// a reaches b through an excluded directory: the in-module import of it
	// resolves to no unit, so a is a dependent the closure cannot see.
	through := func(dir string) map[string]string {
		return map[string]string{
			"go.mod":      "module example.com/m\n\ngo 1.24\n",
			"a/a.go":      "package a\n\nimport _ \"example.com/m/" + dir + "\"\n",
			dir + "/x.go": "package x\n\nimport _ \"example.com/m/b\"\n",
			"b/b.go":      "package b\n",
		}
	}
	for _, tc := range []struct {
		name       string
		tree       map[string]string
		extra      []string
		units      []string
		complete   bool
		incomplete int
	}{
		{"untrusted", base, nil, []string{"go-package:example.com/m/a"}, false, 3},
		{"trusted", base, []string{"-trust-unmeasured", "go"}, []string{"go-package:example.com/m/a"}, true, 0},
		{"trusted-outside", withOutside, []string{"-trust-unmeasured", "go"}, []string{"go-package:example.com/m/a"}, false, 2},
		// a reads incomplete (unresolved-edge) and so does its module.
		{"underscore-dir", through("_x"), []string{"-trust-unmeasured", "go"}, []string{"file:_x/x.go"}, false, 2},
		{"testdata-dir", through("testdata/x"), []string{"-trust-unmeasured", "go"}, []string{"file:testdata/x/x.go"}, false, 2},
	} {
		args := append(slices.Clone(tc.extra), "-dependents", "go-package:example.com/m/b")
		doc := runRollupTest(t, writeRollupTree(t, tc.tree), args...)
		d := doc.Dependents
		if d == nil || !slices.Equal(d.Units, tc.units) {
			t.Fatalf("%s: dependents %+v, want units %v", tc.name, d, tc.units)
		}
		if d.Complete != tc.complete || d.IncompleteUnits != tc.incomplete {
			t.Errorf("%s: complete=%v incomplete_units=%d, want %v and %d; units %+v", tc.name, d.Complete, d.IncompleteUnits, tc.complete, tc.incomplete, doc.Units)
		}
	}
}

// TestRollupUnresolvedEdge: complete says every dependency of a unit is known,
// so a unit with an edge the rollup cannot place reads incomplete, naming the
// directory or file the edge pointed at.
func TestRollupUnresolvedEdge(t *testing.T) {
	tree := map[string]string{
		"go.mod":  "module example.com/m\n\ngo 1.24\n",
		"a/a.go":  "package a\n\nimport _ \"example.com/m/_x\"\n",
		"_x/x.go": "package x\n\nimport _ \"example.com/m/b\"\n",
		"b/b.go":  "package b\n",
	}
	doc := runRollupTest(t, writeRollupTree(t, tree), "-trust-unmeasured", "go")
	a := rollupUnitByID(t, doc, "go-package:example.com/m/a")
	if a.Complete || !slices.Equal(a.Incomplete, []rollupCause{{Code: rollupUnresolvedEdge, Path: "_x"}}) {
		t.Errorf("a: %+v, want incomplete with unresolved-edge _x", a)
	}
	if u := rollupUnitByID(t, doc, "go-module:example.com/m"); u.Complete {
		t.Errorf("module holding a: %+v", u)
	}
	for _, id := range []string{"go-package:example.com/m/b", "file:_x/x.go"} {
		if u := rollupUnitByID(t, doc, id); !u.Complete {
			t.Errorf("%s has no unresolved edge: %+v", id, u)
		}
	}
	// Control: a importing only b is complete.
	tree["a/a.go"] = "package a\n\nimport _ \"example.com/m/b\"\n"
	doc = runRollupTest(t, writeRollupTree(t, tree), "-trust-unmeasured", "go")
	if a := rollupUnitByID(t, doc, "go-package:example.com/m/a"); !a.Complete {
		t.Errorf("control a: %+v", a)
	}
}

func TestRollupRefusesArguments(t *testing.T) {
	var out, errw bytes.Buffer
	if code := run(context.Background(), []string{"rollup", "extra"}, nil, &out, &errw); code != 2 {
		t.Errorf("exit %d for a PATH argument", code)
	}
	if code := run(context.Background(), []string{"rollup", "-max-files", "0"}, nil, &out, &errw); code != 2 {
		t.Errorf("exit %d for -max-files 0", code)
	}
	out.Reset()
	if code := run(context.Background(), []string{"rollup", "-h"}, nil, &out, &errw); code != 0 || !strings.Contains(out.String(), "fathom-lang rollup") {
		t.Errorf("help exit %d: %q", code, &out)
	}
}

func TestRollupFileLimitIsDisclosed(t *testing.T) {
	root := writeRollupTree(t, map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.24\n",
		"a.go":   "package m\n",
		"b.go":   "package m\n",
	})
	doc := runRollupTest(t, root, "-trust-unmeasured", "go", "-max-files", "1")
	u := rollupUnitByID(t, doc, "go-package:example.com/m")
	if u.Complete || !rollupHasCause(u, rollupSkippedMember) {
		t.Errorf("a capped member must make its unit incomplete: %+v", u)
	}
	if !slices.ContainsFunc(doc.Skipped, func(s rollupSkip) bool { return s.Path == "b.go" && s.Reason == "file-limit" }) {
		t.Errorf("capped file not listed: %+v", doc.Skipped)
	}
}

// TestRollupArithmetic is bar K4: 10,000 generated trees, fixed seed, with
// cycles, unknowns and skipped paths. Unit edge counts equal file edge counts
// out of every unit, into every unit and inside it, and unit completeness
// equals rule 9, both recomputed here without the rollup's partition code.
func TestRollupArithmetic(t *testing.T) {
	rng := rand.New(rand.NewPCG(41, 2026))
	dirs := []string{".", "a", "a/b", "c", "c/d", "testdata", "vendor/v", "_x", ".h"}
	const trees = 10000
	checked := 0
	for tree := range trees {
		inv := rollupInventory{Modules: map[string]string{".": "m"}, Headers: map[string]goHeader{}}
		nested := rng.IntN(3) == 0
		if nested {
			inv.Modules["c"] = "n"
		}
		var names []string
		for i := range 1 + rng.IntN(9) {
			dir := dirs[rng.IntN(len(dirs))]
			base := fmt.Sprintf("f%d", i)
			switch rng.IntN(6) {
			case 0:
				base += "_test"
			case 1:
				base += "_linux"
			case 2:
				if rng.IntN(4) == 0 {
					base = "_" + base
				}
			}
			name := path.Join(dir, base+".go")
			names = append(names, name)
			pkg := strings.ReplaceAll(path.Base(dir), ".", "root")
			switch rng.IntN(15) {
			case 0:
				pkg = "other"
			case 1:
				if rng.IntN(2) == 0 {
					pkg = "documentation"
				}
			}
			inv.Headers[name] = goHeader{Package: pkg, Build: rng.IntN(12) == 0, Cgo: rng.IntN(20) == 0}
		}
		slices.Sort(names)
		names = slices.Compact(names)
		inv.Files = append(inv.Files, "go.mod")
		if nested {
			inv.Files = append(inv.Files, "c/go.mod")
		}
		inv.Files = append(inv.Files, names...)
		slices.Sort(inv.Files)
		var skipped []string
		if rng.IntN(4) == 0 {
			s := rollupSkip{Path: dirs[rng.IntN(5)], Reason: "unreadable", Subtree: true}
			inv.Skipped = append(inv.Skipped, s)
		}
		if rng.IntN(4) == 0 {
			s := rollupSkip{Path: path.Join(dirs[rng.IntN(5)], "s.go"), Reason: "symlink"}
			inv.Skipped = append(inv.Skipped, s)
			skipped = append(skipped, s.Path)
		}
		if rng.IntN(8) == 0 {
			inv.Skipped = append(inv.Skipped, rollupSkip{Path: "a/go.work", Reason: "symlink"})
		}
		var files []deps.FileDeps
		total := 0
		for _, name := range names {
			f := deps.FileDeps{Path: name, Dialect: "go", Trusted: true, Complete: rng.IntN(5) != 0, Edges: []deps.Edge{}}
			for range rng.IntN(6) {
				var e deps.Edge
				switch rng.IntN(5) {
				case 0:
					e = deps.Edge{To: names[rng.IntN(len(names))], Resolution: deps.ResolvedFile, Kind: deps.KindBuildInput}
				case 1:
					e = deps.Edge{To: dirs[rng.IntN(len(dirs))], Resolution: deps.ResolvedDirectory, Kind: deps.KindImport}
				case 2:
					e = deps.Edge{To: "go:ext/p", Resolution: deps.ResolvedExternal, Kind: deps.KindImport}
				case 3:
					e = deps.Edge{To: "go.mod", Resolution: deps.ResolvedFile, Kind: deps.KindConfigRef}
				default:
					e = deps.Edge{To: "?", Resolution: deps.ResolvedUnknown, Kind: deps.KindImport}
				}
				e.From = name
				f.Edges = append(f.Edges, e)
			}
			total += len(f.Edges)
			files = append(files, f)
		}
		report := planRollup(inv).roll(files)
		checkRollupArithmetic(t, tree, inv, skipped, files, report, total)
		checked++
	}
	if checked != trees {
		t.Fatalf("checked %d trees, want %d", checked, trees)
	}
}

// expectedRollupUnit is the test's own reading of rules 1 to 5.
func expectedRollupUnit(inv rollupInventory, name string) (id string, dir string, mod string) {
	parts := strings.Split(name, "/")
	for _, p := range parts[:len(parts)-1] {
		if p == "testdata" || p == "vendor" || p[0] == '.' || p[0] == '_' {
			return "file:" + name, "", ""
		}
	}
	if b := parts[len(parts)-1]; b[0] == '.' || b[0] == '_' || inv.Headers[name].Package == "documentation" {
		return "file:" + name, "", ""
	}
	dir = path.Dir(name)
	modDir := "."
	if _, ok := inv.Modules["c"]; ok && (dir == "c" || strings.HasPrefix(dir, "c/")) {
		modDir = "c"
	}
	key := inv.Modules[modDir]
	if dir != modDir {
		key += "/" + strings.TrimPrefix(strings.TrimPrefix(dir, modDir), "/")
	}
	if strings.HasSuffix(name, "_test.go") {
		return "go-test:" + key + "[test]", dir, "go-module:" + inv.Modules[modDir]
	}
	return "go-package:" + key, dir, "go-module:" + inv.Modules[modDir]
}

func checkRollupArithmetic(t *testing.T, tree int, inv rollupInventory, skipped []string, files []deps.FileDeps, report rollupReport, total int) {
	t.Helper()
	unitOf := map[string]string{}
	members := map[string][]string{}
	unitDir := map[string]string{}
	unitMod := map[string]string{}
	for _, f := range files {
		id, dir, mod := expectedRollupUnit(inv, f.Path)
		unitOf[f.Path] = id
		members[id] = append(members[id], f.Path)
		unitDir[id], unitMod[id] = dir, mod
	}
	// Edge sums: out of each unit, inside it and unresolved add up to the
	// file edges of its members; nothing is double counted.
	out := map[string]int{}
	in := map[string]int{}
	sum := 0
	for _, e := range report.Edges {
		out[e.From] += e.FileEdges
		in[e.To] += e.FileEdges
		sum += e.FileEdges
		if e.From == e.To || e.Files < 1 || e.Files > e.FileEdges {
			t.Fatalf("tree %d: malformed edge %+v", tree, e)
		}
	}
	for _, c := range append(slices.Clone(report.WithinUnit), report.Unresolved...) {
		out[c.Unit] += c.FileEdges
		sum += c.FileEdges
	}
	if sum != total {
		t.Fatalf("tree %d: unit counts sum to %d, file edges %d", tree, sum, total)
	}
	wantOut := map[string]int{}
	wantIn := map[string]int{}
	for _, f := range files {
		from := unitOf[f.Path]
		wantOut[from] += len(f.Edges)
		for _, e := range f.Edges {
			var to string
			switch e.Resolution {
			case deps.ResolvedFile:
				if e.To == "go.mod" {
					to = "file:go.mod"
				} else {
					to = unitOf[e.To]
				}
			case deps.ResolvedDirectory:
				to, _, _ = expectedRollupUnit(inv, path.Join(e.To, "x.go"))
				if strings.HasPrefix(to, "file:") {
					to = ""
				}
			case deps.ResolvedExternal:
				to = "ext:" + e.To
			}
			if to != "" && to != from {
				wantIn[to]++
			}
		}
	}
	for id, n := range wantOut {
		if out[id] != n {
			t.Fatalf("tree %d: %s counts %d out, its members have %d edges", tree, id, out[id], n)
		}
	}
	for id, n := range wantIn {
		if in[id] != n {
			t.Fatalf("tree %d: %s counts %d in, want %d", tree, id, in[id], n)
		}
	}
	// Rule 9, recomputed: complete iff every member is complete and no rule
	// 6 or rule 8 condition holds.
	complete := map[string]bool{}
	for _, u := range report.Units {
		complete[u.ID] = u.Complete
	}
	byPath := map[string]deps.FileDeps{}
	for _, f := range files {
		byPath[f.Path] = f
	}
	for id, ms := range members {
		want := true
		for _, m := range ms {
			want = want && byPath[m].Complete
			// A member edge no unit receives leaves a dependency unknown.
			for _, e := range byPath[m].Edges {
				if expectedRollupUnresolved(inv, e) {
					want = false
				}
			}
		}
		if dir := unitDir[id]; dir != "" {
			pkgs := map[string]bool{}
			for _, name := range inv.Files {
				if !strings.HasSuffix(name, ".go") || path.Dir(name) != dir || strings.HasPrefix(unitOf[name], "file:") {
					continue
				}
				h := inv.Headers[name]
				stem := strings.TrimSuffix(strings.TrimSuffix(path.Base(name), ".go"), "_test")
				if h.Build || h.Cgo || strings.HasSuffix(stem, "_linux") {
					want = false
				}
				pkgs[strings.TrimSuffix(h.Package, "_test")] = true
			}
			if len(pkgs) > 1 {
				want = false
			}
			for _, s := range inv.Skipped {
				switch {
				case s.Subtree && (s.Path == "." || dir == s.Path || strings.HasPrefix(dir, s.Path+"/")):
					want = false
				case !s.Subtree && path.Base(s.Path) == "go.work":
					modDir := strings.TrimPrefix(unitMod[id], "go-module:")
					if modDir == "m" || (modDir == "n" && strings.HasPrefix(s.Path, "c/")) {
						want = false
					}
				}
			}
			for _, s := range skipped {
				if sid, _, _ := expectedRollupUnit(inv, s); sid == id {
					want = false
				}
			}
		} else {
			for _, s := range inv.Skipped {
				if s.Subtree && (s.Path == "." || strings.HasPrefix(ms[0], s.Path+"/")) {
					want = false
				}
			}
		}
		if got, ok := complete[id]; !ok || got != want {
			t.Fatalf("tree %d: %s complete=%v (listed %v), rule 9 says %v; report %+v", tree, id, got, ok, want, report.Units)
		}
	}
	// Module completeness, recomputed: a module is complete only when it
	// holds a package or test unit, every one of them is complete, and no
	// skipped subtree or skipped go.work touches it.
	modPkgs := map[string]map[string]bool{}
	place := func(id, mod string) {
		if mod == "" {
			return
		}
		if modPkgs[mod] == nil {
			modPkgs[mod] = map[string]bool{}
		}
		modPkgs[mod][id] = true
	}
	for id, mod := range unitMod {
		place(id, mod)
	}
	for _, s := range skipped {
		id, _, mod := expectedRollupUnit(inv, s)
		place(id, mod)
	}
	for _, f := range files {
		for _, e := range f.Edges {
			if e.Resolution == deps.ResolvedDirectory {
				if id, _, mod := expectedRollupUnit(inv, path.Join(e.To, "x.go")); !strings.HasPrefix(id, "file:") {
					place(id, mod)
				}
			}
		}
	}
	for modDir, module := range inv.Modules {
		id := "go-module:" + module
		want := len(modPkgs[id]) != 0
		for pkg := range modPkgs[id] {
			want = want && complete[pkg]
		}
		for _, s := range inv.Skipped {
			switch {
			case s.Subtree && (modDir == "." || s.Path == "." || s.Path == modDir || strings.HasPrefix(s.Path, modDir+"/") || strings.HasPrefix(modDir, s.Path+"/")):
				want = false
			case !s.Subtree && path.Base(s.Path) == "go.work" && (modDir == "." || strings.HasPrefix(s.Path, modDir+"/")):
				want = false
			}
		}
		if got, ok := complete[id]; !ok || got != want {
			t.Fatalf("tree %d: %s complete=%v (listed %v), want %v from packages %v", tree, id, got, ok, want, modPkgs[id])
		}
	}
}

// expectedRollupUnresolved says whether rule 7 places e on no unit: a
// directory edge whose directory derives no package (no module, or a
// directory rule 2 excludes), or a resolution rule 7 does not map.
func expectedRollupUnresolved(inv rollupInventory, e deps.Edge) bool {
	switch e.Resolution {
	case deps.ResolvedFile, deps.ResolvedExternal, deps.ResolvedRuntime:
		return false
	case deps.ResolvedDirectory:
		id, _, _ := expectedRollupUnit(inv, path.Join(e.To, "x.go"))
		return strings.HasPrefix(id, "file:")
	}
	return true
}

// TestRollupDuplicateImportPath: two directories that derive one import path
// are one id, so neither the unit, its test unit nor any module holding one of
// the directories can read complete, even under the trust option.
func TestRollupDuplicateImportPath(t *testing.T) {
	for name, tree := range map[string]map[string]string{
		"nested-module": {
			"go.mod":      "module example.com/m\n\ngo 1.24\n",
			"x/x.go":      "package x\n",
			"x/x_test.go": "package x\n",
			"y/go.mod":    "module example.com/m/x\n\ngo 1.24\n",
			"y/a.go":      "package x\n",
		},
		// One directory holds only the test unit, the other only the package.
		"split-kinds": {
			"go.mod":      "module example.com/m\n\ngo 1.24\n",
			"x/x_test.go": "package x\n",
			"y/go.mod":    "module example.com/m/x\n\ngo 1.24\n",
			"y/a.go":      "package x\n",
		},
		"one-module-path": {
			"a/go.mod":  "module example\n\ngo 1.24\n",
			"b/go.mod":  "module example\n\ngo 1.24\n",
			"a/main.go": "package main\n",
			"b/main.go": "package main\n",
		},
	} {
		doc := runRollupTest(t, writeRollupTree(t, tree), "-trust-unmeasured", "go")
		for _, u := range doc.Units {
			if u.Complete {
				t.Errorf("%s: %s reads complete: %+v", name, u.ID, u)
			}
		}
		switch name {
		case "nested-module":
			for _, id := range []string{"go-package:example.com/m/x", "go-test:example.com/m/x[test]"} {
				u := rollupUnitByID(t, doc, id)
				if !slices.Contains(u.Incomplete, rollupCause{Code: rollupDuplicateImport, Path: "y"}) {
					t.Errorf("%s: %s lacks duplicate-import-path y: %+v", name, id, u)
				}
			}
			for _, id := range []string{"go-module:example.com/m", "go-module:example.com/m/x"} {
				if u := rollupUnitByID(t, doc, id); !slices.Contains(u.Packages, "go-package:example.com/m/x") {
					t.Errorf("%s: %s does not list the shared unit: %+v", name, id, u)
				}
			}
		case "one-module-path":
			u := rollupUnitByID(t, doc, "go-package:example")
			if !slices.Contains(u.Incomplete, rollupCause{Code: rollupDuplicateImport, Path: "b"}) {
				t.Errorf("%s: shared unit lacks duplicate-import-path b: %+v", name, u)
			}
		}
	}
}

// TestRollupGoModReasons: a go.mod that was read but declares no module path
// says so; only a read error or the size limit is unreadable.
func TestRollupGoModReasons(t *testing.T) {
	for name, tc := range map[string]struct {
		gomod, reason string
	}{
		"no-module-line": {"go 1.24\n", rollupNoModulePath},
		"over-limit":     {"module example.com/big\n\n//" + strings.Repeat("x", 2*1024*1024) + "\n", rollupUnreadGoModule},
	} {
		doc := runRollupTest(t, writeRollupTree(t, map[string]string{"go.mod": tc.gomod, "a.go": "package a\n"}))
		if u := rollupUnitByID(t, doc, "file:a.go"); u.Reason != tc.reason {
			t.Errorf("%s: reason %q, want %q: %+v", name, u.Reason, tc.reason, u)
		}
	}
}

// TestRollupDocumentationPackage: the Go tool ignores a file whose package
// clause is "package documentation", so it is never a member.
func TestRollupDocumentationPackage(t *testing.T) {
	doc := runRollupTest(t, writeRollupTree(t, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.24\n",
		"a.go":          "package a\n",
		"doc.go":        "package documentation\n",
		"doc_test.go":   "package documentation\n",
		"a_test.go":     "package a\n",
		"sub/x.go":      "package documentation\n",
		"sub/x_test.go": "package sub\n",
	}), "-trust-unmeasured", "go")
	if u := rollupUnitByID(t, doc, "go-package:example.com/m"); !slices.Equal(u.Members, []string{"a.go"}) || rollupHasCause(u, rollupPackageClause) {
		t.Errorf("package %+v", u)
	}
	if u := rollupUnitByID(t, doc, "go-test:example.com/m[test]"); !slices.Equal(u.Members, []string{"a_test.go"}) {
		t.Errorf("test unit %+v", u)
	}
	for _, name := range []string{"doc.go", "doc_test.go", "sub/x.go"} {
		if u := rollupUnitByID(t, doc, "file:"+name); u.Reason != rollupDocumentation {
			t.Errorf("%s: %+v, want reason %s", name, u, rollupDocumentation)
		}
	}
	if u := rollupUnitByID(t, doc, "go-test:example.com/m/sub[test]"); rollupHasCause(u, rollupPackageClause) {
		t.Errorf("an ignored file counted as a package clause: %+v", u)
	}
}
