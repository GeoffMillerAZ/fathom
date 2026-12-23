package extractor

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// doorCorpus is the dialect testdata every door test reads: the dialects with
// call-location queries (c, cpp, javascript, typescript), the other tags
// dialects the door serves, and the hosts that inject.
var doorCorpus = []struct{ dialect, glob string }{
	{"c", "c/testdata/*.c"},
	{"cpp", "cpp/testdata/*.cpp"},
	{"javascript", "javascript/testdata/*.js"},
	{"javascript", "javascript/testdata/*.jsx"},
	{"typescript", "typescript/testdata/*.ts"},
	{"typescript", "typescript/testdata/*.tsx"},
	{"python", "python/testdata/*.py"},
	{"rust", "rust/testdata/*.rs"},
	{"java", "java/testdata/*.java"},
	{"csharp", "csharp/testdata/*.cs"},
	{"html", "html/testdata/*.html"},
	{"vue", "vue/testdata/*.vue"},
	{"svelte", "svelte/testdata/*.svelte"},
	{"astro", "astro/testdata/*.astro"},
}

type doorFile struct {
	dialect, path string
	src           []byte
}

func doorFiles(t *testing.T) []doorFile {
	t.Helper()
	var files []doorFile
	for _, c := range doorCorpus {
		paths, err := filepath.Glob(filepath.Join("dialects", c.glob))
		if err != nil || len(paths) == 0 {
			t.Fatalf("corpus %s: %v %v", c.glob, paths, err)
		}
		for _, p := range paths {
			src, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, doorFile{c.dialect, filepath.Base(p), src})
		}
	}
	return files
}

const doorGoSrc = `package p

import "fmt"

type T struct{ A int }

var V = 1

const C = 2

func F(a int) int {
	fmt.Println(a)
	return G(a) + G(a)
}

func G(a int) int { return a }

func (t *T) M() { F(1) }
`

// TestDoorWrappersEqualExtractDoor: the older public doors are one-line
// wrappers over ExtractDoor, and the fingerprints-only want yields exactly the
// fingerprints of the both-sidecars want, with the nodes Extract returns.
func TestDoorWrappersEqualExtractDoor(t *testing.T) {
	g := NewGoExtractor()
	plain, err := g.Extract("svc", "a.go", []byte(doorGoSrc))
	if err != nil {
		t.Fatal(err)
	}
	nodes, lines, why, err := g.ExtractCallLines("svc", "a.go", []byte(doorGoSrc))
	if err != nil || why != "" {
		t.Fatal(err, why)
	}
	dNodes, out, _, _ := g.ExtractDoor("svc", "a.go", []byte(doorGoSrc), DoorWant{CallLines: true})
	if !reflect.DeepEqual(nodes, dNodes) || !reflect.DeepEqual(lines, out.CallLines) || out.Fingerprints != nil || !reflect.DeepEqual(nodes, plain) {
		t.Fatalf("ExtractCallLines is not ExtractDoor{CallLines}")
	}
	bn, bl, bf, _, err := g.ExtractFingerprints("svc", "a.go", []byte(doorGoSrc))
	if err != nil {
		t.Fatal(err)
	}
	dn, both, _, _ := g.ExtractDoor("svc", "a.go", []byte(doorGoSrc), DoorWant{CallLines: true, Fingerprints: true})
	if !reflect.DeepEqual(bn, dn) || !reflect.DeepEqual(bl, both.CallLines) || !reflect.DeepEqual(bf, both.Fingerprints) || len(bf) != len(bn) {
		t.Fatalf("ExtractFingerprints is not ExtractDoor{CallLines, Fingerprints}")
	}
	fn, only, _, _ := g.ExtractDoor("svc", "a.go", []byte(doorGoSrc), DoorWant{Fingerprints: true})
	if !reflect.DeepEqual(fn, plain) || only.CallLines != nil || !reflect.DeepEqual(only.Fingerprints, bf) {
		t.Fatalf("fingerprints-only door: nodes equal Extract %v, call lines %v, fingerprints equal both %v",
			reflect.DeepEqual(fn, plain), only.CallLines != nil, reflect.DeepEqual(only.Fingerprints, bf))
	}
	for _, f := range doorFiles(t) {
		e, err := NewTSExtractor(f.dialect)
		if err != nil {
			t.Fatal(err)
		}
		defer e.Close()
		n1, l1, w1, err1 := e.ExtractCallLines("svc", f.path, f.src)
		n2, o2, w2, err2 := e.ExtractDoor("svc", f.path, f.src, DoorWant{CallLines: true})
		if (err1 == nil) != (err2 == nil) || w1 != w2 || !reflect.DeepEqual(n1, n2) || !reflect.DeepEqual(l1, o2.CallLines) {
			t.Errorf("%s: ExtractCallLines is not ExtractDoor{CallLines}", f.path)
		}
		if err1 == nil && len(l1) != len(n1) {
			t.Errorf("%s: %d call-line entries for %d nodes", f.path, len(l1), len(n1))
		}
	}
}

// TestDoorWithoutCallLinesWantReadsNodesAsExtract (F52-R2 a, K253): the five
// steps that read the call-lines flag (the location query, the match split,
// the call attach, the module mint and the sidecar append) switch on
// Want.CallLines, never on a DoorOut existing. A door read that asks for no
// call lines returns the nodes Extract returns, Calls included, whatever else
// it asks for; asking for them changes only the sidecar.
func TestDoorWithoutCallLinesWantReadsNodesAsExtract(t *testing.T) {
	for _, f := range doorFiles(t) {
		e, err := NewTSExtractor(f.dialect)
		if err != nil {
			t.Fatal(err)
		}
		defer e.Close()
		want, errWant := e.Extract("svc", f.path, f.src)
		for _, w := range []DoorWant{{}, {Fingerprints: true}} {
			before := tsCallLocationQueries.Load()
			nodes, out, _, err := e.ExtractDoor("svc", f.path, f.src, w)
			if (err == nil) != (errWant == nil) || !reflect.DeepEqual(nodes, want) {
				t.Errorf("%s want %+v: nodes differ from Extract", f.path, w)
			}
			if out.CallLines != nil || out.Want.CallLines {
				t.Errorf("%s want %+v: unrequested call lines", f.path, w)
			}
			fingerprintDialect := f.dialect == "python" || f.dialect == "typescript" || f.dialect == "javascript" || f.dialect == "rust" || f.dialect == "java" || f.dialect == "csharp"
			if w.Fingerprints && fingerprintDialect && err == nil {
				if !out.Want.Fingerprints || len(out.Fingerprints) != len(nodes) {
					t.Errorf("%s: %d aligned %s fingerprints for %d nodes", f.path, len(out.Fingerprints), f.dialect, len(nodes))
				}
				ext := extOf(f.path)
				if f.dialect == "typescript" && ext == ".tsx" || f.dialect == "javascript" && ext == ".jsx" {
					for i, fp := range out.Fingerprints {
						if fp != (NodeFingerprint{Withheld: WithheldNoExactNode}) {
							t.Errorf("%s node %d: expected explicit JSX or TSX refusal, got %+v", f.path, i, fp)
						}
					}
				}
			} else if err == nil && (out.Want.Fingerprints || out.Fingerprints != nil) {
				t.Errorf("%s want %+v: unsupported or unrequested fingerprints", f.path, w)
			}
			if n := tsCallLocationQueries.Load() - before; n != 0 {
				t.Errorf("%s want %+v: %d call-location queries", f.path, w, n)
			}
		}
	}
}

// TestDoorNonHostedInjectionKeepsCallLines (F52-R2 b, K254): an html page's
// script is a non-hosted injection, read from a sliced source with a line
// offset. Its call lines are host lines, exactly as before the fold, and a
// read that asks for none gets none from the range and the same nodes.
func TestDoorNonHostedInjectionKeepsCallLines(t *testing.T) {
	src := []byte("<!doctype html>\n<html>\n<body>\n<script>\nfunction a() {\n  b();\n  b();\n}\nfunction b() {}\n</script>\n</body>\n</html>\n")
	e, err := NewTSExtractor("html")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	plain, err := e.Extract("svc", "p.html", src)
	if err != nil {
		t.Fatal(err)
	}
	nodes, out, _, err := e.ExtractDoor("svc", "p.html", src, DoorWant{CallLines: true})
	if err != nil || len(out.CallLines) != len(nodes) || len(nodes) != len(plain) {
		t.Fatalf("door: %d nodes, %d sidecars, %d plain, err %v", len(nodes), len(out.CallLines), len(plain), err)
	}
	var found bool
	for i, n := range nodes {
		if n.Name == "a" {
			found = true
			if n.Line != 5 {
				t.Errorf("a at line %d, want host line 5", n.Line)
			}
			if got := out.CallLines[i]["b"]; !reflect.DeepEqual(got, []int{6, 7}) {
				t.Errorf("a's call lines to b = %v, want host lines [6 7]", got)
			}
		}
	}
	if !found {
		t.Fatalf("the injected function is missing: %+v", nodes)
	}
	bare, none, _, err := e.ExtractDoor("svc", "p.html", src, DoorWant{})
	if err != nil || !reflect.DeepEqual(bare, plain) || none.CallLines != nil {
		t.Errorf("no-want door over an injected range: err %v, equal Extract %v, sidecar %v", err, reflect.DeepEqual(bare, plain), none.CallLines)
	}
}

// TestProductPathRunsNoCallLocationQuery (F52-R2): Extract, ExtractReport and
// ExtractWithFileSpecs run no door query; the call-lines door runs one.
func TestProductPathRunsNoCallLocationQuery(t *testing.T) {
	cases := map[string]string{"c": "a.c", "cpp": "a.cpp", "javascript": "a.js", "typescript": "a.ts"}
	// an injected script in html reads its call locations through the js peer.
	html := []byte("<html>\n<body>\n<script>\nfunction a() { b(); }\nfunction b() {}\n</script>\n</body>\n</html>\n")
	if h, err := NewTSExtractor("html"); err != nil {
		t.Fatal(err)
	} else {
		defer h.Close()
		before := tsCallLocationQueries.Load()
		if _, err := h.Extract("svc", "p.html", html); err != nil {
			t.Fatal(err)
		}
		if _, _, err := h.ExtractReport("svc", "p.html", html); err != nil {
			t.Fatal(err)
		}
		if n := tsCallLocationQueries.Load() - before; n != 0 {
			t.Errorf("html: product path ran %d call-location queries", n)
		}
	}
	src := []byte("void f() { g(); }\nvoid g() {}\n")
	jsSrc := []byte("function f() { g(); }\nfunction g() {}\n")
	for d, p := range cases {
		e, err := NewTSExtractor(d)
		if err != nil {
			t.Fatal(err)
		}
		defer e.Close()
		s := src
		if d == "javascript" || d == "typescript" {
			s = jsSrc
		}
		before := tsCallLocationQueries.Load()
		if _, err := e.Extract("svc", p, s); err != nil {
			t.Fatal(err)
		}
		if _, _, err := e.ExtractReport("svc", p, s); err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := e.ExtractWithFileSpecs("svc", p, s); err != nil {
			t.Fatal(err)
		}
		if n := tsCallLocationQueries.Load() - before; n != 0 {
			t.Errorf("%s: product path ran %d call-location queries", d, n)
		}
		if _, _, _, err := e.ExtractDoor("svc", p, s, DoorWant{CallLines: true}); err != nil {
			t.Fatal(err)
		}
		if n := tsCallLocationQueries.Load() - before; n == 0 {
			t.Errorf("%s: the call-lines door ran no call-location query, so the counter proves nothing", d)
		}
	}
}

// TestSortNodesWithSidecarsFaultsOnMisalignment (K255): a wanted sidecar whose
// length is not the node count is a fault returned before anything moves; an
// aligned one moves with its node; a sidecar nobody asked for is ignored.
func TestSortNodesWithSidecarsFaultsOnMisalignment(t *testing.T) {
	mk := func() []core.SymbolNode {
		return []core.SymbolNode{{Name: "b", Line: 2}, {Name: "a", Line: 1}}
	}
	lines := func() []CallLines { return []CallLines{{"x": {2}}, {"y": {1}}} }

	nodes := mk()
	out := &DoorOut{Want: DoorWant{CallLines: true}, CallLines: lines()[:1]}
	err := sortNodesWithSidecars(nodes, out)
	if err == nil || !strings.Contains(err.Error(), "call-line sidecar has 1 entries for 2 nodes") {
		t.Fatalf("short call-line sidecar: err %v", err)
	}
	if nodes[0].Name != "b" {
		t.Errorf("a faulted sort moved nodes: %+v", nodes)
	}
	out = &DoorOut{Want: DoorWant{Fingerprints: true}, Fingerprints: make([]NodeFingerprint, 3)}
	if err := sortNodesWithSidecars(mk(), out); err == nil || !strings.Contains(err.Error(), "fingerprint sidecar has 3 entries for 2 nodes") {
		t.Fatalf("long fingerprint sidecar: err %v", err)
	}
	out = &DoorOut{Want: DoorWant{CallLines: true, Fingerprints: true}, CallLines: lines(), Fingerprints: []NodeFingerprint{{Withheld: "b"}, {Withheld: "a"}}}
	nodes = mk()
	if err := sortNodesWithSidecars(nodes, out); err != nil {
		t.Fatal(err)
	}
	if nodes[0].Name != "a" || out.CallLines[0]["y"] == nil || out.Fingerprints[0].Withheld != "a" || out.Fingerprints[1].Withheld != "b" {
		t.Errorf("sidecars did not move with their nodes: %+v %+v %+v", nodes, out.CallLines, out.Fingerprints)
	}
	out = &DoorOut{CallLines: lines()[:1]} // not wanted: ignored, and not moved
	nodes = mk()
	if err := sortNodesWithSidecars(nodes, out); err != nil || nodes[0].Name != "a" || len(out.CallLines) != 1 {
		t.Errorf("an unwanted sidecar was checked or moved: %v %+v", err, out)
	}
	nodes = mk()
	if err := sortNodesWithSidecars(nodes, nil); err != nil || nodes[0].Name != "a" {
		t.Errorf("nil out: %v %+v", err, nodes)
	}
}

// TestCHeaderDoorForwardsThroughItsRoute (K260): the header router's door reads
// through the route Extract picks, C or C++, with the same nodes and lines.
func TestCHeaderDoorForwardsThroughItsRoute(t *testing.T) {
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
	for name, src := range map[string]string{
		"objc": "#import <Foundation/Foundation.h>\n@interface Foo : NSObject\n- (void)run:(int)a with:(int)b;\n@end\n",
		"c":    "static inline int f(void) { return g(); }\nint g(void);\n",
		"cpp":  "namespace n {\nclass W {\npublic:\n  void r() { s(); }\n  void s() {}\n};\n}\n",
	} {
		src := []byte(src)
		route := h.Route(src)
		wantNodes, wantOut, wantWhy, err := route.(DoorExtractor).ExtractDoor("svc", "x.h", src, DoorWant{CallLines: true})
		if err != nil {
			t.Fatal(err)
		}
		nodes, out, why, err := h.ExtractDoor("svc", "x.h", src, DoorWant{CallLines: true})
		if err != nil || why != wantWhy || !reflect.DeepEqual(nodes, wantNodes) || !reflect.DeepEqual(out.CallLines, wantOut.CallLines) || out.Want != wantOut.Want || len(out.CallLines) != len(nodes) || len(nodes) == 0 {
			t.Errorf("%s header: door did not forward through its route: %+v", name, out)
		}
		plain, err := h.Extract("svc", "x.h", src)
		if err != nil || !reflect.DeepEqual(plain, nodes) {
			t.Errorf("%s header: door nodes differ from Extract", name)
		}
	}
}

type extractOnly struct{}

func (extractOnly) Extract(service, relPath string, src []byte) ([]core.SymbolNode, error) {
	return []core.SymbolNode{{Name: "x"}}, nil
}

// TestExtractDoorFallbackReportsOnlyWhatItComputed (K264): the fallback for an
// extractor with no door echoes no sidecar it did not fill, so the alignment
// check cannot fault on an unfilled want.
func TestExtractDoorFallbackReportsOnlyWhatItComputed(t *testing.T) {
	nodes, out, _, err := extractDoor(extractOnly{}, "svc", "a.x", nil, DoorWant{CallLines: true, Fingerprints: true})
	if err != nil || len(nodes) != 1 {
		t.Fatalf("nodes %v err %v", nodes, err)
	}
	if out.Want.Fingerprints || out.Want.CallLines || out.Fingerprints != nil || out.CallLines != nil {
		t.Errorf("fallback claims outputs it did not compute: %+v", out)
	}
	if err := out.aligned(len(nodes)); err != nil {
		t.Errorf("aligned: %v", err)
	}
}
