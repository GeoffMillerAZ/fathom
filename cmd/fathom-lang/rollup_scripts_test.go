package main

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
)

func TestRollupScriptEdges(t *testing.T) {
	root := writeRollupTree(t, map[string]string{
		"package.json":      `{"workspaces":["p/*"]}`,
		"p/a/package.json":  `{"name":"a","dependencies":{"dep":"1.2.3","b":"*","missing":"^4"}}`,
		"p/b/package.json":  `{"name":"b","dependencies":{"dep":"2.0.1"}}`,
		"package-lock.json": `{"lockfileVersion":3,"packages":{"":{"workspaces":["p/*"]},"p/a":{"name":"a","dependencies":{"dep":"1.2.3","b":"*","missing":"^4"}},"p/b":{"name":"b","dependencies":{"dep":"2.0.1"}},"node_modules/dep":{"version":"1.2.3"},"p/b/node_modules/dep":{"version":"2.0.1"}}}`,
		"p/a/i.js":          `import "../b/i.js"; import "../b/j.js"; import "./t.js"; import "dep"; import "missing"; import "node:path";`,
		"p/a/t.js":          `import "../b/i.js";`,
		"p/b/i.js":          `import "dep";`,
		"p/b/j.js":          "",
		"root.ts":           `import "./p/a/i.js";`,
	})
	const a, b = "npm-package:a", "npm-package:b"
	before := runRollupTest(t, root)
	if len(before.Edges) != 1 || before.Edges[0].Kind != "declared" {
		t.Fatalf("declaration-only default: %v", before.Edges)
	}
	doc := runRollupTest(t, root, "-script-edges", "-dependents", "ext:npm:dep")
	for _, want := range []compose.RollupEdge{
		before.Edges[0],
		{From: a, To: b, Kind: "import", FileEdges: 3, Files: 2},
		{From: "file:root.ts", To: a, Kind: "import", FileEdges: 1, Files: 1},
		{From: a, To: "file:package-lock.json", Kind: "config-ref", FileEdges: 1, Files: 1},
		{From: a, To: "ext:node:path", Kind: "import", FileEdges: 1, Files: 1},
	} {
		if !slices.Contains(doc.Edges, want) {
			t.Errorf("missing %+v in %+v", want, doc.Edges)
		}
	}
	if !slices.Contains(doc.WithinUnit, compose.RollupCount{Unit: a, Kind: "import", FileEdges: 1, Files: 1}) {
		t.Fatalf("internal %v", doc.WithinUnit)
	}
	if got := rollupUnitByID(t, doc, "ext:npm:dep").Pins; !slices.Equal(got, []string{"1.2.3", "2.0.1"}) {
		t.Errorf("pins %v", got)
	}
	if got := rollupUnitByID(t, doc, "ext:npm:missing").Pins; len(got) != 0 {
		t.Errorf("invented pins %v", got)
	}
	for _, id := range []string{a, b} {
		u := rollupUnitByID(t, doc, id)
		if !reflect.DeepEqual(u.Drift, rollupUnitByID(t, before, id).Drift) {
			t.Errorf("%s drift changed", id)
		}
		if u.Complete != (id == b) || slices.Contains(u.Incomplete, compose.RollupCause{Code: "imports-not-read"}) {
			t.Errorf("completeness %+v", u)
		}
	}
	if d := doc.Dependents; d == nil || d.Complete || !slices.Equal(d.Units, []string{"file:root.ts", a, b}) || d.IncompleteUnits != 2 {
		t.Errorf("reverse %+v", d)
	}
}

func TestRollupScriptEdgesBudgetAndReverse(t *testing.T) {
	tree := map[string]string{
		"package.json":     `{"workspaces":["p/*"]}`,
		"p/a/package.json": `{"name":"a"}`, "p/b/package.json": `{"name":"b"}`,
		"p/a/main.ts": `import "../b/help";`, "p/b/help.ts": "export {};",
	}
	const a, b = "npm-package:a", "npm-package:b"
	root := writeRollupTree(t, tree)
	doc := runRollupTest(t, root, "-script-edges", "-dependents", b)
	if d := doc.Dependents; d == nil || !d.Complete || !slices.Equal(d.Units, []string{a}) {
		t.Fatalf("known reverse %+v, units %+v", d, doc.Units)
	}
	tree["a.js"] = `require("./p/b/help.ts");`
	limited := runRollupTest(t, writeRollupTree(t, tree), "-script-edges", "-max-files", "1", "-dependents", b)
	if d := limited.Dependents; d == nil || d.Complete || !slices.Equal(d.Units, []string{a}) || d.IncompleteUnits != 2 {
		t.Errorf("limited reverse %+v", d)
	}
	if u := rollupUnitByID(t, limited, b); !slices.Contains(u.Incomplete, compose.RollupCause{Code: "not-read", Path: "p/b/help.ts"}) {
		t.Errorf("missing budget reason %+v", u)
	}
	if len(limited.Skipped) != 2 {
		t.Errorf("skips %v", limited.Skipped)
	}
}

func TestRollupScriptEdgesSkippedSource(t *testing.T) {
	root := writeRollupTree(t, map[string]string{
		"package.json": `{"workspaces":["web"]}`, "web/package.json": `{"name":"web"}`,
		"web/index.js": "export const x = 1;",
	})
	if err := os.Symlink("web/index.js", filepath.Join(root, "lost.js")); err != nil {
		t.Fatal(err)
	}
	doc := runRollupTest(t, root, "-script-edges", "-dependents", "npm-package:web")
	d := doc.Dependents
	if d == nil || d.Complete || !slices.Contains(d.Incomplete, compose.RollupCause{Code: "skipped-member", Path: "lost.js"}) {
		t.Errorf("missing importer %+v", d)
	}
}

func TestRollupScriptEdgesNestedBoundary(t *testing.T) {
	root := writeRollupTree(t, map[string]string{
		"package.json": `{"workspaces":["web"]}`, "web/package.json": `{"name":"web"}`,
		"web/index.js":                  "export const x = 1;",
		"web/example/package.json":      `{"name":"example"}`,
		"web/example/a.js":              `import "../index.js";`,
		"tool.js":                       `import "./web/example/a.js";`,
		"node_modules/ignored/index.js": `import "../../web/index.js";`,
	})
	doc := runRollupTest(t, root, "-script-edges", "-dependents", "npm-package:web")
	if d := doc.Dependents; d == nil || d.Complete || d.IncompleteUnits != 2 || !slices.Equal(d.Units, []string{"file:tool.js", "file:web/example/a.js"}) {
		t.Errorf("nested reverse %+v", d)
	}
}

func TestRollupScriptEdgesMixedTargets(t *testing.T) {
	root := writeRollupTree(t, map[string]string{
		"go.mod":                "module example.org/app\n",
		"a.go":                  "package app\nimport _ \"embed\"\n//go:embed web/a.js\nvar a string\n//go:embed web/package.json\nvar b string\n",
		"package.json":          `{"workspaces":["web","consumer"]}`,
		"web/package.json":      `{"name":"web"}`,
		"consumer/package.json": `{"name":"consumer"}`,
		"web/a.js":              "export const a=1;",
		"consumer/a.js":         `import "../web/a.js";`,
	})
	doc := runRollupTest(t, root, "-script-edges", "-trust-unmeasured", "go", "-dependents", "file:web/a.js")
	if !doc.ScriptEdges || len(rollupUnitByID(t, doc, "file:web/a.js").Members) != 0 || !slices.Equal(rollupUnitByID(t, doc, "npm-package:web").Members, []string{"web/a.js"}) {
		t.Fatal("embedded script must have one owner and a separate Go endpoint")
	}
	if d := doc.Dependents; d == nil || d.Complete || !slices.Contains(d.Units, "go-package:example.org/app") || !slices.Contains(d.Incomplete, compose.RollupCause{Code: "member-of-package", Path: "web/a.js"}) {
		t.Errorf("file reverse hides package importers %+v", d)
	}
	limited := runRollupTest(t, root, "-script-edges", "-trust-unmeasured", "go", "-max-files", "1", "-dependents", "file:web/package.json")
	if d := limited.Dependents; d == nil || d.Complete || d.IncompleteUnits != 2 {
		t.Errorf("skipped consumers hidden for shared config: %+v", d)
	}
	shared := compose.RollupDependents(doc, "file:web/package.json")
	for _, id := range []string{"go-package:example.org/app", "npm-package:consumer", "npm-package:web"} {
		if !slices.Contains(shared.Units, id) {
			t.Errorf("shared manifest misses %s in %+v", id, shared)
		}
	}
}

func TestRollupScriptEdgesScopedName(t *testing.T) {
	root := writeRollupTree(t, map[string]string{"a.js": `import "@example.test/pkg";`})
	const id = "ext:npm:@example.test/pkg"
	doc := runRollupTest(t, root, "-script-edges", "-dependents", id)
	u := rollupUnitByID(t, doc, id)
	if u.Key != "npm:@example.test/pkg" || doc.Dependents == nil || doc.Dependents.Of != id || !slices.Contains(doc.Edges, compose.RollupEdge{From: "file:a.js", To: id, Kind: "import", FileEdges: 1, Files: 1}) {
		t.Errorf("scoped id is not reusable: %+v", doc)
	}
}

func TestRollupScriptEdgesSchemaAndCache(t *testing.T) {
	cacheTestBuild(t)
	root := writeRollupTree(t, map[string]string{
		"package.json":     `{"workspaces":["web"]}`,
		"web/package.json": `{"name":"web"}`,
		"web/entry.js":     `import "./lib.js";`,
		"web/lib.js":       `import "node:fs";`,
	})
	args := []string{"rollup", "-script-edges", "-root", root, "-dependents", "ext:node:fs"}
	cold, stderr, code := runGraph(t, args...)
	if code != 0 {
		t.Fatalf("cold exit %d: %s", code, stderr)
	}
	if err := validator(t, "rollup")([]byte(cold)); err != nil {
		t.Fatal(err)
	}
	cache := t.TempDir()
	for range 2 {
		got, stderr, code := runGraph(t, append(args, "-result-cache", cache)...)
		if code != 0 || got != cold {
			t.Fatalf("cached result changed (exit %d): %s", code, stderr)
		}
	}
}
