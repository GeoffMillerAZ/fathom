package boundaries_test

import (
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps/boundaries"
)

func TestGoScopedCompletenessBoundaries(t *testing.T) {
	const path = "app.go"
	rules, err := boundaries.ParseRules(strings.NewReader(`{"schema_version":1,"rules":[{"id":"scope","from":["**"],"deny":["go:net/http"],"reason":"No HTTP imports"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	marked := deps.FileDeps{Path: path, Dialect: "go", Measured: true, CompleteKinds: []deps.Kind{deps.KindEmbed, deps.KindImport}, Unknowns: []deps.Unknown{{From: path, Code: deps.UnknownUnsupportedConstruct, Raw: "other_linux.go"}}}
	forbidden := marked
	forbidden.Edges = []deps.Edge{{From: path, Kind: deps.KindImport, Raw: "net/http", To: "go:net/http", Line: 2, Resolution: deps.ResolvedRuntime, Provenance: deps.ProvenanceBuiltin}}
	unmarked := deps.FileDeps{Path: "other.go", Dialect: "go", Measured: true, Unknowns: []deps.Unknown{{From: "other.go", Code: deps.UnknownUnresolvedAlias, Raw: "example.org/unread"}}}
	json := deps.FileDeps{Path: "data.json", Dialect: "json", Measured: true, CompleteKinds: marked.CompleteKinds}
	for _, tc := range []struct {
		name  string
		files []deps.FileDeps
		want  boundaries.Verdict
	}{
		{"marked", []deps.FileDeps{marked}, boundaries.VerdictClean},
		{"forbidden import", []deps.FileDeps{forbidden}, boundaries.VerdictViolated},
		{"other unknown", []deps.FileDeps{unmarked}, boundaries.VerdictUnverified},
		{"mixed sources", []deps.FileDeps{marked, unmarked}, boundaries.VerdictUnverified},
		{"JSON", []deps.FileDeps{json}, boundaries.VerdictUnverified},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := boundaries.EvaluateBoundaries(rules, tc.files)
			if len(got) != 1 || got[0].Verdict != tc.want {
				t.Fatalf("verdict = %+v, want %s", got, tc.want)
			}
		})
	}
}
