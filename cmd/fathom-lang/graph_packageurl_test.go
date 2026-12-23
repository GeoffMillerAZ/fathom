package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
)

func TestGraphPackageURLsOfTwoPins(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{"a", "b"} {
		write(dir+"/x.js", "require('dep')\n")
	}
	write("a/package.json", `{"dependencies":{"dep":"1.0.0"}}`)
	node := func() compose.NodeOut {
		t.Helper()
		out, errw, code := runGraph(t, "closure", "-root", root, "-trust-unmeasured", "javascript", "a/x.js", "b/x.js")
		var report closureReport
		if err := json.Unmarshal([]byte(out), &report); err != nil {
			t.Fatalf("exit %d: %v: %s", code, err, errw)
		}
		i := slices.IndexFunc(report.Nodes, func(n compose.NodeOut) bool { return n.ID == "x:npm:dep" })
		if i < 0 {
			t.Fatalf("no external node: %s", out)
		}
		return report.Nodes[i]
	}
	write("b/package.json", `{"dependencies":{"dep":"2.0.0"}}`)
	two := node()
	if want := []string{"pkg:npm/dep@1.0.0", "pkg:npm/dep@2.0.0"}; !slices.Equal(two.PackageURLs, want) || two.PackageWithheld != nil {
		t.Errorf("two pins: %q, withheld %q", two.PackageURLs, two.PackageWithheld)
	}
	write("b/package.json", `{"dependencies":{}}`)
	one := node()
	if !slices.Equal(one.PackageURLs, []string{"pkg:npm/dep@1.0.0"}) || !slices.Equal(one.PackageWithheld, []string{"unpinned"}) {
		t.Errorf("one pin: %q, withheld %q", one.PackageURLs, one.PackageWithheld)
	}
}
