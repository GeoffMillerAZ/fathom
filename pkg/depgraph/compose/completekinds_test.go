package compose

import (
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// LX-40d commit 1 (F31-R4): a file can be incomplete with no unknown (a JSON
// data file since LX-58: measured, complete false, complete_kinds embed and
// import). complete_kinds names the kinds its reader certified, and a consumer
// may rely on it only when it covers every kind the consumer follows
// (docs/contracts/dependency-edges.md). The graph stops such a file with
// unmeasured-reader when a followed deps kind is not certified, with a reason
// that names those kinds, and adds no stop when every followed kind is.
func TestGraphStopsFileWhoseCompleteKindsMissAFollowedKind(t *testing.T) {
	certified := deps.FileDeps{Path: "data.json", Dialect: "json", Measured: true,
		CompleteKinds: []deps.Kind{deps.KindEmbed, deps.KindImport}, Edges: []deps.Edge{}, Unknowns: []deps.Unknown{}}
	for _, c := range []struct {
		name    string
		kinds   []string
		missing string // the uncovered followed kinds the reason names; "" means no stop
	}{
		{"import only is certified", []string{"import"}, ""},
		{"import and embed are certified", []string{"embed", "import"}, ""},
		{"the default load arcs include build-input", nil, "build-input"},
		{"config-ref is not certified", []string{"config-ref"}, "config-ref"},
		{"every kind", depsKindNames, "build-input, config-ref, exec, include"},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newGraph()
			b.kinds = Kinds{Deps: true, DepsKinds: c.kinds}
			b.addDeps([]deps.FileDeps{certified})
			var codes []string
			for _, s := range b.nodes["f:data.json"] {
				codes = append(codes, s.Code)
				if s.Outward {
					t.Errorf("followed %v: stop %s must be inward", c.kinds, s.Code)
				}
			}
			if got, want := slices.Contains(codes, "unmeasured-reader"), c.missing != ""; got != want {
				t.Fatalf("followed %v: stops %v, want unmeasured-reader %v", c.kinds, codes, want)
			}
			if c.missing == "" {
				return
			}
			reason := b.reasons[stopKey("f:data.json", "unmeasured-reader", 0)]
			if !strings.Contains(reason, "complete_kinds does not cover "+c.missing+",") {
				t.Fatalf("followed %v: reason %q must name the uncovered kinds %s", c.kinds, reason, c.missing)
			}
		})
	}
	// An incomplete file with no unknown and no complete_kinds certifies
	// nothing: it stops for any followed kind.
	b := newGraph()
	b.kinds = Kinds{Deps: true, DepsKinds: []string{"import"}}
	b.addDeps([]deps.FileDeps{{Path: "x.json", Dialect: "json", Measured: true, Edges: []deps.Edge{}, Unknowns: []deps.Unknown{}}})
	if got := b.nodes["f:x.json"]; len(got) != 1 || got[0].Code != "unmeasured-reader" || got[0].Outward {
		t.Fatalf("an incomplete file with no unknown and no complete_kinds must stop inward: %v", got)
	}
	// A complete file and a file whose unknowns already stop it gain nothing.
	b = newGraph()
	b.kinds = Kinds{Deps: true}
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
	// K381, in the shape the reader produces (K401): the deps reader sets
	// complete_kinds on a JSON read only when it has no unknown, so a JSON
	// read that carries an outward unknown (a code classed cannot) arrives
	// with complete false and no complete_kinds. Its unknown does not stop it
	// inward, and it certifies no kind: every followed kind, even import
	// alone, still stops it inward with unmeasured-reader. The control is a
	// code whose scalar direction is outward (order-unmodelled): outside-tree
	// is classed cannot but counts inward for the scalar answers, so commit 1
	// adds no stop for it (its tree reading is TestTreeRefusesUnexplainedRead).
	cannot := ""
	for _, row := range graphStopCodes {
		if row.Class == classCannot && !stopInward(row.Code) {
			cannot = row.Code
			break
		}
	}
	if cannot == "" {
		t.Fatal("no code is classed cannot; pick another outward-only control")
	}
	for _, kinds := range [][]string{nil, {"import"}, {"embed", "import"}, {"config-ref"}} {
		b = newGraph()
		b.kinds = Kinds{Deps: true, DepsKinds: kinds}
		b.addDeps([]deps.FileDeps{{Path: "y.json", Dialect: "json", Measured: true, Edges: []deps.Edge{},
			Unknowns: []deps.Unknown{{Code: deps.UnknownCode(cannot), Line: 1}}}})
		inward := false
		for _, s := range b.nodes["f:y.json"] {
			inward = inward || (!s.Outward && s.Code == "unmeasured-reader")
		}
		if !inward {
			t.Fatalf("followed %v: a kind-scoped read whose unknowns stop only outward must still stop inward with unmeasured-reader: %v", kinds, b.nodes["f:y.json"])
		}
	}
}
