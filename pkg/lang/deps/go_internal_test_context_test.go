package deps_test

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestGoSimpleInternalTestContext(t *testing.T) {
	repo := fstest.MapFS{
		"go.mod":              {Data: []byte("module example.org/control\ngo 1.26\n")},
		"app/app.go":          {Data: []byte("package app\n")},
		"app/other_test.go":   {Data: []byte("package app\n")},
		"app/subject_test.go": {Data: []byte("package app\nimport _ \"net/http\"\n")},
		"app/external_test.go": {
			Data: []byte("package app_test\n"),
		},
	}
	reader, err := deps.New(deps.TrustUnmeasured("go"))
	if err != nil {
		t.Fatal(err)
	}
	view := func(file string) deps.FileDeps {
		t.Helper()
		results, err := reader.ReadFiles(t.Context(), repo, []deps.Input{{Path: file, Dialect: "go"}})
		if err != nil || len(results) != 1 {
			t.Fatalf("read %s: %+v, %v", file, results, err)
		}
		return results[0]
	}
	record := view("app/subject_test.go")
	var paths []string
	for _, edge := range record.Edges {
		if edge.Kind == deps.KindBuildInput {
			paths = append(paths, edge.To)
		}
	}
	if !record.Complete || !slices.Equal(paths, []string{"app/app.go", "app/other_test.go"}) {
		t.Fatalf("internal test dependencies = %+v", record)
	}
	if external := view("app/external_test.go"); !external.Complete || !slices.ContainsFunc(external.Edges, func(e deps.Edge) bool {
		return e.Kind == deps.KindImport && e.To == "app" && e.Implied
	}) {
		t.Fatalf("external test lost its package: %+v", external)
	}
	repo["app/tag_linux_test.go"] = &fstest.MapFile{Data: []byte("package app\n")}
	if tagged := view("app/tag_linux_test.go"); tagged.Complete {
		t.Fatalf("platform-dependent test variant was claimed: %+v", tagged)
	}
	repo["app/tag_linux.gen_test.go"] = &fstest.MapFile{Data: []byte("package app\n")}
	if tagged := view("app/tag_linux.gen_test.go"); tagged.Complete {
		t.Fatalf("dotted platform-dependent test variant was claimed: %+v", tagged)
	}
}
