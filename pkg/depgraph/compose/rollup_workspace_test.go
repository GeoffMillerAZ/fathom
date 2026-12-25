package compose

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestRollupWorkspaceUnits(t *testing.T) {
	npm := map[string]string{
		"package.json":                      `{"name":"root","workspaces":["packages/*","tools/**","!packages/skip"]}`,
		"packages/a/package.json":           `{"name":"@s/a","dependencies":{"@s/b":"*","left":"1"},"devDependencies":{"@s/b":"*"},"peerDependencies":{"c":"*"}}`,
		"packages/b/package.json":           `{"name":"@s/b","optionalDependencies":{"c":"*","@s/b":"*"}}`,
		"packages/skip/package.json":        `{"name":"skipped"}`,
		"packages/nameless/package.json":    `{}`,
		"packages/bad/package.json":         `{`,
		"packages/d1/package.json":          `{"name":"dup","dependencies":{"c":"*"}}`,
		"packages/d2/package.json":          `{"name":"dup"}`,
		"packages/e/package.json":           `{"name":"e","dependencies":{"dup":"*"}}`,
		"packages/e/node_modules/x/y.json":  `{}`,
		"tools/deep/c/package.json":         `{"name":"c"}`,
		"tools/node_modules/n/package.json": `{"name":"n"}`,
	}
	pnpm := map[string]string{
		"package.json":           `{"name":"root","workspaces":["ignored/*"]}`,
		"pnpm-workspace.yaml":    "packages:\n  - 'pkg/*'\n  - docs\n  - '!pkg/no'\n",
		"pkg/a/package.json":     `{"name":"a","dependencies":{"b":"workspace:*"}}`,
		"pkg/b/package.json":     `{"name":"b"}`,
		"pkg/no/package.json":    `{"name":"no"}`,
		"docs/package.json":      `{"name":"docs","devDependencies":{"a":"*"}}`,
		"ignored/z/package.json": `{"name":"z"}`,
	}
	for _, tc := range []struct {
		name  string
		tree  map[string]string
		units []string
		edges []string
		skips []string
		of    string
		deps  []string
	}{
		{"npm", npm,
			[]string{"npm-package:@s/a", "npm-package:@s/b", "npm-package:c", "npm-package:e"},
			[]string{"@s/a>@s/b", "@s/a>c", "@s/b>c"},
			[]string{"packages/bad/package.json bad-json", "packages/d1/package.json duplicate-name", "packages/d2/package.json duplicate-name", "packages/nameless/package.json no-name"},
			"npm-package:c", []string{"npm-package:@s/a", "npm-package:@s/b"}},
		{"pnpm", pnpm,
			[]string{"npm-package:a", "npm-package:b", "npm-package:docs"},
			[]string{"a>b", "docs>a"}, nil,
			"npm-package:b", []string{"npm-package:a", "npm-package:docs"}},
		{"bad-workspace-file", map[string]string{"pnpm-workspace.yaml": "packages: [", "package.json": `{"workspaces":["p/*"]}`, "p/a/package.json": `{"name":"a"}`},
			nil, nil, []string{"pnpm-workspace.yaml bad-yaml"}, "", nil},
		{"no-workspace", map[string]string{"package.json": `{"name":"solo"}`}, nil, nil, nil, "", nil},
	} {
		root := writeRollupTree(t, tc.tree)
		var args []string
		if tc.of != "" {
			args = []string{"-dependents", tc.of}
		}
		doc := runRollupTest(t, root, args...)
		var edges, skips []string
		for _, e := range doc.Edges {
			if e.Kind != "declared" {
				t.Errorf("%s: edge kind %+v", tc.name, e)
			}
			edges = append(edges, e.From[len("npm-package:"):]+">"+e.To[len("npm-package:"):])
		}
		for _, s := range doc.Skipped {
			skips = append(skips, s.Path+" "+s.Reason)
		}
		if !slices.Equal(rollupIDs(doc), tc.units) || !slices.Equal(edges, tc.edges) || !slices.Equal(skips, tc.skips) {
			t.Errorf("%s: units %v edges %v skips %v", tc.name, rollupIDs(doc), edges, skips)
		}
		for _, u := range doc.Units {
			if u.Complete || !rollupHasCause(u, "imports-not-read") {
				t.Errorf("%s: unit %+v", tc.name, u)
			}
		}
		if tc.of != "" {
			d := doc.Dependents
			if d == nil || !slices.Equal(d.Units, tc.deps) || d.Complete || !slices.Equal(d.Incomplete, []RollupCause{{Code: "imports-not-read"}}) {
				t.Errorf("%s: dependents %+v", tc.name, d)
			}
		}
		first, _ := json.Marshal(doc)
		again, _ := json.Marshal(runRollupTest(t, root, args...))
		if string(first) != string(again) {
			t.Errorf("%s: not byte-equal on rerun", tc.name)
		}
	}

	// A workspace beside Go code leaves the Go answer as it was.
	doc := runRollupTest(t, writeRollupTree(t, map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.24\n", "b/b.go": "package b\n",
		"package.json": `{"workspaces":{"packages":["p"]}}`, "p/package.json": `{"name":"a"}`,
	}), "-dependents", "go-package:example.com/m/b")
	if !doc.Dependents.Complete || doc.Dependents.Incomplete != nil {
		t.Errorf("mixed tree %+v", doc.Dependents)
	}
}
