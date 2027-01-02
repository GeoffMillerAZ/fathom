package compose

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestRollupScriptMembership(t *testing.T) {
	root := writeRollupTree(t, map[string]string{
		"package.json":                `{"name":"root","workspaces":["p/*","p/a/sub"]}`,
		"root.ts":                     "",
		"p/a/package.json":            `{"name":"a","dependencies":{"b":"*"}}`,
		"p/a/a.jsx":                   "",
		"p/a/src/b.tsx":               "",
		"p/a/src/lib.cjs":             "",
		"p/a/sub/package.json":        `{"name":"b"}`,
		"p/a/sub/a.mjs":               "",
		"p/a/sub/d.cts":               "",
		"p/a/sub/src/e.mts":           "",
		"p/a/nested/package.json":     `{"name":"other"}`,
		"p/a/nested/s.js":             "",
		"p/a/invalid/package.json":    "{",
		"p/a/invalid/test.ts":         "",
		"p/a/link/s.js":               "",
		"p/a/node_modules/x/index.js": "",
		"p/x/package.json":            `{"name":"dup"}`,
		"p/y/package.json":            `{"name":"dup"}`,
		"p/x/a.js":                    "",
		"p/y/b.ts":                    "",
		"p/a/README.md":               "",
	})
	if err := os.Symlink("../package.json", filepath.Join(root, "p/a/link/package.json")); err != nil {
		t.Fatal(err)
	}
	doc := runRollupTest(t, root, "-max-files", "1")
	for id, want := range map[string][]string{
		"npm-package:a": {"p/a/a.jsx", "p/a/src/b.tsx", "p/a/src/lib.cjs"},
		"npm-package:b": {"p/a/sub/a.mjs", "p/a/sub/d.cts", "p/a/sub/src/e.mts"},
	} {
		u := rollupUnitByID(t, doc, id)
		if !slices.Equal(u.Members, want) || u.Complete || !rollupHasCause(u, "imports-not-read") {
			t.Errorf("%s members %v, incomplete %v", id, u.Members, u.Incomplete)
		}
	}
	outside := []string{"root.ts", "p/a/nested/s.js", "p/a/invalid/test.ts", "p/a/link/s.js", "p/x/a.js", "p/y/b.ts"}
	if len(doc.Units) != 2+len(outside) || !slices.Equal(doc.Edges, []RollupEdge{{From: "npm-package:a", To: "npm-package:b", Kind: "declared"}}) {
		t.Fatalf("units %v, edges %v", rollupIDs(doc), doc.Edges)
	}
	for _, f := range outside {
		u := rollupUnitByID(t, doc, "file:"+f)
		if u.Reason != "no-workspace-member" || !slices.Equal(u.Members, []string{f}) || u.Complete || !rollupHasCause(u, "imports-not-read") {
			t.Errorf("%s: %+v", f, u)
		}
		if d := RollupDependents(doc, u.ID); d.Complete || !slices.Contains(d.Incomplete, RollupCause{Code: "imports-not-read"}) {
			t.Errorf("file dependents %+v", d)
		}
	}
}

func TestRollupScriptFallbackPreservesGo(t *testing.T) {
	tree := map[string]string{"go.mod": "module example.org/app\n", "a.go": "package a\n"}
	before := runRollupTest(t, writeRollupTree(t, tree), "-trust-unmeasured", "go")
	tree["a.ts"] = ""
	tree["web/a.js"] = ""
	tree["web/package.json"] = `{"name":"standalone"}`
	after := runRollupTest(t, writeRollupTree(t, tree), "-trust-unmeasured", "go")
	if len(after.Units) != len(before.Units)+2 {
		t.Fatalf("want both file units, got %v", rollupIDs(after))
	}
	for _, u := range before.Units {
		a, b := RollupDependents(before, u.ID), RollupDependents(after, u.ID)
		if a.Complete != b.Complete || a.IncompleteUnits != b.IncompleteUnits || !slices.Equal(a.Units, b.Units) {
			t.Errorf("%s dependents changed from %+v to %+v", u.ID, a, b)
		}
	}
}

func TestRollupScriptUncertainWorkspace(t *testing.T) {
	for _, tc := range []struct {
		root    string
		limited bool
	}{
		{`{"workspaces":["p/*","!p/{a,b}"]}`, false},
		{`{"workspaces":["p/*"]}`, true},
	} {
		inv := rollupInventory{
			Files: []string{"p/a/test.js"},
			Manifests: map[string]rollupManifest{
				"package.json":     {Src: []byte(tc.root)},
				"p/a/package.json": {Src: []byte(`{"name":"a"}`)},
			},
		}
		if tc.limited {
			inv.Skipped = []RollupSkip{{Path: ".", Reason: "entry-limit", Subtree: true}}
		}
		doc := planRollup(inv).roll(nil)
		if len(rollupUnitByID(t, doc, "npm-package:a").Members) != 0 || rollupUnitByID(t, doc, "file:p/a/test.js").Complete {
			t.Error("unverified membership")
		}
	}
}

func TestRollupEmbeddedScriptsKeepFileTargets(t *testing.T) {
	root := writeRollupTree(t, map[string]string{
		"go.mod":           "module example.org/app\n",
		"a.go":             "package app\nimport _ \"embed\"\n//go:embed web/a.js\nvar a string\n//go:embed b.js\nvar b string\n",
		"package.json":     `{"workspaces":["web"]}`,
		"web/package.json": `{"name":"web"}`,
		"web/a.js":         "export const a=1;",
		"b.js":             "alert(2);",
	})
	doc := runRollupTest(t, root, "-trust-unmeasured", "go")
	for _, name := range []string{"web/a.js", "b.js"} {
		target := rollupUnitByID(t, doc, "file:"+name)
		edge := RollupEdge{From: "go-package:example.org/app", To: target.ID, Kind: "embed", FileEdges: 1, Files: 1}
		if target.Reason != "not-go-source" || !slices.Contains(doc.Edges, edge) {
			t.Errorf("lost embed target %+v, edges %v", target, doc.Edges)
		}
		d := RollupDependents(doc, target.ID)
		if d.Complete || !slices.Contains(d.Units, edge.From) || !slices.Contains(d.Incomplete, RollupCause{Code: "imports-not-read"}) {
			t.Errorf("%s dependents %+v", name, d)
		}
		if name == "web/a.js" {
			if len(target.Members) != 0 || !slices.Equal(rollupUnitByID(t, doc, "npm-package:web").Members, []string{name}) {
				t.Errorf("want unique package assignment, got %+v", target)
			}
		} else if !rollupHasCause(target, "no-workspace-member") || !slices.Equal(target.Members, []string{name}) {
			t.Errorf("unassigned script %+v", target)
		}
	}
}
