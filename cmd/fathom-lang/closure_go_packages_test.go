package main

import (
	"path/filepath"
	"testing"
)

func TestClosureGoPackagesGolden(t *testing.T) {
	pinProvenanceForGolden(t)
	out, errw, code := runGraph(t, "closure", "-root", graphRoot, "-reverse", "-go-packages", "lib/lib.go")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	checkGolden(t, "graph-closure-go-packages.json", []byte(out))
	if err := validator(t, "closure-go-packages")([]byte(out)); err != nil {
		t.Errorf("the answer does not match its schema: %v", err)
	}
}

func TestClosureGoPackagesMisuse(t *testing.T) {
	for _, c := range []struct {
		name string
		args []string
		code int
	}{
		{"forward", []string{"lib/lib.go"}, 2},
		{"depth", []string{"-reverse", "-depth", "1", "lib/lib.go"}, 2},
		{"kinds", []string{"-reverse", "-kinds", "deps", "lib/lib.go"}, 2},
		{"rows", []string{"-reverse", "-rows", "lib/lib.go"}, 2},
		{"dot", []string{"-reverse", "-format", "dot", "lib/lib.go"}, 2},
		{"named root", []string{"-reverse", "-root", "a=" + graphRoot, "a:lib/lib.go"}, 2},
		{"not a Go file", []string{"-reverse", "py/a.py"}, 2},
		{"unread seed", []string{"-reverse", "nope.go"}, 1},
		{"missing root", []string{"-reverse", "-root", filepath.Join(graphRoot, "absent"), "lib/lib.go"}, 1},
	} {
		args := append([]string{"closure", "-root", graphRoot, "-go-packages"}, c.args...)
		if _, errw, code := runGraph(t, args...); code != c.code {
			t.Errorf("%s: exit %d, want %d: %s", c.name, code, c.code, errw)
		}
	}
}
