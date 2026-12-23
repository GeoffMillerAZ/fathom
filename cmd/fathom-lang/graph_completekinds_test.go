package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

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
