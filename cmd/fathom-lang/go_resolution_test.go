package main

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestGoRuntimeAndExistingExternalDependencyExport(t *testing.T) {
	const file = "src/app.go"
	from := dependencyUnit{Ecosystem: "repo", Name: file}
	runtime := deps.Edge{From: file, Kind: deps.KindImport, To: "go:net/http", Resolution: deps.ResolvedRuntime}
	external := deps.Edge{From: file, Kind: deps.KindImport, To: "go:example.org/library/package", Resolution: deps.ResolvedExternal}
	want := []dependencyPair{
		{From: from, To: dependencyUnit{Ecosystem: "go", Name: "example.org/library/package"}},
		{From: from, To: dependencyUnit{Ecosystem: "go", Name: "net/http"}},
	}
	got := declaredPairs([]deps.FileDeps{{Path: file, Edges: []deps.Edge{runtime, external, runtime}}})
	if !slices.Equal(got, want) {
		t.Fatalf("exports = %+v, want %+v", got, want)
	}
	checked, err := reversePathFilterEdges([]deps.FileDeps{{Path: file, Edges: []deps.Edge{runtime, external}}})
	if err != nil || len(checked) != 0 {
		t.Fatalf("toolchain and module targets entered the checkout closure: %+v, %v", checked, err)
	}
}

func TestExistingResolutionExportsEncoding(t *testing.T) {
	const app = "app.ts"
	exports := declaredPairs([]deps.FileDeps{{Path: app, Edges: []deps.Edge{
		{From: app, To: "file.ts", Resolution: deps.ResolvedFile},
		{From: app, To: "lib", Resolution: deps.ResolvedDirectory},
		{From: app, To: "npm:pkg", Resolution: deps.ResolvedExternal},
		{From: app, Resolution: deps.ResolvedUnknown},
	}}})
	got, err := json.Marshal(exports)
	const want = `[{"from":{"ecosystem":"repo","name":"app.ts"},"to":{"ecosystem":"npm","name":"pkg"}},{"from":{"ecosystem":"repo","name":"app.ts"},"to":{"ecosystem":"repo","name":"file.ts"}},{"from":{"ecosystem":"repo","name":"app.ts"},"to":{"ecosystem":"repo","name":"lib"}}]`
	if err != nil || string(got) != want {
		t.Fatalf("existing resolution exports changed: %s, %v", got, err)
	}
}
