package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// -any-build expands a package over its guarded members and marks only the
// arcs that lead to them.
func TestClosureAnyBuild(t *testing.T) {
	root := writeTree(t, map[string]string{
		"go.mod":      "module example.org/any\ngo 1.26\n",
		"main.go":     "package main\nimport _ \"example.org/any/lib\"\n",
		"lib/a.go":    "package lib\n",
		"lib/b.go":    "//go:build windows\n\npackage lib\n",
		"lib/c_js.go": "package lib\n",
	})
	args := []string{"closure", "-root", root, "-trust-unmeasured", "go", "-deps-kinds", "import", "-any-build", "main.go"}
	stdout, stderr, code := runGraph(t, args...)
	var report struct {
		Complete bool `json:"complete"`
		Arcs     []struct {
			To          string `json:"to"`
			BuildTagged bool   `json:"build_tagged"`
		} `json:"arcs"`
	}
	if code != 0 || json.Unmarshal([]byte(stdout), &report) != nil || !report.Complete {
		t.Fatalf("closure -any-build = %d %s %s", code, stderr, stdout)
	}
	got := map[string]bool{}
	for _, a := range report.Arcs {
		got[a.To] = a.BuildTagged
	}
	for to, tagged := range map[string]bool{"d:lib/": false, "f:lib/a.go": false, "f:lib/b.go": true, "f:lib/c_js.go": true} {
		if have, ok := got[to]; !ok || have != tagged {
			t.Errorf("arc to %s: present=%v tagged=%v in %s", to, ok, have, stdout)
		}
	}
	_, stderr, code = runGraph(t, append(args[:len(args)-1], "-go-config", "linux/amd64/cgo0", "main.go")...)
	if code != 2 || !strings.Contains(stderr, "-any-build") {
		t.Errorf("-go-config with -any-build = %d %s", code, stderr)
	}
}

// A suffix can contradict an otherwise admissible build header. The
// any-build directory must then retain its stop instead of inventing a path.
func TestClosureAnyBuildConflictingTargets(t *testing.T) {
	root := writeTree(t, map[string]string{
		"go.mod":         "module example.org/m\ngo 1.26\n",
		"app.go":         "package app\nimport _ \"example.org/m/lib\"\n",
		"lib/base.go":    "package lib\n",
		"lib/a_linux.go": "//go:build windows\n\npackage lib\n",
	})
	stdout, stderr, code := runGraph(t, "closure", "-root", root, "-trust-unmeasured", "go", "-deps-kinds", "import", "-any-build", "app.go")
	var report closureReport
	if code != 0 || stderr != "" || json.Unmarshal([]byte(stdout), &report) != nil {
		t.Fatalf("closure -any-build = %d %s %s", code, stderr, stdout)
	}
	for _, a := range report.Arcs {
		if a.To == "f:lib/a_linux.go" {
			t.Errorf("impossible arc: %+v", a)
		}
	}
	for _, s := range report.Stoppers {
		if s.ID == "d:lib/" && s.Class == "may" && !report.Complete {
			for _, stop := range s.Stops {
				if stop.Code == "directory-dependency" {
					return
				}
			}
		}
	}
	t.Fatalf("missing directory stop: %+v", report.Stoppers)
}
