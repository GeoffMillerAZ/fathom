package main

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func runRollupTest(t *testing.T, root string, extra ...string) compose.RollupReport {
	t.Helper()
	var out, errw bytes.Buffer
	args := append([]string{"rollup", "-root", root}, extra...)
	code := run(context.Background(), args, nil, &out, &errw)
	var doc compose.RollupReport
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil || code != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q: %v", code, &out, &errw, err)
	}
	return doc
}

func writeRollupTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func rollupUnitByID(t *testing.T, doc compose.RollupReport, id string) compose.RollupUnit {
	t.Helper()
	for _, u := range doc.Units {
		if u.ID == id {
			return u
		}
	}
	t.Fatalf("missing unit %s in %v", id, rollupIDs(doc))
	return compose.RollupUnit{}
}

func TestRollupDependentsUseUnitEdges(t *testing.T) {
	root := writeRollupTree(t, map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.24\n",
		"a/a.go":      "package a\n\nimport \"example.com/m/b\"\n\nvar _ = b.X\n",
		"b/b.go":      "package b\n\nimport \"example.com/m/c\"\n\nconst X = c.X\n",
		"c/c.go":      "package c\n\nconst X = 1\n",
		"c/c_test.go": "package c\n",
		"b/b_test.go": "package b_test\n\nimport \"example.com/m/a\"\n\nvar _ = a.Z\n",
	})
	doc := runRollupTest(t, root, "-trust-unmeasured", "go", "-dependents", "go-package:example.com/m/c")
	// The test unit of c depends on c, and of b on b and a; a test unit is
	// never a dependency, so nothing propagates past it.
	want := []string{"go-package:example.com/m/a", "go-package:example.com/m/b", "go-test:example.com/m/b[test]", "go-test:example.com/m/c[test]"}
	if doc.Dependents == nil || !slices.Equal(doc.Dependents.Units, want) || doc.Dependents.Of != "go-package:example.com/m/c" {
		t.Errorf("dependents %+v, want %v", doc.Dependents, want)
	}
}

// TestRollupDependentsCompleteness: the reverse closure states whether it is
// the whole answer. It is complete only when every Go unit reads complete and
// no edge is unresolved, which is wider than the exact reverse rule and sound.
func TestRollupDependentsCompleteness(t *testing.T) {
	base := map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.24\n",
		"a/a.go": "package a\n\nimport \"example.com/m/b\"\n\nvar _ = b.X\n",
		"b/b.go": "package b\n\nconst X = 1\n",
	}
	withOutside := maps.Clone(base)
	// An incomplete unit outside the closure of b.
	withOutside["z/z.go"] = "//go:build linux\n\npackage z\n"
	// a reaches b through an excluded directory: the in-module import of it
	// resolves to no unit, so a is a dependent the closure cannot see.
	through := func(dir string) map[string]string {
		return map[string]string{
			"go.mod":      "module example.com/m\n\ngo 1.24\n",
			"a/a.go":      "package a\n\nimport _ \"example.com/m/" + dir + "\"\n",
			dir + "/x.go": "package x\n\nimport _ \"example.com/m/b\"\n",
			"b/b.go":      "package b\n",
		}
	}
	for _, tc := range []struct {
		name       string
		tree       map[string]string
		extra      []string
		units      []string
		complete   bool
		incomplete int
	}{
		{"measured default", base, nil, []string{"go-package:example.com/m/a"}, true, 0},
		{"measured with explicit trust", base, []string{"-trust-unmeasured", "go"}, []string{"go-package:example.com/m/a"}, true, 0},
		{"trusted-outside", withOutside, []string{"-trust-unmeasured", "go"}, []string{"go-package:example.com/m/a"}, false, 2},
		// a reads incomplete (unresolved-edge) and so does its module.
		{"underscore-dir", through("_x"), []string{"-trust-unmeasured", "go"}, []string{"file:_x/x.go"}, false, 2},
		{"testdata-dir", through("testdata/x"), []string{"-trust-unmeasured", "go"}, []string{"file:testdata/x/x.go"}, false, 2},
	} {
		args := append(slices.Clone(tc.extra), "-dependents", "go-package:example.com/m/b")
		doc := runRollupTest(t, writeRollupTree(t, tc.tree), args...)
		d := doc.Dependents
		if d == nil || !slices.Equal(d.Units, tc.units) {
			t.Fatalf("%s: dependents %+v, want units %v", tc.name, d, tc.units)
		}
		if d.Complete != tc.complete || d.IncompleteUnits != tc.incomplete {
			t.Errorf("%s: complete=%v incomplete_units=%d, want %v and %d; units %+v", tc.name, d.Complete, d.IncompleteUnits, tc.complete, tc.incomplete, doc.Units)
		}
	}
}

func TestRollupRefusesArguments(t *testing.T) {
	var out, errw bytes.Buffer
	if code := run(context.Background(), []string{"rollup", "extra"}, nil, &out, &errw); code != 2 {
		t.Errorf("exit %d for a PATH argument", code)
	}
	if code := run(context.Background(), []string{"rollup", "-max-files", "0"}, nil, &out, &errw); code != 2 {
		t.Errorf("exit %d for -max-files 0", code)
	}
	out.Reset()
	if code := run(context.Background(), []string{"rollup", "-h"}, nil, &out, &errw); code != 0 || !strings.Contains(out.String(), "fathom-lang rollup") {
		t.Errorf("help exit %d: %q", code, &out)
	}
}

func rollupIDs(doc compose.RollupReport) []string {
	var ids []string
	for _, u := range doc.Units {
		ids = append(ids, u.ID)
	}
	return ids
}

// A module is used by whoever uses one of its packages, and a name that is no
// unit is refused rather than answered with no dependents.
func TestRollupDependentsOfModuleAndUnknownUnit(t *testing.T) {
	root := writeRollupTree(t, map[string]string{
		"go.work":  "go 1.24\n\nuse (\n\t./a\n\t./b\n)\n",
		"a/go.mod": "module example.com/a\n\ngo 1.24\n\nrequire example.com/b v1.0.0\n",
		"a/a.go":   "package a\n\nimport _ \"example.com/b/x\"\n",
		"b/go.mod": "module example.com/b\n\ngo 1.24\n",
		"b/x/x.go": "package x\n\nimport _ \"example.com/b/y\"\n",
		"b/y/y.go": "package y\n",
	})
	doc := runRollupTest(t, root, "-dependents", "go-module:example.com/b")
	want := []string{"go-package:example.com/a"}
	if doc.Dependents == nil || !slices.Equal(doc.Dependents.Units, want) || !doc.Dependents.Complete {
		t.Errorf("dependents %+v, want %v", doc.Dependents, want)
	}
	for _, id := range []string{"go-package:example.com/b", "go-package:nope", "example.com/b/x"} {
		if out, _, code := runCmd(t, "rollup", "-root", root, "-dependents", id); code != 2 || out != "" {
			t.Errorf("%s: exit %d, output %q, want usage error", id, code, out)
		}
	}
	if got := compose.RollupDependents(doc, "go-package:nope"); got.Complete {
		t.Errorf("unknown unit reads complete: %+v", got)
	}
}
