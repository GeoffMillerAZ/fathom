package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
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
	check := func(wantURLs, wantWithheld []string) {
		t.Helper()
		for _, mode := range []string{"", "-brief", "-rows"} {
			args := []string{"closure", "-root", root, "-trust-unmeasured", "javascript"}
			if mode != "" {
				args = append(args, mode)
			}
			out, errw, code := runGraph(t, append(args, "a/x.js", "b/x.js")...)
			var report closureReport
			if mode == "-rows" {
				if err := validateRows(validator(t, "closure-rows"), out); err != nil {
					t.Fatal(err)
				}
				for line := range strings.Lines(out) {
					var row struct {
						Row string `json:"row"`
						compose.NodeOut
					}
					if err := json.Unmarshal([]byte(line), &row); err != nil {
						t.Fatal(err)
					}
					if row.Row == "node" {
						report.Nodes = append(report.Nodes, row.NodeOut)
					}
				}
			} else if err := json.Unmarshal([]byte(out), &report); err != nil {
				t.Fatalf("%s exit %d: %v: %s", mode, code, err, errw)
			}
			n := 0
			for _, node := range report.Nodes {
				if node.ID != "x:npm:dep" {
					continue
				}
				n++
				if !slices.Equal(node.PackageURLs, wantURLs) || !slices.Equal(node.PackageWithheld, wantWithheld) ||
					(wantWithheld == nil && node.PackageWithheld != nil) {
					t.Errorf("%s: URLs %q, withheld %q, want %q and %q", mode, node.PackageURLs, node.PackageWithheld, wantURLs, wantWithheld)
				}
			}
			if n != 1 {
				t.Errorf("%s: got %d x:npm:dep nodes, want one (exit %d: %s)", mode, n, code, errw)
			}
		}
	}
	write("b/package.json", `{"dependencies":{"dep":"2.0.0"}}`)
	check([]string{"pkg:npm/dep@1.0.0", "pkg:npm/dep@2.0.0"}, nil)
	write("b/package.json", `{"dependencies":{}}`)
	check([]string{"pkg:npm/dep@1.0.0"}, []string{"unpinned"})
}

func TestGraphPackageURLsGoModules(t *testing.T) {
	const id = "x:go:example.com/dep+example.com/dep/api"
	const src = "package app\nimport _ \"example.com/dep/api\"\n"
	root := pathsTree(t, map[string]string{
		"a/go.sum": "example.com/dep v1.9.0 h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\n",
		"b/go.sum": "example.com/dep v1.1.0 h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\n",
		"a/go.mod": "module example.com/a\n\ngo 1.22\n\nrequire example.com/dep v1.9.0\n",
		"b/go.mod": "module example.com/b\n\ngo 1.22\n\nrequire example.com/dep v1.1.0\n",
		"a/app.go": src, "b/app.go": src,
	})
	out, stderr, code := runGraph(t, "closure", "-root", root, "-deps-kinds", "import", "a/app.go", "b/app.go")
	var report closureReport
	if err := json.Unmarshal([]byte(out), &report); err != nil || code != 0 {
		t.Fatalf("exit %d: %s %v", code, stderr, err)
	}
	want := []string{"pkg:golang/example.com/dep@v1.1.0#api", "pkg:golang/example.com/dep@v1.9.0#api"}
	var matches int
	for _, node := range report.Nodes {
		if node.ID == id {
			matches++
			if !slices.Equal(node.PackageURLs, want) || node.PackageWithheld != nil {
				t.Errorf("%s: %+v, want %q", id, node, want)
			}
		}
	}
	if matches != 1 {
		t.Fatalf("want one %s, got %+v", id, report.Nodes)
	}
}

func TestGraphPackageURLsNamedRoots(t *testing.T) {
	const src = "require('dep')\n"
	left := pathsTree(t, map[string]string{
		"index.js":     src,
		"package.json": `{"name":"left","dependencies":{"dep":"1.2.3"}}`,
	})
	right := pathsTree(t, map[string]string{
		"index.js":     src,
		"package.json": `{"name":"right","dependencies":{}}`,
	})
	out, stderr, code := runGraph(t, "closure", "-root", "left="+left, "-root", "right="+right, "left:index.js", "right:index.js")
	var report closureReport
	if err := json.Unmarshal([]byte(out), &report); err != nil || code != 0 {
		t.Fatalf("exit %d: %s %v", code, stderr, err)
	}
	var ids []string
	for _, node := range report.Nodes {
		if node.Kind != "external" {
			continue
		}
		ids = append(ids, node.ID)
		if node.Root == "left" {
			if !slices.Equal(node.PackageURLs, []string{"pkg:npm/dep@1.2.3"}) || node.PackageWithheld != nil {
				t.Errorf("left pin: %+v", node)
			}
		} else if node.Root != "right" || node.PackageURLs != nil || !slices.Equal(node.PackageWithheld, []string{"unpinned"}) {
			t.Errorf("right refusal: %+v", node)
		}
	}
	if !slices.Equal(ids, []string{"left:x:npm:dep", "right:x:npm:dep"}) {
		t.Fatalf("unexpected external nodes: %+v", report.Nodes)
	}
}
