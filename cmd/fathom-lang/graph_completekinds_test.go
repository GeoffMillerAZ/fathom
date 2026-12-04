package main

import (
	"path/filepath"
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
			b := newGraphBuild()
			b.kinds = graphKinds{Deps: true, DepsKinds: c.kinds}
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
	b := newGraphBuild()
	b.kinds = graphKinds{Deps: true, DepsKinds: []string{"import"}}
	b.addDeps([]deps.FileDeps{{Path: "x.json", Dialect: "json", Measured: true, Edges: []deps.Edge{}, Unknowns: []deps.Unknown{}}})
	if got := b.nodes["f:x.json"]; len(got) != 1 || got[0].Code != "unmeasured-reader" || got[0].Outward {
		t.Fatalf("an incomplete file with no unknown and no complete_kinds must stop inward: %v", got)
	}
	// A complete file and a file whose unknowns already stop it gain nothing.
	b = newGraphBuild()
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
		b = newGraphBuild()
		b.kinds = graphKinds{Deps: true, DepsKinds: kinds}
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

var jsonRequireRoot = filepath.Join("testdata", "graph-jsonrequire")

// F31-R4's test, in the shape of the webpack case (28 JSON targets reached by
// 38 require sites, LX-58's count; the LX-40d reading recounts the 28): JavaScript
// files require JSON data files through relative require sites, here three
// targets by four sites (jsconfig.json turns on resolveJsonModule). Every
// JSON target certifies import and embed, so no import or import-and-embed
// closure, forward or reverse, stops at one. The default load arcs
// (build-input is not certified), config-ref and every kind still stop there:
// the all-kind control stays blocked.
func TestClosureOverRequiredJSONStopsNoImportClosure(t *testing.T) {
	jsonTargets := []string{"f:package.json", "f:schemas/a.json", "f:schemas/b.json"}
	for _, kinds := range []string{"import", "embed,import"} {
		for _, seed := range []string{"lib/one.js", "lib/two.js"} {
			out, errw, code := runGraph(t, "closure", "-root", jsonRequireRoot, "-deps-kinds", kinds, seed)
			if code != 0 {
				t.Fatalf("%s %s: exit %d: %s", kinds, seed, code, errw)
			}
			d := decodeDepsKinds(t, out)
			if !d.Complete || len(d.Stoppers) != 0 {
				t.Errorf("-deps-kinds %s forward from %s must be complete: %+v", kinds, seed, d.Stoppers)
			}
			reached := 0
			for _, id := range jsonTargets {
				if slices.Contains(d.nodeIDs(), id) {
					reached++
				}
			}
			if seed == "lib/one.js" && reached != 3 {
				t.Errorf("-deps-kinds %s from %s reaches %d JSON targets, want 3: %v", kinds, seed, reached, d.nodeIDs())
			}
		}
		// Reverse: what requires schemas/a.json. The JSON files outside the
		// set certify the followed kinds, so they stop nothing.
		out, _, _ := runGraph(t, "closure", "-root", jsonRequireRoot, "-reverse", "-deps-kinds", kinds, "schemas/a.json")
		rev := decodeDepsKinds(t, out)
		if want := []string{"f:lib/one.js", "f:lib/two.js", "f:schemas/a.json"}; !slices.Equal(rev.nodeIDs(), want) {
			t.Errorf("-deps-kinds %s reverse nodes %v, want %v", kinds, rev.nodeIDs(), want)
		}
		if !rev.Complete || len(rev.Stoppers) != 0 {
			t.Errorf("-deps-kinds %s reverse must be complete: %+v", kinds, rev.Stoppers)
		}
		// Forward from a JSON file itself.
		out, _, _ = runGraph(t, "closure", "-root", jsonRequireRoot, "-deps-kinds", kinds, "package.json")
		if fwd := decodeDepsKinds(t, out); !fwd.Complete || !slices.Equal(fwd.nodeIDs(), []string{"f:package.json"}) {
			t.Errorf("-deps-kinds %s forward from package.json: nodes %v complete %v", kinds, fwd.nodeIDs(), fwd.Complete)
		}
	}
	for _, kinds := range []string{"", "config-ref", strings.Join(allDepsKinds, ",")} {
		args := []string{"closure", "-root", jsonRequireRoot}
		if kinds != "" {
			args = append(args, "-deps-kinds", kinds)
		}
		out, _, _ := runGraph(t, append(args, "-reverse", "schemas/a.json")...)
		rev := decodeDepsKinds(t, out)
		if rev.Complete {
			t.Errorf("-deps-kinds %q reverse must not be complete", kinds)
		}
		for _, id := range []string{"f:jsconfig.json", "f:package.json", "f:schemas/b.json"} {
			if !slices.Equal(rev.stopCodes(id), []string{"unmeasured-reader"}) {
				t.Errorf("-deps-kinds %q reverse should stop at %s with unmeasured-reader alone: %v", kinds, id, rev.stopCodes(id))
			}
		}
	}
	// The default load arcs follow the import arcs to the JSON targets and stop
	// there: build-input is not certified.
	out, _, _ := runGraph(t, "closure", "-root", jsonRequireRoot, "lib/one.js")
	def := decodeDepsKinds(t, out)
	if def.Complete {
		t.Error("a default closure over JSON targets must not be complete")
	}
	for _, id := range jsonTargets {
		if !slices.Equal(def.stopCodes(id), []string{"unmeasured-reader"}) {
			t.Errorf("default closure should stop at %s with unmeasured-reader alone: %v", id, def.stopCodes(id))
		}
	}
}
