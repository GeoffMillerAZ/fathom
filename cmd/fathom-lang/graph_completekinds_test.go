package main

import (
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// LX-58: a dependency read can be incomplete with no unknown (a JSON data
// file: measured, complete false, complete_kinds embed and import). The graph
// derived stops only from unknowns, so such a file carried none and a walk
// over it read complete. LX-40 keeps the conservative guard (FIX 4 F1): an
// incomplete read that no unknown already stops inward carries an inward
// unmeasured-reader stop, whatever kinds are followed. Certifying kinds
// through complete_kinds is LX-40d's (F31-R4, F33-R2), so complete_kinds is
// not read here.
func TestGraphStopsIncompleteReadWithNoInwardStop(t *testing.T) {
	certified := deps.FileDeps{Path: "data.json", Dialect: "json", Measured: true,
		CompleteKinds: []deps.Kind{deps.KindEmbed, deps.KindImport}, Edges: []deps.Edge{}, Unknowns: []deps.Unknown{}}
	for _, c := range []struct {
		name  string
		kinds []string
	}{
		{"import only", []string{"import"}},
		{"import and embed", []string{"embed", "import"}},
		{"the default load arcs", nil},
		{"config-ref", []string{"config-ref"}},
		{"every kind", depsKindNames},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newGraphBuild()
			b.kinds = graphKinds{Deps: true, DepsKinds: c.kinds}
			b.addDeps([]deps.FileDeps{certified})
			got := b.nodes["f:data.json"]
			if len(got) != 1 || got[0].Code != "unmeasured-reader" || got[0].Outward {
				t.Fatalf("followed %v: stops %v, want one inward unmeasured-reader", c.kinds, got)
			}
			if b.reasons[stopKey("f:data.json", "unmeasured-reader", 0)] == "" {
				t.Fatal("the stop must say the dependency read is incomplete")
			}
		})
	}
	// A complete file and a file whose unknowns already stop it gain nothing.
	b := newGraphBuild()
	b.kinds = graphKinds{Deps: true}
	b.addDeps([]deps.FileDeps{
		{Path: "ok.ts", Dialect: "typescript", Measured: true, Complete: true, Edges: []deps.Edge{}, Unknowns: []deps.Unknown{}},
		{Path: "u.ts", Dialect: "typescript", Measured: true, Edges: []deps.Edge{}, Unknowns: []deps.Unknown{{Code: "dynamic-import", Line: 3}}},
	})
	if len(b.nodes["f:ok.ts"]) != 0 {
		t.Fatalf("a complete file must not stop: %v", b.nodes["f:ok.ts"])
	}
	if got := b.nodes["f:u.ts"]; len(got) != 1 || got[0].Code != "dynamic-import" {
		t.Fatalf("a file with unknowns keeps exactly its unknowns' stops: %v", got)
	}
	// K381: an incomplete file whose only unknown stops outward (a code
	// classed cannot) is not stopped inward by it, so the guard applies.
	cannot := ""
	for _, row := range graphStopCodes {
		if row.Class == classCannot {
			cannot = row.Code
			break
		}
	}
	if cannot == "" {
		t.Fatal("no code is classed cannot; pick another outward-only control")
	}
	b = newGraphBuild()
	b.kinds = graphKinds{Deps: true, DepsKinds: []string{"import"}}
	b.addDeps([]deps.FileDeps{{Path: "y.json", Dialect: "json", Measured: true,
		CompleteKinds: []deps.Kind{deps.KindEmbed, deps.KindImport}, Edges: []deps.Edge{},
		Unknowns: []deps.Unknown{{Code: deps.UnknownCode(cannot)}}}})
	inward := false
	for _, s := range b.nodes["f:y.json"] {
		inward = inward || !s.Outward
	}
	if !inward {
		t.Fatalf("an incomplete file whose unknowns stop only outward must still stop inward: %v", b.nodes["f:y.json"])
	}
}
