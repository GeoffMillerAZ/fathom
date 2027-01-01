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
