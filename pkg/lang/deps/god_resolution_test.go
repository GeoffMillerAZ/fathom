package deps

import (
	"encoding/json"
	"errors"
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"
)

func TestExistingResolutionEncoding(t *testing.T) {
	result := newResult("app.ts", "typescript")
	for _, edge := range []Edge{
		{Kind: KindImport, Raw: "./file", To: "file.ts", Resolution: ResolvedFile, Line: 1, Provenance: ProvenanceExtension},
		{Kind: KindImport, Raw: "./lib", To: "lib", Resolution: ResolvedDirectory, Line: 2, Provenance: ProvenanceExtension},
		{Kind: KindImport, Raw: "pkg", To: "npm:pkg", Resolution: ResolvedExternal, Version: "1.2.3", Line: 3, Provenance: ProvenanceExtension},
		{Kind: KindImport, Resolution: ResolvedUnknown, Line: 4, Provenance: ProvenanceExtension},
	} {
		result.addEdge(edge)
	}
	got, err := json.Marshal(result.Edges)
	const want = `[{"from":"app.ts","kind":"import","raw":"***","to":"file.ts","resolution":"file","version":"","line":1,"provenance":"extension"},{"from":"app.ts","kind":"import","raw":"***","to":"lib","resolution":"directory","version":"","line":2,"provenance":"extension"},{"from":"app.ts","kind":"import","raw":"pkg","to":"npm:pkg","resolution":"external","version":"1.2.3","line":3,"provenance":"extension","package_url":"pkg:npm/pkg@1.2.3"},{"from":"app.ts","kind":"import","raw":"","to":"","resolution":"unknown","version":"","line":4,"provenance":"extension"}]`
	if err != nil || string(got) != want || len(result.Unknowns) != 0 {
		t.Fatalf("existing resolution encoding changed: %s, unknowns=%+v, err=%v", got, result.Unknowns, err)
	}
}

func TestRuntimeEdgesRequireGoFileContext(t *testing.T) {
	const file = "app.py"
	edge := Edge{From: file, Kind: KindImport, To: "go:fmt", Resolution: ResolvedRuntime}
	for _, tc := range []struct {
		name string
		opt  Option
	}{
		{"declared", WithDeclaredEdges(edge)},
		{"resolver", WithResolver("python", resolverFunc(func(fs.FS, string, string) ([]Edge, *Unknown) {
			return []Edge{edge}, nil
		}))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := New(TrustUnmeasured("python"), tc.opt)
			if err != nil {
				t.Fatal(err)
			}
			got, err := r.ReadFile(t.Context(), fstest.MapFS{}, Input{Path: file}, []byte("import os\n"))
			if err != nil || got.Complete || !hasUnknown(got, UnknownUnsupportedConstruct) ||
				slices.ContainsFunc(got.Edges, func(e Edge) bool { return e.Resolution == ResolvedRuntime }) {
				t.Fatalf("non-Go runtime edge was accepted: %+v, %v", got, err)
			}
		})
	}
}

func TestGoRuntimeEdgesRequireGoTarget(t *testing.T) {
	const file = "app.go"
	repo := fstest.MapFS{"go.mod": {Data: []byte("module example.org/control\n")}}
	for _, target := range []string{"python:os", "go:@scope/pkg", "go:mod/p", "go:other.example/lib", "go:encoding/json/v2", "go:fmt:42/pkg", "go:fmt/p.", "go:fmt/CoM1.txt", "go:fmt/p~1.txt"} {
		t.Run(target, func(t *testing.T) {
			edge := Edge{From: file, Kind: KindImport, To: target, Resolution: ResolvedRuntime}
			if _, err := New(WithDeclaredEdges(edge)); !errors.Is(err, ErrInput) {
				t.Errorf("invalid runtime declaration was accepted: %v", err)
			}
			r, err := New(TrustUnmeasured("go"), WithResolver("go", resolverFunc(func(fs.FS, string, string) ([]Edge, *Unknown) {
				return []Edge{edge}, nil
			})))
			if err != nil {
				t.Fatal(err)
			}
			got, err := r.ReadFile(t.Context(), repo, Input{Path: file}, []byte("package app\nimport _ \"fmt\"\n"))
			if err != nil || got.Complete || !hasUnknown(got, UnknownUnsupportedConstruct) ||
				slices.ContainsFunc(got.Edges, func(e Edge) bool { return e.Resolution == ResolvedRuntime }) {
				t.Fatalf("invalid runtime resolver edge was accepted: %+v, %v", got, err)
			}
		})
	}
}

func TestGoResolverRequiresAdmittedIdentity(t *testing.T) {
	const file = "app.go"
	repo := fstest.MapFS{"go.mod": {Data: []byte("module example.org/control\n")}}
	for _, tc := range []struct {
		name string
		edge Edge
		gap  UnknownCode
	}{
		{"portable runtime", Edge{Kind: KindImport, To: "go:fmt", Resolution: ResolvedRuntime}, ""},
		{"unadmitted runtime", Edge{Kind: KindImport, To: "go:encoding/json/v2", Resolution: ResolvedRuntime}, UnknownUnsupportedConstruct},
		{"versioned runtime", Edge{Kind: KindImport, To: "go:fmt", Resolution: ResolvedRuntime, Version: "v1.0.0"}, UnknownUnsupportedConstruct},
		{"single path external", Edge{Kind: KindImport, To: "go:example.org/lib", Resolution: ResolvedExternal, Version: "v1.0.0"}, ""},
		{"unadmitted external", Edge{Kind: KindImport, To: "go:fmt", Resolution: ResolvedExternal, Version: "v1.0.0"}, UnknownUnresolvedAlias},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := New(TrustUnmeasured("go"), WithResolver("go", resolverFunc(func(fs.FS, string, string) ([]Edge, *Unknown) {
				return []Edge{tc.edge}, nil
			})))
			if err != nil {
				t.Fatal(err)
			}
			got, err := r.ReadFile(t.Context(), repo, Input{Path: file}, []byte("package app\nimport _ \"fmt\"\n"))
			want := tc.edge
			want.From, want.Raw, want.Line, want.Provenance = file, "fmt", 2, ProvenanceExtension
			if want.Resolution == ResolvedExternal {
				want.PackageWithheld = "target-shape"
			}
			complete := tc.gap == ""
			if err != nil || !got.SuppliedResolver || got.Complete != complete || slices.Contains(got.Edges, want) != complete ||
				(!complete && !hasUnknown(got, tc.gap)) {
				t.Fatalf("unexpected resolver evidence: %+v, %v", got, err)
			}
		})
	}
}

func TestGoSuppliedResolverRemainsUnmeasured(t *testing.T) {
	const file = "app.go"
	repo := fstest.MapFS{
		"go.mod":        {Data: []byte("module example.org/control\ngo 1.23\n")},
		"target/a.go":   {Data: []byte("package target\n")},
		"target/b.go":   {Data: []byte("//go:build windows\n\npackage target\n")},
		"selected/c.go": {Data: []byte("package selected\n")},
	}
	const imported = "example.org/control/target"
	src := []byte("package app\nimport _ \"" + imported + "\"\n")
	resolver := WithResolver("go", resolverFunc(func(fs.FS, string, string) ([]Edge, *Unknown) {
		return []Edge{{Kind: KindImport, To: "selected", Resolution: ResolvedDirectory}}, nil
	}))
	for _, test := range []struct {
		name    string
		opts    []Option
		trusted bool
	}{
		{name: "default", opts: []Option{resolver}},
		{name: "explicit trust", opts: []Option{resolver, TrustUnmeasured("go")}, trusted: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			r, err := New(test.opts...)
			if err != nil {
				t.Fatal(err)
			}
			for _, dialect := range r.Dialects() {
				if dialect.ID == "go" && dialect.Measured {
					t.Fatalf("the registry measured the supplied resolver: %+v", dialect)
				}
			}
			got, err := r.ReadFile(t.Context(), repo, Input{Path: file}, src)
			want := Edge{From: file, Kind: KindImport, Raw: imported, To: "selected", Resolution: ResolvedDirectory, Line: 2, Provenance: ProvenanceExtension}
			if err != nil || !got.SuppliedResolver || got.Measured || got.Trusted != test.trusted ||
				got.Complete != test.trusted || hasUnknown(got, UnknownUnmeasuredReader) == test.trusted ||
				!slices.Contains(got.Edges, want) || hasEdge(got, KindImport, ResolvedDirectory, "target") {
				t.Fatalf("supplied resolver crossed the admission boundary: %+v, %v", got, err)
			}
		})
	}
}
