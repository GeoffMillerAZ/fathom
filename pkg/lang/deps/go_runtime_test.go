package deps_test

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestGoToolchainImportResolution(t *testing.T) {
	for _, fixture := range []struct {
		name, manifest, operand string
		target, version         string
		extra                   fstest.MapFS
		want                    deps.Resolution
		unknown                 deps.UnknownCode
	}{
		{name: "runtime", manifest: goDirectiveModule, operand: "net/http", want: deps.ResolvedRuntime},
		{name: "unrecognized toolchain package", manifest: goDirectiveModule, operand: "net/htpp", unknown: deps.UnknownUnresolvedAlias},
		{name: "toolchain internal package", manifest: goDirectiveModule, operand: "internal/abi", unknown: deps.UnknownUnresolvedAlias},
		{name: "platform-specific toolchain package", manifest: goDirectiveModule, operand: "syscall/js", unknown: deps.UnknownUnresolvedAlias},
		{name: "experiment-dependent toolchain package", manifest: goDirectiveModule, operand: "encoding/json/v2", unknown: deps.UnknownUnresolvedAlias},
		{name: "JSON package across experiment settings", manifest: goDirectiveModule, operand: "encoding/json", want: deps.ResolvedRuntime},
		{name: "local module with no dot", manifest: "module local\n", operand: "local/lib", unknown: deps.UnknownUnresolvedAlias},
		{name: "dotted first element", manifest: goDirectiveModule, operand: "other.example/lib", want: deps.ResolvedExternal, unknown: deps.UnknownExternalUnpinned},
		{name: "archive checksum", manifest: goDirectiveModule + "go 1.26\nrequire lib.test/m v1.0.0\n", operand: "lib.test/m/p",
			extra: fstest.MapFS{"go.sum": {Data: []byte("lib.test/m v1.0.0 h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\n")}},
			want:  deps.ResolvedExternal, target: "go:lib.test/m+lib.test/m/p", version: "v1.0.0"},
		{name: "unrelated requirement component", manifest: goDirectiveModule + "go 1.26\nrequire net/htt v1.0.0\n", operand: "net/http", want: deps.ResolvedRuntime},
		{name: "local root with no dot", manifest: "module local\n", operand: "local", extra: fstest.MapFS{"local.go": {Data: []byte("package local\n")}}, unknown: deps.UnknownUnresolvedAlias},
		{name: "floor above oracle", manifest: goDirectiveModule + "go 1.28\n", operand: "net/http", unknown: deps.UnknownUnresolvedAlias},
		{name: "required prefix", manifest: goDirectiveModule + "require net v1.0.0\n", operand: "net/http", want: deps.ResolvedExternal, unknown: deps.UnknownExternalUnpinned},
		{name: "unrelated replacement", manifest: goDirectiveModule + "replace other.example/lib => ./replacement\n", operand: "net/http", want: deps.ResolvedRuntime},
		{name: "replacement prefix", manifest: goDirectiveModule + "replace net => ./replacement\n", operand: "net/http", unknown: deps.UnknownUnresolvedAlias},
		{name: "workspace", manifest: goDirectiveModule, operand: "net/http", extra: fstest.MapFS{"go.work": {Data: []byte("go 1.26\nuse .\n")}}, unknown: deps.UnknownUnresolvedAlias},
		{name: "vendor", manifest: goDirectiveModule, operand: "net/http", extra: fstest.MapFS{"vendor/modules.txt": {}}, unknown: deps.UnknownUnresolvedAlias},
		{name: "unknown directive", manifest: goDirectiveModule + "future net\n", operand: "net/http", unknown: deps.UnknownUnresolvedAlias},
		{name: "malformed module", manifest: "module\n", operand: "net/http", unknown: deps.UnknownUnresolvedAlias},
		{name: "cgo", manifest: goDirectiveModule, operand: "C", unknown: deps.UnknownUnsupportedConstruct},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			got := readGoDirective(t, fixture.manifest, fixture.operand, fixture.extra)
			index := slices.IndexFunc(got.Edges, func(edge deps.Edge) bool {
				return edge.Kind == deps.KindImport && edge.Raw == fixture.operand
			})
			if fixture.want == "" && index != -1 {
				t.Fatalf("want no import edge, got %+v", got.Edges[index])
			}
			if fixture.want != "" && (index < 0 || got.Edges[index].Resolution != fixture.want || got.Edges[index].Version != fixture.version) {
				t.Fatalf("want a %s edge with version %q, got %+v", fixture.want, fixture.version, got.Edges)
			}
			if fixture.target != "" && got.Edges[index].To != fixture.target {
				t.Fatalf("want pinned target %q, got %+v", fixture.target, got.Edges[index])
			}
			if fixture.want == deps.ResolvedRuntime && got.Edges[index].To != "go:"+fixture.operand {
				t.Fatalf("incorrect runtime package target: %+v", got.Edges[index])
			}
			if fixture.unknown != "" {
				assertGoDirectiveUnknown(t, got, fixture.unknown, fixture.operand)
			} else if !got.Complete {
				t.Fatalf("want complete import evidence, got %+v", got.Unknowns)
			}
		})
	}
}

func TestGoToolchainImportNeedsModuleContext(t *testing.T) {
	repo := fstest.MapFS{"app.go": {Data: []byte("package app\nimport _ \"net/http\"\n")}}
	reader, err := deps.New(deps.TrustUnmeasured("go"))
	if err != nil {
		t.Fatal(err)
	}
	files, err := reader.ReadFiles(t.Context(), repo, []deps.Input{{Path: "app.go", Dialect: "go"}})
	if err != nil || len(files) != 1 {
		t.Fatalf("module context refusal unavailable: %v %+v", err, files)
	}
	assertGoDirectiveUnknown(t, files[0], deps.UnknownMissingConfig, "")
	if slices.ContainsFunc(files[0].Edges, func(edge deps.Edge) bool { return edge.Kind == deps.KindImport }) {
		t.Fatalf("import identity claimed without config: %+v", files[0].Edges)
	}
}

func TestGoRuntimeDeclarationRequiresPackageIdentityAndEmptyVersion(t *testing.T) {
	edge := deps.Edge{From: "app.go", Kind: deps.KindImport, Raw: "net/http", To: "go:net/http", Resolution: deps.ResolvedRuntime}
	r, err := deps.New(deps.TrustUnmeasured("go"), deps.WithDeclaredEdges(edge))
	if err != nil {
		t.Fatalf("valid runtime declaration: %v", err)
	}
	repo := fstest.MapFS{
		"go.mod": {Data: []byte(goDirectiveModule)},
		"app.go": {Data: []byte("package app\n")},
	}
	got, err := r.ReadFiles(t.Context(), repo, []deps.Input{{Path: "app.go", Dialect: "go"}})
	edge.Provenance = deps.ProvenanceDeclared
	if err != nil || len(got) != 1 || !got[0].Complete || !slices.Contains(got[0].Edges, edge) {
		t.Fatalf("runtime declaration not preserved: %v %+v", err, got)
	}

	versioned := edge
	versioned.Version = "go1.27.4"
	unsafe := edge
	unsafe.To = "go:mod/p"
	for _, invalid := range []deps.Edge{versioned, unsafe} {
		if _, err := deps.New(deps.WithDeclaredEdges(invalid)); err == nil {
			t.Errorf("invalid runtime declaration accepted: %+v", invalid)
		}
	}
}
