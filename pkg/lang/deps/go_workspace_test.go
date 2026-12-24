package deps

import (
	"slices"
	"strings"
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

func TestGoWorkspaceResolvesOutsideImports(t *testing.T) {
	const source = "package app\nimport (\n _ \"fmt\"\n _ \"golang.org/x/mod/semver\"\n)\n"
	const sum = "golang.org/x/mod v0.20.0 h1:47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=\n"
	const newer = "golang.org/x/mod v0.21.0 h1:47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=\n"
	const newerMod = "golang.org/x/mod v0.21.0/go.mod h1:47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=\n"
	const olderMod = "golang.org/x/mod v0.19.0/go.mod h1:47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=\n"
	const require = "require golang.org/x/mod v0.20.0\n"
	const semverTarget = "go:golang.org/x/mod+golang.org/x/mod/semver"
	for _, tc := range []struct {
		name, appMod, libMod, appSum, libSum, workSum string
		target, version                               string
	}{
		{name: "own requirement", appMod: require, appSum: sum, target: semverTarget, version: "v0.20.0"},
		{name: "sibling requirement", libMod: require, libSum: sum, target: semverTarget, version: "v0.20.0"},
		{name: "highest requirement", appMod: require, appSum: sum,
			libMod: "require golang.org/x/mod v0.21.0\n", libSum: newer, target: semverTarget, version: "v0.21.0"},
		{name: "workspace sum", appMod: require, workSum: sum, target: semverTarget, version: "v0.20.0"},
		{name: "two covering modules", appMod: require + "require golang.org/x/mod/semver v0.1.0\n",
			appSum: sum + "golang.org/x/mod/semver v0.1.0 h1:47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=\n",
			target: "go:golang.org/x/mod/semver"},
		{name: "no requirement"},
		{name: "no pin", appMod: require},
		{name: "newer source downloaded", appMod: require, appSum: sum, workSum: newer},
		{name: "graph read a newer version", appMod: require, appSum: sum, libSum: newerMod},
		{name: "graph read a newer version in the workspace sum", appMod: require, appSum: sum, workSum: newerMod},
		{name: "graph read an older version", appMod: require, appSum: sum, workSum: olderMod,
			target: semverTarget, version: "v0.20.0"},
		{name: "malformed workspace sum", appMod: require, appSum: sum, workSum: "golang.org/x/mod v0.21.0\n"},
		{name: "malformed sibling sum", appMod: require, appSum: sum, libSum: "broken\n"},
		{name: "over-limit workspace sum", appMod: require, appSum: sum, workSum: strings.Repeat("\n", maxReadBytes+1)},
		{name: "over-limit sibling sum", appMod: require, appSum: sum, libSum: strings.Repeat("\n", maxReadBytes+1)},
		{name: "replaced by sibling", appMod: require, appSum: sum,
			libMod: "replace golang.org/x/mod => example.org/fork v1.0.0\n"},
		{name: "excluded by sibling", appMod: require, appSum: sum, libMod: "exclude golang.org/x/mod v0.19.0\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := fstest.MapFS{
				"go.work":     {Data: []byte("go 1.26\nuse (\n ./app\n ./lib\n)\n")},
				"go.work.sum": {Data: []byte(tc.workSum)},
				"app/go.mod":  {Data: []byte("module example.org/app\ngo 1.26\n" + tc.appMod)},
				"app/go.sum":  {Data: []byte(tc.appSum)},
				"app/app.go":  {Data: []byte(source)},
				"lib/go.mod":  {Data: []byte("module example.org/lib\ngo 1.26\n" + tc.libMod)},
				"lib/go.sum":  {Data: []byte(tc.libSum)},
			}
			got := readWorkspaceFile(t, repo, "app/app.go")
			assertImport(t, got, "fmt", "go:fmt", "")
			assertImport(t, got, "golang.org/x/mod/semver", tc.target, tc.version)
		})
	}

	t.Run("workspace module overlapped by a requirement", func(t *testing.T) {
		const src = "package app\nimport (\n _ \"example.org/lib/pkg\"\n _ \"example.org/lib/extra\"\n)\n"
		repo := fstest.MapFS{
			"go.work": {Data: []byte("go 1.26\nuse (\n ./app\n ./lib\n)\n")},
			"app/go.mod": {Data: []byte("module example.org/app\ngo 1.26\nrequire (\n example.org/lib/pkg v1.0.0\n" +
				" example.org/lib/extra v1.0.0\n)\n")},
			"app/go.sum":   {Data: []byte("example.org/lib/extra v1.0.0 h1:47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=\n")},
			"app/app.go":   {Data: []byte(src)},
			"lib/go.mod":   {Data: []byte("module example.org/lib\ngo 1.26\n")},
			"lib/pkg/v.go": {Data: []byte("package pkg\n")},
		}
		got := readWorkspaceFile(t, repo, "app/app.go")
		// Both could supply pkg. Only the requirement can supply extra.
		assertImport(t, got, "example.org/lib/pkg", "", "")
		assertImport(t, got, "example.org/lib/extra", "go:example.org/lib/extra+example.org/lib/extra", "v1.0.0")
	})
}

func TestGoWorkspaceBindsOwnModuleAsWithoutIt(t *testing.T) {
	repo := fstest.MapFS{
		"go.work":             {Data: []byte("go 1.26\nuse ./app\n")},
		"app/go.mod":          {Data: []byte("module example.org/app\ngo 1.26\n")},
		"app/main.go":         {Data: []byte("package main\nimport _ \"example.org/app/pkg\"\n")},
		"app/pkg/value.go":    {Data: []byte("package pkg\n")},
		"app/pkg/value_js.go": {Data: []byte("package pkg\n")},
	}
	got := readWorkspaceFile(t, repo, "app/main.go")
	assertImport(t, got, "example.org/app/pkg", "app/pkg", "")
}

func readWorkspaceFile(t *testing.T, repo fstest.MapFS, name string) FileDeps {
	t.Helper()
	reader, err := New(TrustUnmeasured("go"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := reader.ReadFile(t.Context(), repo, Input{Path: name, Dialect: "go"}, repo[name].Data)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// assertImport wants one definite edge to target, or one unknown when target is empty.
func assertImport(t *testing.T, got FileDeps, raw, target, version string) {
	t.Helper()
	edge := slices.IndexFunc(got.Edges, func(e Edge) bool { return e.Kind == KindImport && e.Raw == raw })
	// An external edge without a version also says that it is unpinned.
	unknown := slices.ContainsFunc(got.Unknowns, func(u Unknown) bool {
		return u.Raw == raw && u.Code != UnknownExternalUnpinned
	})
	switch {
	case target == "" && (edge >= 0 || !unknown):
		t.Fatalf("%s should be unknown: %+v", raw, got.Edges)
	case target != "" && (edge < 0 || unknown || got.Edges[edge].To != target || got.Edges[edge].Version != version):
		t.Fatalf("%s should read %s %s: %+v %+v", raw, target, version, got.Edges, got.Unknowns)
	}
}
