package main

import (
	"strings"
	"testing"

	scippb "github.com/geoffmilleraz/fathom/third_party/scip"
)

func occ(sym string, roles int32, r []int32, enc []int32) *scippb.Occurrence {
	return &scippb.Occurrence{Symbol: sym, SymbolRoles: roles, Range: r, EnclosingRange: enc}
}

const def = int32(scippb.SymbolRole_Definition)

func fixture(files map[string]string) func(string) []byte {
	return func(p string) []byte {
		s, ok := files[p]
		if !ok {
			return nil
		}
		return []byte(s)
	}
}

// A generated Go-shaped tree: a bare same-file call, a qualified call into an
// imported package, a qualified same-file method call, a function value
// passed (not a call), a call to a symbol outside the index and a call with
// no enclosing definition.
func TestCensusGo(t *testing.T) {
	const pa, pb = "scip-go gomod m v `m/a`/", "scip-go gomod m v `m/b`/"
	files := map[string]string{
		"a/a.go": strings.Join([]string{
			"package a",              // 0
			"import \"m/b\"",         // 1
			"func Foo() {}",          // 2
			"func Bar(s Store) {",    // 3
			"\tFoo()",                // 4
			"\tb.Baz()",              // 5
			"\ts.Save()",             // 6
			"\tb.Use(Foo)",           // 7
			"\tfmt.Println()",        // 8
			"\tif x(1) { }",          // 9
			"}",                      // 10
			"func (Store) Save() {}", // 11
			"var v = Foo()",          // 12
		}, "\n"),
		"b/b.go": "package b\nfunc Baz() {}\nfunc Use(f func()) {}\n",
	}
	idx := &scippb.Index{Documents: []*scippb.Document{
		{RelativePath: "a/a.go", Occurrences: []*scippb.Occurrence{
			occ(pa, def, []int32{0, 8, 9}, nil),
			occ(pb, 0, []int32{1, 7, 12}, nil),
			occ(pa+"Foo().", def, []int32{2, 5, 8}, []int32{2, 0, 2, 13}),
			occ(pa+"Bar().", def, []int32{3, 5, 8}, []int32{3, 0, 10, 1}),
			occ(pa+"Foo().", 0, []int32{4, 1, 4}, nil),
			occ(pb, 0, []int32{5, 1, 2}, nil),
			occ(pb+"Baz().", 0, []int32{5, 3, 6}, nil),
			occ(pa+"Store#Save().", 0, []int32{6, 3, 7}, nil),
			occ(pb+"Use().", 0, []int32{7, 3, 6}, nil),
			occ(pa+"Foo().", 0, []int32{7, 7, 10}, nil),
			occ("scip-go gomod std v `fmt`/Println().", 0, []int32{8, 5, 12}, nil),
			occ(pa+"Store#Save().", def, []int32{11, 13, 17}, []int32{11, 0, 11, 22}),
			occ(pa+"Foo().", 0, []int32{12, 8, 11}, nil),
		}},
		{RelativePath: "b/b.go", Occurrences: []*scippb.Occurrence{
			occ(pb, def, []int32{0, 8, 9}, nil),
			occ(pb+"Baz().", def, []int32{1, 5, 8}, []int32{1, 0, 1, 13}),
			occ(pb+"Use().", def, []int32{2, 5, 8}, []int32{2, 0, 2, 21}),
		}},
	}}
	l, _ := LangFor("go")
	c := Census(idx, fixture(files), l)
	want := Counts{Documents: 2, Defs: 5, NNative: 4, NSame: 1, NImp: 2, NImpReexport: 2, ReexportEdges: 1, Sites: 4, SitesSame: 1, SitesImp: 2, SitesBare: 1,
		PairsSameFileQualified: 1, SitesTopLevel: 1, SitesExternal: 1, SitesBlind: 1, ImportEdges: 1, FilesImporting: 1}
	if c != want {
		t.Fatalf("census:\n got %+v\nwant %+v", c, want)
	}
}

// Python: an import statement's references are the import truth; a name two
// imported files define is ambiguous, not imported-file; a bare call whose
// name the caller's file defines twice is ambiguous, not same-file.
func TestCensusPython(t *testing.T) {
	const pk = "scip-python python p 1 "
	files := map[string]string{
		"m.py": strings.Join([]string{
			"from b import (",       // 0
			"    run,",              // 1
			")",                     // 2
			"from c import go",      // 3
			"def f():",              // 4
			"    run()",             // 5
			"    go()",              // 6
			"    g()",               // 7
			"def g(): pass",         // 8
			"class K:",              // 9
			"    def g(self): pass", // 10
		}, "\n"),
		"b.py": "def run(): pass\ndef go(): pass\n",
		"c.py": "def go(): pass\n",
	}
	idx := &scippb.Index{Documents: []*scippb.Document{
		{RelativePath: "m.py", Occurrences: []*scippb.Occurrence{
			occ(pk+"b/__init__:", 0, []int32{0, 5, 6}, nil),
			occ(pk+"b/run().", 0, []int32{1, 4, 7}, nil),
			occ(pk+"c/__init__:", 0, []int32{3, 5, 6}, nil),
			occ(pk+"c/go().", 0, []int32{3, 14, 16}, nil),
			occ(pk+"m/f().", def, []int32{4, 4, 5}, []int32{4, 0, 7, 7}),
			occ(pk+"b/run().", 0, []int32{5, 4, 7}, nil),
			occ(pk+"c/go().", 0, []int32{6, 4, 6}, nil),
			occ(pk+"m/g().", 0, []int32{7, 4, 5}, nil),
			occ(pk+"m/g().", def, []int32{8, 4, 5}, []int32{8, 0, 8, 13}),
			occ(pk+"m/K#", def, []int32{9, 6, 7}, []int32{9, 0, 10, 21}),
			occ(pk+"m/K#g().", def, []int32{10, 8, 9}, []int32{10, 4, 10, 21}),
		}},
		{RelativePath: "b.py", Occurrences: []*scippb.Occurrence{
			occ(pk+"b/__init__:", def, []int32{0, 0, 0}, nil),
			occ(pk+"b/run().", def, []int32{0, 4, 7}, []int32{0, 0, 0, 15}),
			occ(pk+"b/go().", def, []int32{1, 4, 6}, []int32{1, 0, 1, 14}),
		}},
		{RelativePath: "c.py", Occurrences: []*scippb.Occurrence{
			occ(pk+"c/__init__:", def, []int32{0, 0, 0}, nil),
			occ(pk+"c/go().", def, []int32{0, 4, 6}, []int32{0, 0, 0, 14}),
		}},
	}}
	l, _ := LangFor("python")
	c := Census(idx, fixture(files), l)
	if c.NNative != 3 || c.NSame != 0 || c.NImp != 1 || c.PairsSameFileAmbiguous != 1 || c.PairsImportedAmbiguous != 1 || c.ImportEdges != 2 || c.NImpReexport != 1 {
		t.Fatalf("census: %+v", c)
	}
}

// TypeScript: the index resolves an imported name to its defining file
// through a barrel; the direct edge is the barrel, so the call counts only
// through re-exports.
func TestCensusReexport(t *testing.T) {
	const pk = "scip-typescript npm p 1 "
	files := map[string]string{
		"a.ts":     "import { f } from './index'\nexport function g() {\n  f()\n}\n",
		"index.ts": "export * from './impl'\n",
		"impl.ts":  "export function f() {}\n",
	}
	idx := &scippb.Index{Documents: []*scippb.Document{
		{RelativePath: "a.ts", Occurrences: []*scippb.Occurrence{
			occ(pk+"`a.ts`/", def, []int32{0, 0, 0}, nil),
			occ(pk+"`impl.ts`/f().", 0, []int32{0, 9, 10}, nil),
			occ(pk+"`index.ts`/", 0, []int32{0, 18, 27}, nil),
			occ(pk+"`a.ts`/g().", def, []int32{1, 16, 17}, []int32{1, 0, 3, 1}),
			occ(pk+"`impl.ts`/f().", 0, []int32{2, 2, 3}, nil),
		}},
		{RelativePath: "index.ts", Occurrences: []*scippb.Occurrence{
			occ(pk+"`index.ts`/", def, []int32{0, 0, 0}, nil),
			occ(pk+"`impl.ts`/", 0, []int32{0, 14, 22}, nil),
		}},
		{RelativePath: "impl.ts", Occurrences: []*scippb.Occurrence{
			occ(pk+"`impl.ts`/", def, []int32{0, 0, 0}, nil),
			occ(pk+"`impl.ts`/f().", def, []int32{0, 16, 17}, []int32{0, 0, 0, 22}),
		}},
	}}
	l, _ := LangFor("typescript")
	c := Census(idx, fixture(files), l)
	if c.NNative != 1 || c.NImp != 0 || c.NImpReexport != 1 || c.PairsNotImported != 1 || c.ImportEdges != 2 {
		t.Fatalf("census: %+v", c)
	}
}

func TestParseSymbol(t *testing.T) {
	for sym, want := range map[string]string{
		"scip-go gomod m v `m/a`/Foo().":                          "Foo",
		"scip-typescript npm p 1 src/`a.ts`/K#`<constructor>`().": "K",
		"scip-python python p 1 m/K#":                             "K",
		"scip-typescript npm p 1 src/`a.ts`/K#`<get>x`.":          "x",
		"rust-analyzer cargo c 1 m/impl#[S]f().":                  "f",
	} {
		if got, ok := defName(sym); !ok || got != want {
			t.Errorf("defName(%q) = %q, %v; want %q", sym, got, ok, want)
		}
	}
	for _, sym := range []string{"local 3", "scip-go gomod m v `m/a`/", "scip-go gomod m v `m/a`/F().(x)"} {
		if _, ok := defName(sym); ok {
			t.Errorf("defName(%q) counted", sym)
		}
	}
	if got := packageOf("scip-go gomod m v `m/a`/Foo()."); got != "scip-go gomod m v m/a/" {
		t.Errorf("packageOf = %q", got)
	}
}

func TestPooledFloor(t *testing.T) {
	r := Reading{Language: "go", Subjects: []Subject{
		{Counts: Counts{NNative: 1000, NSame: 150, NImp: 400}},
		{Counts: Counts{NNative: 500, NSame: 160, NImp: 0}},
	}}
	r.finish()
	if r.Pooled.NNative != 1500 || r.Same.N != 310 || !r.Same.Floor || !r.Same.Sample || r.Imported.Strategy != "imported-package" || !r.Imported.Floor {
		t.Fatalf("%+v %+v %+v", r.Pooled, r.Same, r.Imported)
	}
	r = Reading{Language: "python", Subjects: []Subject{{Counts: Counts{NNative: 2000, NSame: 399, NImp: 299}}}}
	r.finish()
	if r.Same.Floor || r.Imported.Floor || r.Imported.Sample || !r.Same.Sample {
		t.Fatalf("%+v %+v", r.Same, r.Imported)
	}
}
