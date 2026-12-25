package extractor

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"testing"
)

// TestPythonAnnotatedAttributeNamesItsClass (LP2-239): a class attribute with
// an annotation and a value is named Owner.name, as every other attribute is,
// and keeps its calls. A module-level annotated name stays bare.
func TestPythonAnnotatedAttributeNamesItsClass(t *testing.T) {
	const src = `top: int = 0
class A: b: int = 2
class C:
    count: int
    total: int = Field(0)
    class D:
        total: int = 1
    if True:
        cond: int = 2
    twice: int = 1
    twice: int = 3
class E:
    def set(self):
        self.a = early()
    a: int = Field(0)
    c: int = one()
    c: int = two()
    p, q = pair()
    q: int = late()
`
	path := filepath.Join(t.TempDir(), "m.py")
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	e, err := NewTSExtractor("python")
	if err != nil {
		t.Fatalf("NewTSExtractor(python): %v", err)
	}
	defer e.Close()
	got := extractGolden(t, e, path)
	var have []string
	for _, s := range got.Symbols {
		if s.Kind != "PythonModule" && s.Kind != "PythonClass" {
			have = append(have, s.Name+":"+strconv.Itoa(s.Line))
		}
	}
	sort.Strings(have)
	want := []string{
		"A.b:2", "C.cond:9", "C.count:4", "C.total:5", "C.twice:10", "D.total:7",
		"E.a:14", "E.c:16", "E.p:18", "E.q:18", "E.set:13", "top:1",
	}
	if !reflect.DeepEqual(have, want) {
		t.Errorf("symbols = %v, want %v", have, want)
	}
	calls := map[string][]string{}
	for _, s := range got.Symbols {
		calls[s.Name] = s.Calls
	}
	// A dropped later definition gives its calls to the kept member.
	for name, want := range map[string][]string{
		"C.total": {"Field"},
		"E.a":     {"Field", "early"},
		"E.c":     {"one", "two"},
		"E.q":     {"late"},
	} {
		for _, c := range want {
			if !slices.Contains(calls[name], c) {
				t.Errorf("%s does not own the call %q: %v", name, c, calls[name])
			}
		}
	}
	if slices.Contains(calls["E.p"], "late") {
		t.Errorf("E.p owns its neighbour's call: %v", calls["E.p"])
	}
}
