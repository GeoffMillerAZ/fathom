package deps

import (
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps/internal/rustruntime"
)

// TestRustRuntimeEdgeAdmission pins the result contract for runtime edges
// (LX-14 round 2, ruling D1): a Rust file admits a builtin or declared
// runtime edge to a pinned sysroot crate, a Go file only a Go runtime
// target, and every other pairing reads unsupported-construct.
func TestRustRuntimeEdgeAdmission(t *testing.T) {
	for _, tc := range []struct {
		file, dialect, to string
		provenance        Provenance
		admitted          bool
	}{
		{"src/lib.rs", "rust", "rust:std", ProvenanceBuiltin, true},
		{"src/lib.rs", "rust", "rust:core", ProvenanceDeclared, true},
		{"src/lib.rs", "rust", "rust:proc_macro", ProvenanceBuiltin, true},
		{"src/lib.rs", "rust", "rust:addr2line", ProvenanceBuiltin, false},
		{"src/lib.rs", "rust", "rust:std", ProvenanceExtension, false},
		{"src/lib.rs", "rust", "go:fmt", ProvenanceBuiltin, false},
		{"main.go", "go", "rust:std", ProvenanceBuiltin, false},
		{"main.go", "go", "go:fmt", ProvenanceBuiltin, true},
		{"app.py", "python", "rust:std", ProvenanceDeclared, false},
	} {
		r := newResult(tc.file, tc.dialect)
		r.addEdge(Edge{Kind: KindImport, Raw: "x", To: tc.to, Resolution: ResolvedRuntime, Provenance: tc.provenance, Line: 1})
		got := len(r.Edges) == 1 && len(r.Unknowns) == 0
		if got != tc.admitted || (!got && !slices.ContainsFunc(r.Unknowns, func(u Unknown) bool { return u.Code == UnknownUnsupportedConstruct })) {
			t.Errorf("%s %s %s: admitted %v, want %v (%+v)", tc.dialect, tc.to, tc.provenance, got, tc.admitted, r)
		}
	}
}

func TestRustRuntimeInventoryIsTheClosedList(t *testing.T) {
	want := []string{"alloc", "core", "proc_macro", "std", "test"}
	if got := rustruntime.Crates(); !slices.Equal(got, want) {
		t.Fatalf("pinned sysroot crates %q, want ruling D1's %q", got, want)
	}
	for _, name := range want {
		if !rustruntime.ContainsTarget("rust:"+name) || rustruntime.ContainsTarget("go:"+name) {
			t.Errorf("target form of %s", name)
		}
	}
}
