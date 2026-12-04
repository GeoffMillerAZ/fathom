package deps

import (
	"slices"
	"testing"
	"testing/fstest"
)

func TestGoWorkspaceUseBindsSiblingModule(t *testing.T) {
	const source = "package app\nimport (\n _ \"example.org/lib/pkg\"\n _ \"missing.example/pkg\"\n)\n"
	repo := fstest.MapFS{
		"go.work":          {Data: []byte("go 1.26\ntoolchain go1.27.4\nuse (\n ./app\n ./lib\n)\n")},
		"go.work.sum":      {Data: []byte{}},
		"app/go.mod":       {Data: []byte("module example.org/app\ngo 1.26\n")},
		"app/app.go":       {Data: []byte(source)},
		"lib/go.mod":       {Data: []byte("module example.org/lib\ngo 1.26\n")},
		"lib/pkg/value.go": {Data: []byte("package pkg\n")},
	}
	reader, err := New(TrustUnmeasured("go"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := reader.ReadFile(t.Context(), repo, Input{Path: "app/app.go", Dialect: "go"}, []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(got.Edges, func(e Edge) bool {
		return e.Kind == KindImport && e.Raw == "example.org/lib/pkg" && e.To == "lib/pkg" &&
			e.Resolution == ResolvedDirectory && e.Provenance == ProvenanceBuiltin && e.Line == 3
	}) {
		t.Fatalf("workspace import lacks builtin directory edge: %+v", got.Edges)
	}
	for _, name := range []string{"go.work", "go.work.sum", "lib/go.mod"} {
		if !slices.ContainsFunc(got.Edges, func(e Edge) bool {
			return e.Kind == KindConfigRef && e.To == name && e.Resolution == ResolvedFile && e.Provenance == ProvenanceBuiltin
		}) {
			t.Fatalf("workspace config reference %q missing: %+v", name, got.Edges)
		}
	}
	if !slices.ContainsFunc(got.Unknowns, func(u Unknown) bool {
		return u.Raw == "missing.example/pkg" && u.Code == UnknownUnresolvedAlias
	}) {
		t.Fatalf("unrelated import lost its unknown: %+v", got.Unknowns)
	}
	if slices.ContainsFunc(got.Unknowns, func(u Unknown) bool {
		return u.Raw == "go.work" && u.Code == UnknownUnsupportedConstruct
	}) {
		t.Fatalf("accepted workspace still refused: %+v", got.Unknowns)
	}
}

func TestGoWorkspaceRefusesIncompleteModel(t *testing.T) {
	const source = "package app\nimport _ \"example.org/lib/pkg\"\n"
	const valid = "go 1.26\nuse (\n ./app\n ./lib\n)\n"
	for _, tc := range []struct {
		name, work, appMod, libMod string
		extra                      fstest.MapFS
	}{
		{name: "malformed workspace", work: "use (", libMod: "module example.org/lib\ngo 1.26\n"},
		{name: "workspace replacement", work: valid + "replace example.org/lib => ./lib\n", libMod: "module example.org/lib\ngo 1.26\n"},
		{name: "outside use", work: valid + "use ../outside\n", libMod: "module example.org/lib\ngo 1.26\n"},
		{name: "source outside use set", work: "go 1.26\nuse ./lib\n", libMod: "module example.org/lib\ngo 1.26\n"},
		{name: "missing module file", work: valid},
		{name: "malformed module file", work: valid, libMod: "module\n"},
		{name: "workspace below used module", work: "go 1.21\nuse (\n ./app\n ./lib\n)\n", libMod: "module example.org/lib\ngo 1.26\n"},
		{name: "duplicate module identity", work: valid, libMod: "module example.org/app\ngo 1.26\n"},
		{name: "reserved module identity", work: valid + "use ./reserved\n", libMod: "module example.org/lib\ngo 1.26\n",
			extra: fstest.MapFS{"reserved/go.mod": {Data: []byte("module go\ngo 1.26\n")}}},
		{name: "workspace vendor", work: valid, libMod: "module example.org/lib\ngo 1.26\n", extra: fstest.MapFS{"vendor/modules.txt": {Data: []byte{}}}},
		{name: "conflicting module replacements", work: valid,
			appMod: "module example.org/app\ngo 1.26\nreplace example.org/other => ../one\n",
			libMod: "module example.org/lib\ngo 1.26\nreplace example.org/other => ../two\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			appMod := tc.appMod
			if appMod == "" {
				appMod = "module example.org/app\ngo 1.26\n"
			}
			repo := fstest.MapFS{
				"go.work":          {Data: []byte(tc.work)},
				"app/go.mod":       {Data: []byte(appMod)},
				"app/app.go":       {Data: []byte(source)},
				"lib/pkg/value.go": {Data: []byte("package pkg\n")},
			}
			for name, file := range tc.extra {
				repo[name] = file
			}
			if tc.libMod != "" {
				repo["lib/go.mod"] = &fstest.MapFile{Data: []byte(tc.libMod)}
			}
			reader, err := New(TrustUnmeasured("go"))
			if err != nil {
				t.Fatal(err)
			}
			got, err := reader.ReadFile(t.Context(), repo, Input{Path: "app/app.go", Dialect: "go"}, []byte(source))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.ContainsFunc(got.Unknowns, func(u Unknown) bool {
				return u.Code == UnknownUnsupportedConstruct && u.Raw == "go.work"
			}) || slices.ContainsFunc(got.Edges, func(e Edge) bool {
				return e.Kind == KindImport && e.To == "lib/pkg" && e.Resolution == ResolvedDirectory
			}) {
				t.Fatalf("refused workspace bound an import: %+v", got)
			}
		})
	}
}

func TestGoWorkspaceRefusesDocumentationOnlyTarget(t *testing.T) {
	const source = "package app\nimport _ \"example.org/lib/pkg\"\n"
	repo := god5Fixture("go 1.26\nuse (\n ./app\n ./lib\n)\n", source)
	repo["lib/pkg/value.go"].Data = []byte("package documentation\n")
	reader, err := New(TrustUnmeasured("go"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := reader.ReadFile(t.Context(), repo, Input{Path: "app/app.go", Dialect: "go"}, []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	if hasEdge(got, KindImport, ResolvedDirectory, "lib/pkg") || !hasUnknown(got, UnknownUnresolvedAlias) {
		t.Fatalf("documentation-only package supplied a workspace import: %+v", got)
	}
}
