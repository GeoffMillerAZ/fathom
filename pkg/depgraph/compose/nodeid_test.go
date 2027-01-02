package compose

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Keep the list independent of the parser, so a missing parser case fails
// the round trip instead of silently dropping the example.
func goldenIDCandidate(s string) bool {
	kind, _, ok := strings.Cut(s, ":")
	if ok {
		switch kind {
		case "f", "d", "s", "x", "file", "go-module", "go-package", "go-test", "ext":
			return true
		}
	}
	return false
}

// goldenNodeIDs collects every string value in the closure goldens that
// reads as a graph node id. A golden that goes missing or changes shape
// fails here, so the round trip never passes on an empty set.
func goldenNodeIDs(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("../../../cmd/fathom-lang/testdata/golden/graph-closure*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("closure goldens not found: %v", err)
	}
	seen := map[string]bool{}
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for _, e := range x {
				walk(e)
			}
		case []any:
			for _, e := range x {
				walk(e)
			}
		case string:
			if goldenIDCandidate(x) {
				seen[x] = true
			}
		}
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var doc any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		walk(doc)
	}
	out := make([]string, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}

func TestParseNodeIDGoldenRoundTrip(t *testing.T) {
	ids := goldenNodeIDs(t)
	kinds := map[string]bool{}
	for _, id := range ids {
		n, err := ParseNodeID(id)
		if err != nil {
			t.Errorf("ParseNodeID(%q): %v", id, err)
			continue
		}
		if got := n.String(); got != id {
			t.Errorf("round trip of %q gave %q", id, got)
		}
		kinds[n.Kind] = true
	}
	for _, k := range []string{nodeFile, nodeDir, nodeSymbol} {
		if !kinds[k] {
			t.Errorf("golden ids hold no %q node: the round trip is not exercising it", k)
		}
	}
}

func TestParseNodeIDForms(t *testing.T) {
	cases := []struct {
		id   string
		want NodeID
	}{
		{"f:main.go", NodeID{Kind: nodeFile, Path: "main.go"}},
		{"f:a:b#c.go", NodeID{Kind: nodeFile, Path: "a:b#c.go"}},
		{"d:lib/", NodeID{Kind: nodeDir, Path: "lib"}},
		{"d:./", NodeID{Kind: nodeDir, Path: "."}},
		{"s:lib/a.go#Run", NodeID{Kind: nodeSymbol, Path: "lib/a.go", Key: "Run"}},
		{"s:lib/a.go#Run~0123456789ab", NodeID{Kind: nodeSymbol, Path: "lib/a.go", Key: "Run", Disambiguator: "0123456789ab"}},
		{"s:a%23b.go#X%25Y", NodeID{Kind: nodeSymbol, Path: "a#b.go", Key: "X%Y"}},
		{"s:a.go#T%7E1", NodeID{Kind: nodeSymbol, Path: "a.go", Key: "T~1"}},
		{"x:github.com/a/b", NodeID{Kind: nodeExternal, Name: "github.com/a/b"}},
		{"file:a.py", NodeID{Kind: rollupFile, Name: "a.py"}},
		{"go-package:example.com/m/p", NodeID{Kind: rollupGoPackage, Name: "example.com/m/p"}},
		{"go-test:example.com/m/p[test]", NodeID{Kind: rollupGoTest, Name: "example.com/m/p[test]"}},
		{"go-module:example.com/m", NodeID{Kind: rollupGoModule, Name: "example.com/m"}},
		{"ext:left-pad", NodeID{Kind: rollupExternal, Name: "left-pad"}},
	}
	for _, c := range cases {
		if !goldenIDCandidate(c.id) {
			t.Errorf("closure golden collector skips %q", c.id)
		}
		got, err := ParseNodeID(c.id)
		if err != nil {
			t.Errorf("ParseNodeID(%q): %v", c.id, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseNodeID(%q) = %+v, want %+v", c.id, got, c.want)
		}
		if s := got.String(); s != c.id {
			t.Errorf("String of %q = %q", c.id, s)
		}
	}
}

func TestParseNodeIDRejects(t *testing.T) {
	for _, id := range []string{
		"", "f:", "d:", "d:/", "d:lib", "s:", "s:a.go", "s:a.go#", "s:#Run",
		"s:a%41.go#Run", "s:a.go#T%7e1", "s:a.go#Run%41",
		"f:/abs.go", "f:../up.go", "f:a/./b.go", "d:a//", "d:a/../b/",
		"q:x", "file:", "go-package:", "x:", "Foo:bar", "f",
	} {
		if n, err := ParseNodeID(id); err == nil {
			t.Errorf("ParseNodeID(%q) = %+v, want an error", id, n)
		}
	}
}

func TestSeedTargetExternalCollision(t *testing.T) {
	b := newGraph()
	b.addFile("x:lib.js")
	b.declare(b.extRef("lib.js"))
	if id, err := b.SeedTarget("x:lib.js"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("collision returned %q, %v", id, err)
	}
	if id, err := b.SeedTarget("f:x:lib.js"); err != nil || id != "f:x:lib.js" {
		t.Fatalf("explicit file returned %q, %v", id, err)
	}
}
