package deps_test

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestGoTestCompanionsDoNotBlockAnOrdinaryPackage(t *testing.T) {
	repo := fstest.MapFS{
		"go.mod":          {Data: []byte("module example.org/control\ngo 1.26\n")},
		"app/app.go":      {Data: []byte("package app\nimport _ \"example.org/control/lib\"\n")},
		"app/app_test.go": {Data: []byte("package app\nimport _ \"fmt\"\n")},
		"lib/lib.go":      {Data: []byte("package lib\n")},
		"lib/lib_test.go": {Data: []byte("package lib_test\nimport _ \"net/http\"\n")},
	}
	reader, err := deps.New(deps.TrustUnmeasured("go"))
	if err != nil {
		t.Fatal(err)
	}
	files, err := reader.ReadFiles(t.Context(), repo, []deps.Input{
		{Path: "app/app.go", Dialect: "go"},
		{Path: "app/app_test.go", Dialect: "go"},
	})
	if err != nil || len(files) != 2 {
		t.Fatalf("Go sources failed: %+v, %v", files, err)
	}
	ordinary, test := files[0], files[1]
	if !ordinary.Complete || len(ordinary.Unknowns) != 0 || !slices.ContainsFunc(ordinary.Edges, func(edge deps.Edge) bool {
		return edge.Kind == deps.KindImport && edge.Resolution == deps.ResolvedDirectory && edge.To == "lib"
	}) {
		t.Fatalf("ordinary dependency binding was blocked: %+v", ordinary)
	}
	if slices.ContainsFunc(ordinary.Edges, func(edge deps.Edge) bool {
		return edge.Kind == deps.KindBuildInput && edge.To == "app/app_test.go"
	}) {
		t.Fatalf("ordinary package gained a test build input: %+v", ordinary.Edges)
	}
	if !test.Complete || len(test.Unknowns) != 0 || !slices.ContainsFunc(test.Edges, func(edge deps.Edge) bool {
		return edge.Kind == deps.KindBuildInput && edge.Resolution == deps.ResolvedFile && edge.To == "app/app.go"
	}) {
		t.Fatalf("same-package test lost its ordinary companion: %+v", test)
	}

	delete(repo, "lib/lib.go")
	files, err = reader.ReadFiles(t.Context(), repo, []deps.Input{{Path: "app/app.go", Dialect: "go"}})
	if err != nil || len(files) != 1 || files[0].Complete ||
		slices.ContainsFunc(files[0].Edges, func(edge deps.Edge) bool { return edge.Kind == deps.KindImport }) {
		t.Fatalf("test-only directory counted as importable: %+v, %v", files, err)
	}
}
