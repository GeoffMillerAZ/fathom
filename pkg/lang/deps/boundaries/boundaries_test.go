package boundaries_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps/boundaries"
)

func TestParseBoundaryRules(t *testing.T) {
	for _, value := range []string{
		`{"schema_version":1,"rules":[{"id":"layers","from":["src/**/*.go"],"deny":["internal/store/**","go:net/http/**","oci:registry.test:5000/team/*","."],"except":[{"from":["src/cue?.go"],"to":["internal/store/test*"]}],"reason":"Keep the door standalone."}]}`,
		`{"schema_version":1,"rules":[{"id":"allowed","from":["*.go"],"allow_only":["internal/[ab]","npm:@scope/*"],"reason":"Only reviewed dependencies."}]}`,
	} {
		if _, err := boundaries.ParseRules(strings.NewReader(value)); err != nil {
			t.Errorf("rejected %s: %v", value, err)
		}
	}
	const rule = `{"id":"layers","from":["src/*.go"],"deny":["go:net/http"],"reason":"Keep the door standalone."}`
	for name, value := range map[string]string{
		"no rules":                `[]`,
		"invalid id":              strings.Replace(rule, "layers", "/private/id", 1),
		"empty source":            strings.Replace(rule, `["src/*.go"]`, `[]`, 1),
		"absolute source":         strings.Replace(rule, "src/*.go", "/private/*.go", 1),
		"external source":         strings.Replace(rule, "src/*.go", "go:net/http", 1),
		"parent source":           strings.Replace(rule, "src/*.go", "src/../*.go", 1),
		"partial globstar":        strings.Replace(rule, "src/*.go", "src/a**/x.go", 1),
		"bad character class":     strings.Replace(rule, "src/*.go", "src/[a.go", 1),
		"invalid character range": strings.Replace(rule, "src/*.go", "src/[z-a].go", 1),
		"bad ecosystem":           strings.Replace(rule, "go:net/http", "repo:net/http", 1),
		"absolute external":       strings.Replace(rule, "go:net/http", "go:/net/http", 1),
		"external parent":         strings.Replace(rule, "go:net/http", "go:net/../http", 1),
		"multiple modes":          strings.Replace(rule, `"deny":`, `"allow_only":["fmt"],"deny":`, 1),
		"no mode":                 strings.Replace(rule, `"deny":["go:net/http"],`, "", 1),
		"empty deny":              strings.Replace(rule, `["go:net/http"]`, `[]`, 1),
		"null allow":              strings.Replace(rule, `"deny":`, `"allow_only":null,"deny":`, 1),
		"null exception":          strings.Replace(rule, `"deny":`, `"except":null,"deny":`, 1),
		"partial exception":       strings.Replace(rule, `"deny":`, `"except":[{"to":["go:net/http"]}],"deny":`, 1),
		"blank reason":            strings.Replace(rule, "Keep the door standalone.", " ", 1),
		"multiline reason":        strings.Replace(rule, "Keep the door standalone.", `one\ntwo`, 1),
		"unknown field":           strings.Replace(rule, `"deny":`, `"unknown":true,"deny":`, 1),
		"case alias":              strings.Replace(rule, `"id":`, `"ID":`, 1),
		"unicode case alias":      strings.Replace(rule, `"reason":`, `"reaſon":`, 1),
		"duplicate field":         strings.Replace(rule, `"id":`, `"id":"other","id":`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := boundaries.ParseRules(strings.NewReader(`{"schema_version":1,"rules":[` + value + `]}`)); err == nil {
				t.Fatalf("accepted %s", value)
			}
		})
	}
	for _, doc := range []string{
		`{"schema_version":2,"rules":[` + rule + `]}`,
		`{"rules":[` + rule + `]}`,
		`{"schema_version":1,"rules":[]}`,
		`{"schema_version":1,"rules":[` + rule + "," + rule + `]}`,
		`{"schema_version":1,"rules":[` + rule + `]} {}`,
	} {
		if _, err := boundaries.ParseRules(strings.NewReader(doc)); err == nil {
			t.Errorf("accepted %s", doc)
		}
	}
}

func TestEvaluateBoundaries(t *testing.T) {
	rules, err := boundaries.ParseRules(strings.NewReader(`{"schema_version":1,"rules":[
		{"id":"unverified","from":["unknown.go"],"deny":["go:net/http/**"],"reason":"No network."},
		{"id":"trusted","from":["trusted.go"],"allow_only":["lib/**"],"reason":"Local only."},
		{"id":"unmatched","from":["absent.go"],"deny":["lib"],"reason":"Require evidence."},
		{"id":"not-admitted","from":["unmeasured.go"],"deny":["lib"],"reason":"Require admission."},
		{"id":"incomplete","from":["incomplete.go"],"deny":["lib"],"reason":"Require completeness."},
		{"id":"clean","from":["clean.go"],"allow_only":["go:fmt"],"reason":"Only formatting."},
		{"id":"allow-only","from":["src/**/*.go"],"allow_only":["lib/**"],"except":[{"from":["src/top.go"],"to":["go:net/http"]}],"reason":"Local only."},
		{"id":"deny","from":["src/**/*.go"],"deny":["go:net/http/**","internal/store/**"],"except":[{"from":["src/top.go"],"to":["go:net/http"]}],"reason":"Keep the layer separate."}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	edge := func(from, to string, line int, resolution deps.Resolution, kind deps.Kind) deps.Edge {
		return deps.Edge{From: from, To: to, Line: line, Resolution: resolution, Kind: kind, Provenance: deps.ProvenanceBuiltin}
	}
	unknown := deps.Unknown{From: "src/deep/a.go", Line: 2, Code: deps.UnknownExternalUnpinned, DecidableBy: []deps.DecidableBy{}}
	files := []deps.FileDeps{
		{Path: "outside.go"},
		{Path: "clean.go", Measured: true, Complete: true},
		{Path: "src/top.go", Measured: true, Complete: true, Edges: []deps.Edge{
			edge("src/top.go", "go:net/http", 2, deps.ResolvedExternal, deps.KindImport),
			edge("src/top.go", "internal/store", 3, deps.ResolvedDirectory, deps.KindImport),
		}},
		{Path: "src/deep/a.go", Measured: true, Unknowns: []deps.Unknown{unknown}, Edges: []deps.Edge{
			edge("src/deep/a.go", "internal/store/sub", 5, deps.ResolvedDirectory, deps.KindImport),
			edge("src/deep/a.go", "go:net/http", 2, deps.ResolvedExternal, deps.KindImport),
			edge("src/deep/a.go", "internal/store", 8, deps.ResolvedDirectory, deps.KindInclude),
		}},
		{Path: "unknown.go", Measured: true, Complete: true, Unknowns: []deps.Unknown{{From: "unknown.go", Code: deps.UnknownDynamicImport}}},
		{Path: "unmeasured.go", Complete: true},
		{Path: "incomplete.go", Measured: true},
		{Path: "trusted.go", Trusted: true, Complete: true, Edges: []deps.Edge{edge("trusted.go", "lib", 1, deps.ResolvedDirectory, deps.KindImport)}},
	}
	got := boundaries.EvaluateBoundaries(rules, files)
	wantIDs := []string{"allow-only", "clean", "deny", "incomplete", "not-admitted", "trusted", "unmatched", "unverified"}
	want := []boundaries.Verdict{
		boundaries.VerdictViolated, boundaries.VerdictClean, boundaries.VerdictViolated,
		boundaries.VerdictUnverified, boundaries.VerdictUnverified, boundaries.VerdictClean,
		boundaries.VerdictUnverified, boundaries.VerdictUnverified,
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, result := range got {
		if result.ID != wantIDs[i] || result.Verdict != want[i] {
			t.Errorf("result %d: %+v, want %s %s", i, result, wantIDs[i], want[i])
		}
	}
	for _, i := range []int{0, 2} {
		res := got[i]
		if res.MatchedFiles != 2 || len(res.Violations) != 3 || len(res.Unverified) != 1 ||
			res.Violations[0].To != "go:net/http" || res.Violations[1].To != "internal/store/sub" ||
			res.Violations[2].From != "src/top.go" || res.Unverified[0].Unknowns[0].Code != deps.UnknownExternalUnpinned {
			t.Errorf("lost or unordered mixed evidence: %+v", res)
		}
	}
	if got[6].MatchedFiles != 0 || len(got[6].Unverified) != 0 {
		t.Errorf("unmatched scope: %+v", got[6])
	}
	original, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(files)
	for _, file := range files {
		slices.Reverse(file.Edges)
	}
	reversed, err := json.Marshal(boundaries.EvaluateBoundaries(rules, files))
	if err != nil || string(original) != string(reversed) || strings.Contains(string(original), "null") {
		t.Fatalf("unstable or null evidence: %v\n%s\n%s", err, original, reversed)
	}
}

func TestEvaluateBoundariesRejectsMalformedEvidence(t *testing.T) {
	rules, err := boundaries.ParseRules(strings.NewReader(`{"schema_version":1,"rules":[
		{"id":"allow-local","from":["**"],"allow_only":["lib/**"],"reason":"Use the reviewed library."},
		{"id":"bad-crossing","from":["app/bad.go"],"allow_only":["lib/**"],"reason":"Use the reviewed library."}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	const unsafe = "/private-sentinel"
	if rules.Governs(unsafe+"/source.go") || rules.Governs("app/../malformed.go") {
		t.Fatal("an invalid path was bound to a rule")
	}
	edge := func(from, to, raw string, resolution deps.Resolution, line int) deps.Edge {
		return deps.Edge{From: from, To: to, Raw: raw, Kind: deps.KindImport, Resolution: resolution,
			Line: line, Provenance: deps.ProvenanceBuiltin}
	}
	files := []deps.FileDeps{
		{Path: unsafe + "/source.go", Dialect: unsafe, Measured: true, Complete: true,
			Edges: []deps.Edge{edge(unsafe+"/source.go", "internal/store", "", deps.ResolvedDirectory, 1)}},
		{Path: "app/../malformed.go", Measured: true, Complete: true},
		{Path: "app/bad.go", Dialect: "go", Measured: true, Complete: true, Edges: []deps.Edge{
			edge("app/bad.go", unsafe+"/target", "", deps.ResolvedDirectory, 1),
			edge(unsafe+"/source.go", "internal/store", "", deps.ResolvedDirectory, 2),
			edge("app/bad.go", "go:"+unsafe, "", deps.ResolvedExternal, 3),
			edge("app/bad.go", "lib/../store", "", deps.ResolvedDirectory, 4),
		}},
		{Path: "app/known.go", Dialect: "go", Measured: true, Edges: []deps.Edge{
			edge("app/known.go", "internal/store", unsafe+"/operand", deps.ResolvedDirectory, 2),
			edge("app/known.go", "internal/mcp", "internal/mcp", deps.ResolvedDirectory, 4),
		}, Unknowns: []deps.Unknown{
			{From: unsafe + "/source.go", Code: deps.UnknownDynamicImport, Raw: unsafe + "/operand", Line: 3,
				DecidableBy: []deps.DecidableBy{deps.DecideObservation, deps.DecidableBy(unsafe)}},
			{From: "app/known.go", Code: deps.UnknownCode(unsafe), Raw: unsafe},
		}},
		{Path: "app/control.go", Dialect: "go", Measured: true, Complete: true, Edges: []deps.Edge{
			edge("app/control.go", "lib", "lib", deps.ResolvedDirectory, 2),
		}},
	}

	got := boundaries.EvaluateBoundaries(rules, files)
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), unsafe) || strings.Contains(string(data), "../") {
		t.Fatalf("output disclosed an unsafe value: %s", data)
	}
	if got[0].Verdict != boundaries.VerdictViolated || got[1].Verdict != boundaries.VerdictUnverified ||
		got[0].MatchedFiles != 3 || got[1].MatchedFiles != 1 || len(got[0].Violations) != 2 ||
		len(got[1].Violations) != 0 {
		t.Fatalf("valid findings or uncertainty were lost: %s", data)
	}
	if a, b := got[0].Violations[0], got[0].Violations[1]; a.To != "internal/store" || a.Raw != "***" ||
		b.To != "internal/mcp" || b.Raw != "internal/mcp" {
		t.Fatalf("valid identities or safe raw evidence changed: %s", data)
	}
	if evidence := got[0].Unverified; len(evidence) != 3 || evidence[0].Path != "***" ||
		evidence[1].Path != "app/bad.go" || evidence[2].Path != "app/known.go" ||
		len(evidence[2].Unknowns) != 1 || evidence[2].Unknowns[0].From != "app/known.go" ||
		evidence[2].Unknowns[0].Raw != "***" ||
		!slices.Equal(evidence[2].Unknowns[0].DecidableBy, []deps.DecidableBy{deps.DecideObservation}) {
		t.Fatalf("unverified evidence was lost or not redacted: %s", data)
	}

	slices.Reverse(files)
	for _, file := range files {
		slices.Reverse(file.Edges)
		slices.Reverse(file.Unknowns)
	}
	reversed, err := json.Marshal(boundaries.EvaluateBoundaries(rules, files))
	if err != nil || string(data) != string(reversed) {
		t.Fatalf("malformed evidence changed with input order: %v\n%s\n%s", err, data, reversed)
	}
}

// LX-64: boundary evidence keeps an outside-tree site as uncertainty rather
// than dropping it as an unknown code.
func TestEvaluateBoundariesKeepsOutsideTree(t *testing.T) {
	rules, err := boundaries.ParseRules(strings.NewReader(`{"schema_version":1,"rules":[
		{"id":"local","from":["app/**"],"allow_only":["lib/**"],"reason":"Use the reviewed library."}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	site := deps.Unknown{From: "app/main.py", Code: deps.UnknownOutsideTree, Raw: "generated", Line: 1,
		DecidableBy: []deps.DecidableBy{deps.DecideToolchain, deps.DecideLockfile}}
	got := boundaries.EvaluateBoundaries(rules, []deps.FileDeps{
		{Path: "app/main.py", Dialect: "python", Measured: true, Unknowns: []deps.Unknown{site}},
	})
	if len(got) != 1 || got[0].Verdict != boundaries.VerdictUnverified || len(got[0].Unverified) != 1 ||
		len(got[0].Unverified[0].Unknowns) != 1 || got[0].Unverified[0].Unknowns[0].Code != deps.UnknownOutsideTree ||
		!slices.Equal(got[0].Unverified[0].Unknowns[0].DecidableBy, []deps.DecidableBy{deps.DecideLockfile, deps.DecideToolchain}) {
		t.Fatalf("outside-tree evidence lost: %+v", got)
	}
}

func TestBoundariesIgnoreImpliedEdges(t *testing.T) {
	rules, err := boundaries.ParseRules(strings.NewReader(`{"schema_version":1,"rules":[
		{"id":"domain-pure","from":["app/domain/**"],"allow_only":["app/domain/**"],"reason":"Pure."}]}`))
	if err != nil {
		t.Fatal(err)
	}
	files := []deps.FileDeps{{Path: "app/domain/svc.py", Measured: true, Complete: true, Edges: []deps.Edge{
		{From: "app/domain/svc.py", Kind: deps.KindImport, Resolution: deps.ResolvedFile, To: "app/__init__.py", Provenance: deps.ProvenanceBuiltin, Implied: true},
		{From: "app/domain/svc.py", Kind: deps.KindImport, Resolution: deps.ResolvedFile, To: "app/domain/model.py", Raw: ".", Line: 1, Provenance: deps.ProvenanceBuiltin},
	}}}
	got := boundaries.EvaluateBoundaries(rules, files)
	if len(got) != 1 || got[0].Verdict != boundaries.VerdictClean || len(got[0].Violations) != 0 {
		t.Fatalf("implied edge counted: %+v", got)
	}
}

// domainPure reads a Python tree and judges the domain-pure allow_only rule.
func domainPure(t *testing.T, repo fstest.MapFS, paths ...string) boundaries.Result {
	t.Helper()
	rules, err := boundaries.ParseRules(strings.NewReader(`{"schema_version":1,"rules":[
		{"id":"domain-pure","from":["app/domain/**"],"allow_only":["app/domain/**"],"reason":"Pure."}]}`))
	if err != nil {
		t.Fatal(err)
	}
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	inputs := make([]deps.Input, 0, len(paths))
	for _, p := range paths {
		inputs = append(inputs, deps.Input{Path: p})
	}
	files, err := reader.ReadFiles(context.Background(), repo, inputs)
	if err != nil {
		t.Fatal(err)
	}
	got := boundaries.EvaluateBoundaries(rules, files)
	if len(got) != 1 {
		t.Fatalf("results: %+v", got)
	}
	return got[0]
}

func TestAllowOnlyIgnoresImpliedInitializerEdge(t *testing.T) {
	empty := func() *fstest.MapFile { return &fstest.MapFile{} }
	repo := fstest.MapFS{
		"app/__init__.py":        empty(),
		"app/domain/__init__.py": empty(),
		"app/domain/svc.py":      {Data: []byte("from . import model\n")},
	}
	// model is absent, so the from-list name is an unrelated unknown: no violation.
	got := domainPure(t, repo, "app/domain/svc.py")
	if got.Verdict != boundaries.VerdictUnverified || len(got.Violations) != 0 || len(got.Unverified) != 1 ||
		len(got.Unverified[0].Unknowns) != 1 || got.Unverified[0].Unknowns[0].Code != deps.UnknownDynamicImport {
		t.Fatalf("implied app/__init__.py counted or new unknown: %+v", got)
	}
	// With the operand decidable the verdict is clean.
	repo["app/domain/__init__.py"] = &fstest.MapFile{Data: []byte("from .leaf import one\n")}
	repo["app/domain/leaf.py"] = &fstest.MapFile{Data: []byte("one = 1\n")}
	repo["app/domain/svc.py"] = &fstest.MapFile{Data: []byte("from . import one\n")}
	if got := domainPure(t, repo, "app/domain/svc.py"); got.Verdict != boundaries.VerdictClean || len(got.Violations) != 0 {
		t.Fatalf("implied app/__init__.py counted: %+v", got)
	}
}

func TestAllowOnlyJudgesWrittenImportOfImpliedTarget(t *testing.T) {
	empty := func() *fstest.MapFile { return &fstest.MapFile{} }
	repo := fstest.MapFS{
		"app/__init__.py":        empty(),
		"app/domain/__init__.py": empty(),
		"app/domain/svc.py":      {Data: []byte("import app\n")},
	}
	got := domainPure(t, repo, "app/domain/svc.py")
	if got.Verdict != boundaries.VerdictViolated || len(got.Violations) != 1 ||
		got.Violations[0].To != "app/__init__.py" || got.Violations[0].Implied || got.Violations[0].Line != 1 {
		t.Fatalf("written import of app not a violation: %+v", got)
	}
}

func TestAllowOnlyDoesNotExemptContradictoryImpliedRecords(t *testing.T) {
	rules, err := boundaries.ParseRules(strings.NewReader(`{"schema_version":1,"rules":[
		{"id":"domain-pure","from":["app/domain/**"],"allow_only":["app/domain/**"],"reason":"Pure."}]}`))
	if err != nil {
		t.Fatal(err)
	}
	base := deps.Edge{From: "app/domain/svc.py", Kind: deps.KindImport, Resolution: deps.ResolvedFile, To: "app/__init__.py",
		Provenance: deps.ProvenanceBuiltin, Implied: true}
	for name, mutate := range map[string]func(*deps.Edge){
		"written operand":      func(e *deps.Edge) { e.Raw = "x" },
		"written line":         func(e *deps.Edge) { e.Line = 1 },
		"not an initializer":   func(e *deps.Edge) { e.To = "other/mod.py" },
		"not an ancestor":      func(e *deps.Edge) { e.To = "other/__init__.py" },
		"sibling prefix":       func(e *deps.Edge) { e.To = "app/dom/__init__.py" },
		"wrong resolution":     func(e *deps.Edge) { e.Resolution = deps.ResolvedDirectory; e.To = "other" },
		"extension provenance": func(e *deps.Edge) { e.Provenance = deps.ProvenanceExtension },
		"root initializer":     func(e *deps.Edge) { e.To = "__init__.py" },
		"self edge":            func(e *deps.Edge) { e.To = "app/domain/svc.py" },
		"include kind":         func(e *deps.Edge) { e.Kind = deps.KindInclude },
		"embed kind":           func(e *deps.Edge) { e.Kind = deps.KindEmbed },
		"build-input kind":     func(e *deps.Edge) { e.Kind = deps.KindBuildInput },
		"exec kind":            func(e *deps.Edge) { e.Kind = deps.KindExec },
		"config-ref kind":      func(e *deps.Edge) { e.Kind = deps.KindConfigRef },
		"dot segment":          func(e *deps.Edge) { e.To = "app/./__init__.py" },
		"dot segment inner":    func(e *deps.Edge) { e.To = "app/domain/./__init__.py" },
		"dotdot segment":       func(e *deps.Edge) { e.To = "app/domain/../__init__.py" },
		"double slash":         func(e *deps.Edge) { e.To = "app//__init__.py" },
	} {
		t.Run(name, func(t *testing.T) {
			edge := base
			mutate(&edge)
			got := boundaries.EvaluateBoundaries(rules, []deps.FileDeps{{Path: "app/domain/svc.py", Measured: true, Complete: true, Edges: []deps.Edge{edge}}})
			if len(got) != 1 || got[0].Verdict == boundaries.VerdictClean {
				t.Fatalf("contradictory implied record read clean: %+v", got)
			}
		})
	}
	// A stub or a non-Python file never carries package membership, even with
	// no dialect named.
	for _, file := range []string{"app/domain/svc.pyi", "app/domain/svc.ts", "app/domain/svc"} {
		edge := base
		edge.From = file
		got := boundaries.EvaluateBoundaries(rules, []deps.FileDeps{{Path: file, Measured: true, Complete: true, Edges: []deps.Edge{edge}}})
		if len(got) != 1 || got[0].Verdict == boundaries.VerdictClean {
			t.Fatalf("%s: implied record read clean: %+v", file, got)
		}
	}
	// An initializer's implied edge to itself is no membership edge.
	const initFile = "app/domain/__init__.py"
	selfEdge := deps.Edge{From: initFile, To: initFile, Kind: deps.KindImport, Resolution: deps.ResolvedFile, Provenance: deps.ProvenanceBuiltin, Implied: true}
	if got := boundaries.EvaluateBoundaries(rules, []deps.FileDeps{{Path: initFile, Measured: true, Complete: true, Edges: []deps.Edge{selfEdge}}}); len(got) != 1 || got[0].Verdict == boundaries.VerdictClean {
		t.Fatalf("initializer self edge read clean: %+v", got)
	}
	// A Go file never carries package membership.
	goFile := deps.FileDeps{Path: "app/domain/svc.py", Dialect: "go", Measured: true, Complete: true, Edges: []deps.Edge{base}}
	if got := boundaries.EvaluateBoundaries(rules, []deps.FileDeps{goFile}); len(got) != 1 || got[0].Verdict == boundaries.VerdictClean {
		t.Fatalf("go-dialect implied record read clean: %+v", got)
	}
	// The valid implied-only record stays clean.
	got := boundaries.EvaluateBoundaries(rules, []deps.FileDeps{{Path: "app/domain/svc.py", Measured: true, Complete: true, Edges: []deps.Edge{base}}})
	if len(got) != 1 || got[0].Verdict != boundaries.VerdictClean {
		t.Fatalf("valid implied record: %+v", got)
	}
}
