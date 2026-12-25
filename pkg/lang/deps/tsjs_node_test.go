package deps_test

import (
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// testdata/tsjs/node_builtins.txt holds "specifier isBuiltin(specifier)" as
// Node 24.21.0 answered: every public name of builtinModules in both
// spellings, then 20 near-miss bare names. The bare spelling of a prefix-only
// module is not built in either, so 24 bare names answer false.
func TestNodeRuntimeArcs(t *testing.T) {
	data, err := os.ReadFile("testdata/tsjs/node_builtins.txt")
	if err != nil {
		t.Fatal(err)
	}
	near := 0
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		spec, answer, _ := strings.Cut(line, " ")
		builtin := answer == "true"
		if !builtin && !strings.HasPrefix(spec, "node:") {
			near++
		}
		for _, file := range []string{"main.js", "main.ts"} {
			dialect := map[string]string{"main.js": "javascript", "main.ts": "typescript"}[file]
			got := readTSJSFixture(t, fstest.MapFS{}, file, "", "import '"+spec+"';", deps.TrustUnmeasured(dialect))
			var runtime []string
			for _, edge := range got.Edges {
				if edge.Resolution == deps.ResolvedRuntime {
					runtime = append(runtime, edge.To)
				}
			}
			// A node: name can never name a tree file, so each is a runtime
			// arc even when this Node version does not have it.
			var want []string
			if strings.HasPrefix(spec, "node:") {
				want = []string{spec}
			} else if builtin {
				want = []string{"node:" + spec}
			}
			unpinned := slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool { return u.Code == deps.UnknownExternalUnpinned })
			if !slices.Equal(runtime, want) || unpinned != (want == nil) || got.Complete != (want != nil) {
				t.Errorf("%s in %s: %+v", spec, file, got)
			}
		}
	}
	if near != 24 {
		t.Fatalf("near-miss names: %d", near)
	}

	t.Run("bundler keeps a bare name", func(t *testing.T) {
		repo := fstest.MapFS{"tsconfig.json": {Data: []byte(`{"compilerOptions":{"moduleResolution":"bundler"}}`)}}
		got := readTSJSFixture(t, repo, "main.ts", "", "import 'fs';", deps.TrustUnmeasured("typescript"))
		if got.Complete || !slices.Equal(tsjsTargets(got, deps.KindImport), []string{"npm:fs"}) {
			t.Fatalf("bundler bare name: %+v", got)
		}
	})

	for _, config := range []string{"tsconfig.json", "jsconfig.json"} {
		for _, tc := range []struct {
			types    string
			complete bool
		}{
			{`[]`, true},
			{`null`, true},
			{`["node"]`, true},
			{`["node","@scope/pkg","vite/client"]`, true},
			{`["./types"]`, false},
			{`["node","../types"]`, false},
			{`["/types"]`, false},
			{`["a\\b"]`, false},
			{`[""]`, false},
			{`[1]`, false},
			{`[null]`, false},
			{`"node"`, false},
		} {
			file := "main.ts"
			if config == "jsconfig.json" {
				file = "main.js"
			}
			repo := fstest.MapFS{
				config:      {Data: []byte(`{"compilerOptions":{"module":"commonjs","types":` + tc.types + `}}`)},
				"target.ts": {},
				"target.js": {},
			}
			got := readTSJSFixture(t, repo, file, "", "require('./target');", deps.TrustUnmeasured("typescript"), deps.TrustUnmeasured("javascript"))
			if got.Complete != tc.complete {
				t.Errorf("%s types %s: %+v", config, tc.types, got)
			}
		}
	}
}
