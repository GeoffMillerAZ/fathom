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
	const want = `[{"from":"app.ts","kind":"import","raw":"***","to":"file.ts","resolution":"file","version":"","line":1,"provenance":"extension"},{"from":"app.ts","kind":"import","raw":"***","to":"lib","resolution":"directory","version":"","line":2,"provenance":"extension"},{"from":"app.ts","kind":"import","raw":"pkg","to":"npm:pkg","resolution":"external","version":"1.2.3","line":3,"provenance":"extension"},{"from":"app.ts","kind":"import","raw":"","to":"","resolution":"unknown","version":"","line":4,"provenance":"extension"}]`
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

func TestGoRuntimeKeepsExistingResolverProtocol(t *testing.T) {
	const file = "app.go"
	repo := fstest.MapFS{"go.mod": {Data: []byte("module example.org/control\n")}}
	for _, tc := range []struct {
		name     string
		edge     Edge
		complete bool
	}{
		{"runtime", Edge{Kind: KindImport, To: "go:fmt", Resolution: ResolvedRuntime}, false},
		{"external", Edge{Kind: KindImport, To: "go:fmt", Resolution: ResolvedExternal, Version: "v1.0.0"}, true},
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
			if err != nil || got.Complete != tc.complete || slices.Contains(got.Edges, want) != tc.complete ||
				hasUnknown(got, UnknownUnsupportedConstruct) == tc.complete {
				t.Fatalf("unexpected resolver evidence: %+v, %v", got, err)
			}
		})
	}
}
