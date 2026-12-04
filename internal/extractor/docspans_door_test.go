package extractor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// LX-6 Phase 2 (F15-R1): doc spans are a door-only side channel on the
// call-lines pattern. These tests pin that asking for them changes no other
// output, that the product path runs none of their work, that they stay
// aligned with the nodes through the sort and the header route, that
// injected and hosted ranges and dialects without a rule read none, and that
// one input always reads the same spans.

// lx6Fixture is the LX-6 fixture of each doc-span dialect (pkg/lang/testdata/lx6).
var lx6Fixture = []struct{ dialect, path string }{
	{"c", "../../pkg/lang/testdata/lx6/c/shapes.c"},
	{"cpp", "../../pkg/lang/testdata/lx6/cpp/shapes.cpp"},
	{"csharp", "../../pkg/lang/testdata/lx6/csharp/Shapes.cs"},
	{"java", "../../pkg/lang/testdata/lx6/java/Shapes.java"},
	{"javascript", "../../pkg/lang/testdata/lx6/javascript/shapes.js"},
	{"python", "../../pkg/lang/testdata/lx6/python/shapes.py"},
	{"rust", "../../pkg/lang/testdata/lx6/rust/shapes.rs"},
	{"typescript", "../../pkg/lang/testdata/lx6/typescript/shapes.ts"},
}

func mkUnsorted() []core.SymbolNode {
	return []core.SymbolNode{{Name: "b", Line: 2}, {Name: "a", Line: 1}}
}

func readLX6Fixture(t testing.TB, path string) []byte {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return src
}

// TestDoorWithoutDocSpansWantIsUnchanged (F52-R2): over the door corpus and
// the LX-6 fixtures, each existing want (none, call lines, fingerprints, both)
// returns the same nodes, call lines, fingerprints, reason and error with the
// DocSpans want added as without it; without it the binder never runs and no
// span is returned; with it a doc-span dialect returns one span per node and
// any other dialect claims none.
func TestDoorWithoutDocSpansWantIsUnchanged(t *testing.T) {
	files := doorFiles(t)
	for _, fx := range lx6Fixture {
		files = append(files, doorFile{fx.dialect, filepath.Base(fx.path), readLX6Fixture(t, fx.path)})
	}
	for _, f := range files {
		e, err := NewTSExtractor(f.dialect)
		if err != nil {
			t.Fatal(err)
		}
		defer e.Close()
		for _, w := range []DoorWant{{}, {CallLines: true}, {Fingerprints: true}, {CallLines: true, Fingerprints: true}} {
			reads, runs := tsDocSpanReads.Load(), tsDocSpanQueryRuns.Load()
			n1, o1, why1, err1 := e.ExtractDoor("svc", f.path, f.src, w)
			if tsDocSpanReads.Load() != reads || tsDocSpanQueryRuns.Load() != runs {
				t.Errorf("%s want %+v: the doc-span binder ran without the want", f.path, w)
			}
			if o1.DocSpans != nil || o1.Want.DocSpans {
				t.Errorf("%s want %+v: doc spans nobody asked for: %+v", f.path, w, o1.DocSpans)
			}
			wd := w
			wd.DocSpans = true
			n2, o2, why2, err2 := e.ExtractDoor("svc", f.path, f.src, wd)
			if (err1 == nil) != (err2 == nil) || why1 != why2 || !reflect.DeepEqual(n1, n2) ||
				!reflect.DeepEqual(o1.CallLines, o2.CallLines) || !reflect.DeepEqual(o1.Fingerprints, o2.Fingerprints) ||
				o1.Want != (DoorWant{CallLines: o2.Want.CallLines, Fingerprints: o2.Want.Fingerprints}) {
				t.Errorf("%s want %+v: adding DocSpans changed another output", f.path, w)
			}
			if err2 != nil {
				continue
			}
			if tsDocSpanDialect(f.dialect) {
				if !o2.Want.DocSpans || len(o2.DocSpans) != len(n2) {
					t.Errorf("%s want %+v: %d doc spans for %d nodes (claimed %v)", f.path, wd, len(o2.DocSpans), len(n2), o2.Want.DocSpans)
				}
			} else if o2.Want.DocSpans || o2.DocSpans != nil {
				t.Errorf("%s: a dialect without a doc-span rule claims spans", f.path)
			}
		}
	}
}

// TestProductPathRunsNoDocSpanQuery (F52-R2): Extract, ExtractReport and
// ExtractWithFileSpecs, and the call-lines door, run neither the doc-span query nor the binder, in every
// doc-span dialect and through an injecting host; the doc-span door runs both
// (the binder alone where the rule needs no query: c and java).
func TestProductPathRunsNoDocSpanQuery(t *testing.T) {
	files := []doorFile{{"html", "p.html", []byte("<html>\n<script>\n/** f */\nfunction f() {}\n</script>\n</html>\n")}}
	for _, fx := range lx6Fixture {
		files = append(files, doorFile{fx.dialect, filepath.Base(fx.path), readLX6Fixture(t, fx.path)})
	}
	for _, f := range files {
		e, err := NewTSExtractor(f.dialect)
		if err != nil {
			t.Fatal(err)
		}
		defer e.Close()
		reads, runs := tsDocSpanReads.Load(), tsDocSpanQueryRuns.Load()
		if _, err := e.Extract("svc", f.path, f.src); err != nil {
			t.Fatal(err)
		}
		if _, _, err := e.ExtractReport("svc", f.path, f.src); err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := e.ExtractWithFileSpecs("svc", f.path, f.src); err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := e.ExtractCallLines("svc", f.path, f.src); err != nil {
			t.Fatal(err)
		}
		if n, q := tsDocSpanReads.Load()-reads, tsDocSpanQueryRuns.Load()-runs; n != 0 || q != 0 {
			t.Errorf("%s: product path ran the binder %d times and the doc-span query %d times", f.path, n, q)
		}
		if !tsDocSpanDialect(f.dialect) {
			continue
		}
		if _, _, _, err := e.ExtractDoor("svc", f.path, f.src, DoorWant{DocSpans: true}); err != nil {
			t.Fatal(err)
		}
		if tsDocSpanReads.Load() == reads {
			t.Errorf("%s: the doc-span door ran no binder, so the counter proves nothing", f.path)
		}
		if q := tsDocSpanQueryRuns.Load() - runs; (q == 0) != (tsDocRules[f.dialect].query == "") {
			t.Errorf("%s: the doc-span door ran %d queries (rule query %q)", f.path, q, tsDocRules[f.dialect].query)
		}
	}
}

// TestDocSpansAlignAfterSort: the tags engine emits definitions out of line
// order (a nested definition before its container ends, two on one line), and
// the sort must carry each span with its node. Each bound span sits directly
// above its own node in the fixtures, and every span is one of the lines the
// fixture's comment ends on.
func TestDocSpansAlignAfterSort(t *testing.T) {
	src := []byte("struct outer {\n  /* x doc */\n  int x;\n};\n/* b doc */\nint b(void) { return 0; } int a(void) { return 1; }\n/* z doc */\nint z;\n")
	e, err := NewTSExtractor("c")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	nodes, out, _, err := e.ExtractDoor("svc", "a.c", src, DoorWant{DocSpans: true})
	if err != nil || len(out.DocSpans) != len(nodes) {
		t.Fatalf("%d spans for %d nodes, err %v", len(out.DocSpans), len(nodes), err)
	}
	want := map[string]DocSpan{"outer": {}, "outer.x": {2, 2}, "b": {5, 5}, "a": {}, "z": {7, 7}}
	for i, n := range nodes {
		w, ok := want[n.Name]
		if !ok {
			continue
		}
		delete(want, n.Name)
		if out.DocSpans[i] != w {
			t.Errorf("%s at %d: span %+v, want %+v", n.Name, n.Line, out.DocSpans[i], w)
		}
	}
	if len(want) != 0 {
		t.Errorf("nodes missing: %v (%+v)", want, nodes)
	}
}

// TestSortNodesWithSidecarsFaultsOnDocSpanMisalignment (K255): a doc-span
// sidecar of the wrong length is a fault returned before anything moves, and
// an aligned one moves with its node.
func TestSortNodesWithSidecarsFaultsOnDocSpanMisalignment(t *testing.T) {
	nodes := mkUnsorted()
	out := &DoorOut{Want: DoorWant{DocSpans: true}, DocSpans: []DocSpan{{1, 1}}}
	err := sortNodesWithSidecars(nodes, out)
	if err == nil || !strings.Contains(err.Error(), "doc-span sidecar has 1 entries for 2 nodes") {
		t.Fatalf("short doc-span sidecar: err %v", err)
	}
	if nodes[0].Name != "b" {
		t.Errorf("a faulted sort moved nodes: %+v", nodes)
	}
	out = &DoorOut{Want: DoorWant{CallLines: true, DocSpans: true}, CallLines: []CallLines{{"x": {2}}, {"y": {1}}}, DocSpans: []DocSpan{{9, 9}, {7, 8}}}
	if err := sortNodesWithSidecars(nodes, out); err != nil {
		t.Fatal(err)
	}
	if nodes[0].Name != "a" || out.DocSpans[0] != (DocSpan{7, 8}) || out.DocSpans[1] != (DocSpan{9, 9}) || out.CallLines[0]["y"] == nil {
		t.Errorf("doc spans did not move with their nodes: %+v %+v", nodes, out.DocSpans)
	}
	out = &DoorOut{DocSpans: []DocSpan{{1, 1}}} // not wanted: ignored
	if err := sortNodesWithSidecars(mkUnsorted(), out); err != nil || len(out.DocSpans) != 1 {
		t.Errorf("an unwanted doc-span sidecar was checked or moved: %v %+v", err, out)
	}
}

// TestDocSpansInjectedAndHostedReadZero (design A case 8): a definition read
// from an injected range (an html script) or a hosted one (a Vue script) reads
// 0, even when the door is made to want spans for a host without a rule:
// the sidecar stays aligned and every span is 0. Through the public door such
// a host claims no spans.
func TestDocSpansInjectedAndHostedReadZero(t *testing.T) {
	const js = "/** f is documented. */\nfunction f() { return 0; }\n"
	for _, h := range []struct{ dialect, path, src string }{
		{"html", "p.html", "<html>\n<body>\n<script>\n" + js + "</script>\n</body>\n</html>\n"},
		{"vue", "c.vue", "<script>\n" + js + "export default {}\n</script>\n<template><div/></template>\n"},
	} {
		e, err := NewTSExtractor(h.dialect)
		if err != nil {
			t.Fatal(err)
		}
		defer e.Close()
		src := []byte(h.src)
		nodes, out, _, err := e.ExtractDoor("svc", h.path, src, DoorWant{CallLines: true, DocSpans: true})
		if err != nil || out.Want.DocSpans || out.DocSpans != nil || len(out.CallLines) != len(nodes) {
			t.Errorf("%s: public door claims spans %v (%d) for %d nodes, err %v", h.path, out.Want.DocSpans, len(out.DocSpans), len(nodes), err)
		}
		forced := &DoorOut{Want: DoorWant{DocSpans: true}}
		variant := e.variantFor(h.path, src)
		e.mu.Lock()
		fn, _, err := e.extractNodesLocked(variant, "svc", h.path, src, nil, forced)
		e.mu.Unlock()
		if err != nil || len(forced.DocSpans) != len(fn) {
			t.Fatalf("%s forced: %d spans for %d nodes, err %v", h.path, len(forced.DocSpans), len(fn), err)
		}
		sawF := false
		for i, n := range fn {
			if n.Name == "f" {
				sawF = true
			}
			if forced.DocSpans[i] != (DocSpan{}) {
				t.Errorf("%s: %s at %d reads span %+v from an injected range", h.path, n.Name, n.Line, forced.DocSpans[i])
			}
		}
		if !sawF {
			t.Errorf("%s: the injected function is missing: %+v", h.path, fn)
		}
	}
}

// TestCHeaderDoorForwardsDocSpans (K260): the header router forwards the
// DocSpans want through its route: a c or cpp header binds its spans exactly
// as its grammar's door does, and an Objective-C header (no doc-span rule)
// claims none.
func TestCHeaderDoorForwardsDocSpans(t *testing.T) {
	c, err := NewTSExtractor("c")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	cpp, err := NewTSExtractor("cpp")
	if err != nil {
		t.Fatal(err)
	}
	defer cpp.Close()
	objc, err := NewTSExtractor("objective-c")
	if err != nil {
		t.Fatal(err)
	}
	defer objc.Close()
	h := NewCHeaderRouter(c, cpp).WithObjC(objc)
	for _, tc := range []struct {
		name, src string
		spans     bool
	}{
		{"c", "/* P is documented. */\nstruct P {\n  /* x is documented. */\n  int x;\n};\n", true},
		{"cpp", "namespace n {\n// W is documented.\nclass W {\npublic:\n  // r is documented.\n  void r();\n};\n}\n", true},
		{"objc", "#import <Foundation/Foundation.h>\n/** Foo is documented. */\n@interface Foo : NSObject\n- (void)run;\n@end\n", false},
	} {
		src := []byte(tc.src)
		want := DoorWant{CallLines: true, DocSpans: true}
		wn, wo, ww, err := h.Route(src).(DoorExtractor).ExtractDoor("svc", "x.h", src, want)
		if err != nil {
			t.Fatal(err)
		}
		nodes, out, why, err := h.ExtractDoor("svc", "x.h", src, want)
		if err != nil || why != ww || !reflect.DeepEqual(nodes, wn) || !reflect.DeepEqual(out, wo) || len(nodes) == 0 {
			t.Errorf("%s header: the door did not forward through its route: %+v", tc.name, out)
		}
		if out.Want.DocSpans != tc.spans || (tc.spans && len(out.DocSpans) != len(nodes)) || (!tc.spans && out.DocSpans != nil) {
			t.Errorf("%s header: claimed %v, %d spans for %d nodes", tc.name, out.Want.DocSpans, len(out.DocSpans), len(nodes))
		}
		bound := 0
		for _, s := range out.DocSpans {
			if s.Line != 0 {
				bound++
			}
		}
		if tc.spans && bound == 0 {
			t.Errorf("%s header: no span bound: %+v", tc.name, out.DocSpans)
		}
	}
}

// TestDocSpansStableOrder: one input read 100 times through the door gives one
// span sequence, per doc-span engine (each dialect's fixture, plus a c and a
// cpp header through the header route).
func TestDocSpansStableOrder(t *testing.T) {
	type read struct {
		name, path string
		ex         DoorExtractor
		src        []byte
	}
	var reads []read
	for _, fx := range lx6Fixture {
		e, err := NewTSExtractor(fx.dialect)
		if err != nil {
			t.Fatal(err)
		}
		defer e.Close()
		reads = append(reads, read{fx.dialect, filepath.Base(fx.path), e, readLX6Fixture(t, fx.path)})
	}
	c, _ := NewTSExtractor("c")
	defer c.Close()
	cpp, _ := NewTSExtractor("cpp")
	defer cpp.Close()
	h := NewCHeaderRouter(c, cpp)
	reads = append(reads,
		read{"c header", "shapes.h", h, readLX6Fixture(t, lx6Fixture[0].path)},
		read{"cpp header", "shapes.h", h, readLX6Fixture(t, lx6Fixture[1].path)})
	for _, r := range reads {
		t.Run(r.name, func(t *testing.T) {
			seen := map[string]bool{}
			bound := 0
			for i := 0; i < callLinesOrderReads; i++ {
				nodes, out, _, err := r.ex.ExtractDoor("svc", r.path, r.src, DoorWant{CallLines: true, DocSpans: true})
				if err != nil || len(out.DocSpans) != len(nodes) {
					t.Fatalf("%d spans for %d nodes, err %v", len(out.DocSpans), len(nodes), err)
				}
				b, err := json.Marshal(struct {
					N any
					D []DocSpan
				}{nodes, out.DocSpans})
				if err != nil {
					t.Fatal(err)
				}
				seen[string(b)] = true
				if i == 0 {
					for _, s := range out.DocSpans {
						if s.Line != 0 {
							bound++
						}
					}
				}
			}
			if len(seen) != 1 {
				t.Errorf("%s read %d times gave %d distinct (nodes, spans) sequences, want 1", r.name, callLinesOrderReads, len(seen))
			}
			if bound == 0 {
				t.Errorf("%s: no span bound, so the stability proves nothing", r.name)
			}
		})
	}
}
