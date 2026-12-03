package deps_test

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestGoImportIgnoresTargetTestFiles(t *testing.T) {
	const targetImport = "example.org/control/lib"
	view := fstest.MapFS{
		"go.mod":          {Data: []byte("module example.org/control\n\ngo 1.26\n")},
		"app/app.go":      {Data: []byte("package app\nimport _ \"" + targetImport + "\"\n")},
		"app/app_test.go": {Data: []byte("package app\nimport _ \"" + targetImport + "\"\n")},
		"lib/lib.go":      {Data: []byte("package lib\n")},
	}
	reader, err := deps.New(deps.TrustUnmeasured("go"))
	if err != nil {
		t.Fatal(err)
	}
	readImporters := func() []deps.FileDeps {
		t.Helper()
		results, err := reader.ReadFiles(t.Context(), view, []deps.Input{
			{Path: "app/app.go", Dialect: "go"},
			{Path: "app/app_test.go", Dialect: "go"},
		})
		if err != nil || len(results) != 2 {
			t.Fatalf("read importers: %v, %+v", err, results)
		}
		return results
	}
	before := readImporters()
	for _, result := range before {
		if !slices.ContainsFunc(result.Edges, func(edge deps.Edge) bool {
			return edge.Kind == deps.KindImport && edge.Raw == targetImport &&
				edge.To == "lib" && edge.Resolution == deps.ResolvedDirectory
		}) {
			t.Fatalf("fixture lacks a resolved package import: %+v", result)
		}
	}
	view["lib/lib_test.go"] = &fstest.MapFile{Data: []byte("package lib\nimport _ \"fmt\"\n")}
	view["lib/lib_external_test.go"] = &fstest.MapFile{Data: []byte("package lib_test\nimport _ \"net/http\"\n")}
	view["lib/tagged_test.go"] = &fstest.MapFile{Data: []byte("//go:build target_fixture\n\npackage lib\n")}
	view["lib/host_linux_test.go"] = &fstest.MapFile{Data: []byte("package lib\n")}
	view["lib/broken_test.go"] = &fstest.MapFile{Data: []byte("package lib\nfunc broken(\n")}

	beforeJSON, err := json.Marshal(before)
	if err != nil {
		t.Fatal(err)
	}
	after := readImporters()
	afterJSON, err := json.Marshal(after)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(beforeJSON, afterJSON) {
		t.Fatalf("target test files changed dependency output:\nbefore: %s\nafter:  %s", beforeJSON, afterJSON)
	}
	for _, result := range after {
		if !result.Complete || len(result.Unknowns) != 0 {
			t.Fatalf("target test overlay did not leave a complete importer: %+v", result)
		}
	}
}
