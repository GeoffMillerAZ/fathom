package boundaries_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps/boundaries"
)

func TestGoRuntimeAndExistingExternalBoundaryRules(t *testing.T) {
	rules, err := boundaries.ParseRules(strings.NewReader(`{"schema_version":1,"rules":[
	  {"id":"toolchain","from":["src/app.go"],"deny":["go:net/http"],"reason":"No network."},
	  {"id":"third-party","from":["src/app.go"],"deny":["go:example.org/library/nested/**"],"reason":"No nested library imports."}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	const file = "src/app.go"
	edges := []deps.Edge{
		{From: file, Kind: deps.KindImport, Raw: "example.org/library/nested/package", To: "go:example.org/library/nested/package", Resolution: deps.ResolvedExternal, Version: "v1.2.3", Line: 2, Provenance: deps.ProvenanceBuiltin},
		{From: file, Kind: deps.KindImport, Raw: "net/http", To: "go:net/http", Resolution: deps.ResolvedRuntime, Line: 3, Provenance: deps.ProvenanceBuiltin},
	}
	results := boundaries.EvaluateBoundaries(rules, []deps.FileDeps{{
		Path: file, Dialect: "go", Trusted: true, Complete: true, Edges: edges,
	}})
	if len(results) != 2 {
		t.Fatalf("got %d results", len(results))
	}
	for i, result := range results {
		if result.Verdict != boundaries.VerdictViolated || len(result.Violations) != 1 ||
			result.Violations[0] != edges[i] || len(result.Unverified) != 0 {
			t.Errorf("rule %s lost exact binding evidence: %+v", result.ID, result)
		}
	}

	invalid := edges[1]
	invalid.Version = "go1.27.4"
	results = boundaries.EvaluateBoundaries(rules, []deps.FileDeps{{
		Path: file, Dialect: "go", Trusted: true, Complete: true, Edges: []deps.Edge{invalid},
	}})
	for _, result := range results {
		if result.Verdict != boundaries.VerdictUnverified || len(result.Violations) != 0 {
			t.Errorf("versioned runtime import counted as valid boundary evidence: %+v", result)
		}
	}
}

func TestExistingGoCompositeTargetStillMatchesExactly(t *testing.T) {
	rules, err := boundaries.ParseRules(strings.NewReader(`{"schema_version":1,"rules":[
	  {"id":"deny-exact","from":["src/app.go"],"deny":["go:x.io/m+x.io/m/p"],"reason":"Keep the exact rule."},
	  {"id":"allow-exact","from":["src/app.go"],"allow_only":["go:x.io/m+x.io/m/p"],"reason":"Keep the exact allowlist."}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	const file = "src/app.go"
	for _, provenance := range []deps.Provenance{deps.ProvenanceDeclared, deps.ProvenanceBuiltin} {
		exact := deps.Edge{From: file, Kind: deps.KindImport, Raw: "x.io/m/p", To: "go:x.io/m+x.io/m/p",
			Resolution: deps.ResolvedExternal, Version: "v1.0.0", Line: 2, Provenance: provenance}
		results := boundaries.EvaluateBoundaries(rules, []deps.FileDeps{{
			Path: file, Dialect: "go", Trusted: true, Complete: true, Edges: []deps.Edge{exact},
		}})
		if len(results) != 2 || results[0].Verdict != boundaries.VerdictClean ||
			results[1].Verdict != boundaries.VerdictViolated || len(results[1].Violations) != 1 ||
			results[1].Violations[0] != exact {
			t.Errorf("exact target changed for %s evidence: %+v", provenance, results)
		}
	}
}

func TestRuntimeRequiresGoFileAndTargetInBoundaryEvidence(t *testing.T) {
	rules, err := boundaries.ParseRules(strings.NewReader(`{"schema_version":1,"rules":[
	  {"id":"guard","from":["app.py","app.go"],"deny":["go:fmt","python:os"],"reason":"Exercise runtime evidence."}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ file, dialect, to string }{
		{"app.py", "python", "go:fmt"},
		{"app.go", "go", "python:os"},
		{"app.go", "go", "go:@scope/pkg"},
		{"app.go", "go", "go:mod/p"},
		{"app.go", "go", "go:other.example/lib"},
		{"app.go", "go", "go:encoding/json/v2"},
		{"app.go", "go", "go:fmt:42/pkg"},
		{"app.go", "go", "go:fmt/p."},
		{"app.go", "go", "go:fmt/CoM1.txt"},
		{"app.go", "go", "go:fmt/p~1.txt"},
	} {
		edge := deps.Edge{From: tc.file, Kind: deps.KindImport, Raw: "fmt", To: tc.to, Resolution: deps.ResolvedRuntime,
			Line: 1, Provenance: deps.ProvenanceDeclared}
		results := boundaries.EvaluateBoundaries(rules, []deps.FileDeps{{
			Path: tc.file, Dialect: tc.dialect, Measured: true, Complete: true, Edges: []deps.Edge{edge},
		}})
		if len(results) != 1 || results[0].Verdict != boundaries.VerdictUnverified || len(results[0].Violations) != 0 {
			t.Errorf("invalid runtime target %q counted as boundary evidence: %+v", tc.to, results)
		}
	}
}

func TestBoundaryRuntimeRequiresAdmittedProvenance(t *testing.T) {
	rules, err := boundaries.ParseRules(strings.NewReader(`{"schema_version":1,"rules":[
	  {"id":"read","from":["app.go"],"deny":["go:fmt"],"reason":"Exercise runtime source evidence."}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	const file = "app.go"
	for _, tc := range []struct {
		source    deps.Provenance
		disclosed bool
		verdict   boundaries.Verdict
	}{
		{deps.ProvenancePack, false, boundaries.VerdictUnverified},
		{deps.ProvenancePack, true, boundaries.VerdictUnverified},
		{deps.ProvenanceExtension, false, boundaries.VerdictUnverified},
		{deps.ProvenanceExtension, true, boundaries.VerdictViolated},
	} {
		edge := deps.Edge{From: file, Kind: deps.KindImport, Raw: "fmt", To: "go:fmt", Resolution: deps.ResolvedRuntime,
			Line: 1, Provenance: tc.source}
		got := boundaries.EvaluateBoundaries(rules, []deps.FileDeps{{
			Path: file, Dialect: "go", Trusted: true, Complete: true, Edges: []deps.Edge{edge}, SuppliedResolver: tc.disclosed,
		}})
		if len(got) != 1 || got[0].Verdict != tc.verdict {
			t.Fatalf("runtime evidence from %q with disclosure %v: got %+v, want %s", tc.source, tc.disclosed, got, tc.verdict)
		}
		if tc.verdict == boundaries.VerdictViolated {
			if len(got[0].Violations) != 1 || got[0].Violations[0] != edge || len(got[0].Unverified) != 0 {
				t.Fatalf("disclosed runtime violation lost exact evidence: %+v", got)
			}
		} else if len(got[0].Violations) != 0 || len(got[0].Unverified) != 1 {
			t.Fatalf("inadmissible runtime evidence was retained: %+v", got)
		}
	}
}

func TestBoundaryGoArchiveEvidenceRequiresAdmission(t *testing.T) {
	const file = "app.go"
	rules, err := boundaries.ParseRules(strings.NewReader(`{"schema_version":1,"rules":[
		{"id":"archive","from":["app.go"],"deny":["go:lib.test/m+lib.test/m/p","go:lib.test/m+lib.test/m/-p"],"reason":"Exercise archive evidence."}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		target    string
		disclosed bool
		want      boundaries.Verdict
	}{
		{"legacy omission", "go:lib.test/m+lib.test/m/p", false, boundaries.VerdictUnverified},
		{"refused path", "go:lib.test/m+lib.test/m/-p", true, boundaries.VerdictUnverified},
		{"admitted archive", "go:lib.test/m+lib.test/m/p", true, boundaries.VerdictViolated},
	} {
		t.Run(tc.name, func(t *testing.T) {
			edge := deps.Edge{From: file, Kind: deps.KindImport, Raw: "lib.test/m/p",
				To: tc.target, Resolution: deps.ResolvedExternal, Version: "v1.0.0", Line: 1, Provenance: deps.ProvenanceExtension}
			record := deps.FileDeps{Path: file, Dialect: "go", Trusted: true, Complete: true,
				Edges: []deps.Edge{edge}, SuppliedResolver: tc.disclosed}
			wire, err := json.Marshal(record)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(wire), `"supplied_resolver"`) != tc.disclosed {
				t.Fatalf("disclosure presence does not match the record: %s", wire)
			}
			var decoded deps.FileDeps
			if err := json.Unmarshal(wire, &decoded); err != nil {
				t.Fatal(err)
			}
			got := boundaries.EvaluateBoundaries(rules, []deps.FileDeps{decoded})
			if len(got) != 1 || got[0].Verdict != tc.want {
				t.Fatalf("got %+v, want %s", got, tc.want)
			}
			if tc.want == boundaries.VerdictUnverified {
				if len(got[0].Violations) != 0 || len(got[0].Unverified) != 1 {
					t.Fatalf("inadmissible archive was counted: %+v", got)
				}
			} else if len(got[0].Violations) != 1 || got[0].Violations[0] != edge || len(got[0].Unverified) != 0 {
				t.Fatalf("admitted archive lost exact evidence: %+v", got)
			}
		})
	}
}
