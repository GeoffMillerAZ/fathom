package deps

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"testing/fstest"
)

func TestGoArchiveAdmissionChecksSuppliedEdges(t *testing.T) {
	const file = "app.go"
	const manifest = "module example.org/control\ngo 1.26\nrequire lib.test/m v1.0.0\n"
	const checksum = "lib.test/m v1.0.0 h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\n"
	repo := fstest.MapFS{
		"go.mod": {Data: []byte(manifest)},
		"go.sum": {Data: []byte(checksum)},
	}
	for _, tc := range []struct {
		name, operand, target, version string
		admit                          bool
	}{
		{"outside the closed grammar", "lib.test/m/-p", "go:lib.test/m+lib.test/m/-p", "v1.0.0", false},
		{"admitted sibling", "lib.test/m/p", "go:lib.test/m+lib.test/m/p", "v1.0.0", true},
		{"module is not the package prefix", "lib.test/m/p", "go:lib.test/more+lib.test/m/p", "v1.0.0", false},
		{"module and version disagree", "lib.test/m/v2/p", "go:lib.test/m/v2+lib.test/m/v2/p", "v1.0.0", false},
		{"noncanonical module version", "lib.test/m/p", "go:lib.test/m+lib.test/m/p", "v1", false},
		{"package with matching major", "lib.test/m/v2/p", "go:lib.test/m/v2+lib.test/m/v2/p", "v2.0.0", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resolver := requestResolver(func(_ context.Context, req ResolveRequest) ResolveResult {
				if req.Raw != tc.operand {
					t.Errorf("resolver received %q, want %q", req.Raw, tc.operand)
				}
				return ResolveResult{Edges: []Edge{{
					Kind: KindImport, To: tc.target, Resolution: ResolvedExternal, Version: tc.version,
				}}}
			})
			r, err := New(TrustUnmeasured("go"), WithResolver("go", resolver))
			if err != nil {
				t.Fatal(err)
			}
			out, err := r.ReadFile(t.Context(), repo, Input{Path: file},
				[]byte("package app\nimport _ \""+tc.operand+"\"\n"))
			if err != nil {
				t.Fatal(err)
			}
			hasPin := slices.ContainsFunc(out.Edges, func(e Edge) bool {
				return e.Kind == KindImport && e.To == tc.target && e.Resolution == ResolvedExternal && e.Version == tc.version
			})
			if !out.SuppliedResolver || out.Complete != tc.admit || hasPin != tc.admit || (len(out.Unknowns) == 0) != tc.admit {
				t.Fatalf("unexpected admission %+v, want admissible=%t", out, tc.admit)
			}
		})
	}
}

func TestGoArchiveAdmissionUsesTheSameCheckForBuiltinsAndDeclarations(t *testing.T) {
	const file = "app.go"
	const version = "v1.0.0"
	repo := fstest.MapFS{
		"go.mod": {Data: []byte("module example.org/control\ngo 1.26\nrequire lib.test/m " + version + "\n")},
		"go.sum": {Data: []byte("lib.test/m " + version + " h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\n")},
	}
	for _, source := range []string{"builtin", "declared"} {
		t.Run(source, func(t *testing.T) {
			for _, operand := range []string{"lib.test/m/p", "lib.test/m/-p"} {
				target := "go:lib.test/m+" + operand
				opts := []Option{TrustUnmeasured("go")}
				program := []byte("package app\nimport _ \"" + operand + "\"\n")
				if source == "declared" {
					program = []byte("package app\n")
					opts = append(opts, WithDeclaredEdges(Edge{From: file, Kind: KindImport,
						To: target, Resolution: ResolvedExternal, Version: version}))
				}
				reader, err := New(opts...)
				if err != nil {
					t.Fatal(err)
				}
				got, err := reader.ReadFile(t.Context(), repo, Input{Path: file}, program)
				want := operand == "lib.test/m/p"
				foundPin := slices.ContainsFunc(got.Edges, func(e Edge) bool {
					return e.Kind == KindImport && e.To == target && e.Version == version
				})
				if err != nil || got.SuppliedResolver || got.Complete != want || foundPin != want ||
					(!want && !hasUnknown(got, UnknownUnresolvedAlias)) {
					t.Fatalf("%s %s: %+v, %v", source, operand, got, err)
				}
			}
		})
	}
}

func TestSuppliedResolverOnlyDisclosesInvokedReads(t *testing.T) {
	resolver := requestResolver(func(_ context.Context, req ResolveRequest) ResolveResult {
		return ResolveResult{}
	})
	r, err := New(TrustUnmeasured("go"), WithResolver("go", resolver))
	if err != nil {
		t.Fatal(err)
	}
	repo := fstest.MapFS{"go.mod": {Data: []byte("module example.org/control\n")}}
	for _, tc := range []struct {
		body  string
		calls bool
	}{
		{"package p\n", false},
		{"package p\nimport _ \"example.org/unknown\"\n", true},
	} {
		got, err := r.ReadFile(t.Context(), repo, Input{Path: "p.go"}, []byte(tc.body))
		if err != nil || got.SuppliedResolver != tc.calls || got.Complete == tc.calls {
			t.Fatalf("unexpected resolver disclosure: %+v, %v", got, err)
		}
		wire, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(wire, &fields); err != nil {
			t.Fatal(err)
		}
		value, written := fields["supplied_resolver"]
		if written != tc.calls || (written && string(value) != "true") {
			t.Fatalf("unexpected resolver field in %s", wire)
		}
	}
}
