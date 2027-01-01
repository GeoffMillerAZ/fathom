package boundaries

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func reachRules(t *testing.T, body string) Rules {
	t.Helper()
	rules, err := ParseRules(strings.NewReader(`{"schema_version":2,"rules":[` + body + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	return rules
}

func reachFile(name string, complete bool, targets ...string) deps.FileDeps {
	f := deps.FileDeps{Path: name, Dialect: "typescript", Measured: true, Complete: complete}
	for i, to := range targets {
		res := deps.ResolvedFile
		if strings.Contains(to, ":") {
			res = deps.ResolvedExternal
		}
		f.Edges = append(f.Edges, deps.Edge{
			From: name, To: to, Kind: deps.KindImport, Resolution: res, Line: i + 1, Provenance: deps.ProvenanceBuiltin,
		})
	}
	return f
}

const reachDB = `{"id":"no-db","from":["ui/**"],"deny_reachable":["db/**","npm:pg"],"reason":"Layers."}`

func TestReachableRulesVersions(t *testing.T) {
	for name, doc := range map[string]string{
		"version 1":     `{"schema_version":1,"rules":[` + reachDB + `]}`,
		"version 3":     `{"schema_version":3,"rules":[` + reachDB + `]}`,
		"two verbs":     `{"schema_version":2,"rules":[{"id":"a","from":["a"],"deny":["b"],"deny_reachable":["b"],"reason":"r."}]}`,
		"empty targets": `{"schema_version":2,"rules":[{"id":"a","from":["a"],"deny_reachable":[],"reason":"r."}]}`,
	} {
		if _, err := ParseRules(strings.NewReader(doc)); !errors.Is(err, ErrRules) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	rules := reachRules(t, reachDB)
	if !rules.Reachable() {
		t.Fatal("Reachable() = false")
	}
	// The direct evaluator cannot judge a chain, so it never says clean.
	got := EvaluateBoundaries(rules, []deps.FileDeps{reachFile("ui/a.ts", true)})
	if len(got) != 1 || got[0].Verdict != VerdictUnverified || got[0].MatchedFiles != 1 {
		t.Fatalf("direct = %+v", got)
	}
}

func TestEvaluateReachable(t *testing.T) {
	rules := reachRules(t, reachDB+`,{"id":"direct","from":["ui/**"],"deny":["db/**"],"reason":"r."}`)
	files := []deps.FileDeps{
		reachFile("ui/long.ts", true, "lib/a.ts"),
		reachFile("ui/clean.ts", true, "lib/leaf.ts"),
		reachFile("ui/gap.ts", true, "lib/dyn.ts"),
		reachFile("ui/unread.ts", true, "lib/none.ts"),
		reachFile("lib/a.ts", true, "lib/b.ts", "lib/c.ts"),
		reachFile("lib/b.ts", true, "lib/c.ts"),
		reachFile("lib/c.ts", true, "db/conn.ts", "lib/a.ts"),
		reachFile("lib/leaf.ts", true, "npm:left"),
		reachFile("lib/dyn.ts", false),
		reachFile("db/conn.ts", true),
	}
	got := EvaluateReachable(rules, ImportTree{Files: files})
	if len(got) != 1 || got[0].ID != "no-db" || got[0].Verdict != VerdictViolated || got[0].MatchedFiles != 4 {
		t.Fatalf("got %+v", got)
	}
	wantChains := []Chain{{File: "ui/long.ts", Steps: []Step{
		{"ui/long.ts", 1, "lib/a.ts"}, {"lib/a.ts", 2, "lib/c.ts"}, {"lib/c.ts", 1, "db/conn.ts"},
	}}}
	if !reflect.DeepEqual(got[0].Chains, wantChains) {
		t.Errorf("chains = %+v", got[0].Chains)
	}
	if want := []string{"ui/gap.ts", "ui/unread.ts"}; !reflect.DeepEqual(got[0].Undecided, want) {
		t.Errorf("undecided = %v", got[0].Undecided)
	}
	var stoppers []string
	for _, u := range got[0].Unverified {
		stoppers = append(stoppers, u.Path)
	}
	if want := []string{"lib/dyn.ts", "lib/none.ts"}; !reflect.DeepEqual(stoppers, want) {
		t.Errorf("stoppers = %v", stoppers)
	}
	first, _ := json.Marshal(got)
	for i, j := 0, len(files)-1; i < j; i, j = i+1, j-1 {
		files[i], files[j] = files[j], files[i]
	}
	if again, _ := json.Marshal(EvaluateReachable(rules, ImportTree{Files: files})); string(again) != string(first) {
		t.Errorf("order changed output:\n%s\n%s", first, again)
	}
}

func TestEvaluateReachableScope(t *testing.T) {
	except := reachRules(t, `{"id":"x","from":["ui/**"],"deny_reachable":["db/**"],"except":[{"from":["ui/a.ts"],"to":["db/**"]}],"reason":"r."}`)
	files := []deps.FileDeps{
		reachFile("ui/a.ts", true, "lib/a.ts"), reachFile("ui/b.ts", true, "lib/a.ts"),
		reachFile("lib/a.ts", true, "db/conn.ts"), reachFile("db/conn.ts", true),
	}
	// The exception belongs to the start and target pair, not to lib/a.ts.
	got := EvaluateReachable(except, ImportTree{Files: files})[0]
	if len(got.Chains) != 1 || got.Chains[0].File != "ui/b.ts" || len(got.Undecided) != 0 {
		t.Fatalf("except: %+v", got)
	}
	got = EvaluateReachable(except, ImportTree{Files: files, Starts: []string{"ui/a.ts"}})[0]
	if got.Verdict != VerdictClean || got.MatchedFiles != 1 {
		t.Fatalf("starts: %+v", got)
	}
	got = EvaluateReachable(except, ImportTree{Files: files, Starts: []string{"ui/missing.ts"}})[0]
	if got.Verdict != VerdictUnverified || !reflect.DeepEqual(got.Undecided, []string{"ui/missing.ts"}) {
		t.Fatalf("missing start: %+v", got)
	}
	got = EvaluateReachable(except, ImportTree{Files: append(files, deps.FileDeps{Path: ""}), Starts: []string{"ui/a.ts"}})[0]
	if got.Verdict != VerdictUnverified {
		t.Fatalf("unknown scope: %+v", got)
	}
	if got := EvaluateReachable(except, ImportTree{})[0]; got.Verdict != VerdictUnverified {
		t.Fatalf("empty: %+v", got)
	}
}

func TestEvaluateReachableDirectories(t *testing.T) {
	rules := reachRules(t, `{"id":"x","from":["app/**"],"deny_reachable":["db/conn.go"],"reason":"r."}`)
	file := func(name, to string, res deps.Resolution) deps.FileDeps {
		f := deps.FileDeps{Path: name, Dialect: "go", Measured: true, Complete: true}
		if to != "" {
			f.Edges = []deps.Edge{{From: name, To: to, Kind: deps.KindImport, Resolution: res, Line: 3, Provenance: deps.ProvenanceBuiltin}}
		}
		return f
	}
	files := []deps.FileDeps{
		file("app/main.go", "mid", deps.ResolvedDirectory), file("mid/mid.go", "db", deps.ResolvedDirectory),
		file("db/conn.go", "", ""),
	}
	got := EvaluateReachable(rules, ImportTree{Files: files, Members: map[string][]string{"mid": {"mid/mid.go"}, "db": {"db/conn.go"}}})[0]
	want := []Step{{"app/main.go", 3, "mid/mid.go"}, {"mid/mid.go", 3, "db/conn.go"}}
	if len(got.Chains) != 1 || !reflect.DeepEqual(got.Chains[0].Steps, want) {
		t.Fatalf("members: %+v", got)
	}
	got = EvaluateReachable(rules, ImportTree{Files: files})[0]
	if got.Verdict != VerdictUnverified || len(got.Unverified) != 1 || got.Unverified[0].Path != "mid" {
		t.Fatalf("unexpanded: %+v", got)
	}
}

func TestEvaluateReachableUnpinned(t *testing.T) {
	gapped := func(name string, codes []deps.UnknownCode, targets ...string) deps.FileDeps {
		f := reachFile(name, false, targets...)
		for _, code := range codes {
			f.Unknowns = append(f.Unknowns, deps.Unknown{Code: code, Line: 1})
		}
		return f
	}
	unpinned := []deps.UnknownCode{deps.UnknownExternalUnpinned}
	files := []deps.FileDeps{
		gapped("ui/clean.ts", unpinned, "npm:left"),
		gapped("ui/dynamic.ts", []deps.UnknownCode{deps.UnknownExternalUnpinned, deps.UnknownDynamicImport}),
		gapped("ui/chain.ts", unpinned, "db/conn.ts"),
		reachFile("db/conn.ts", true),
	}
	got := EvaluateReachable(reachRules(t, reachDB), ImportTree{Files: files})
	if len(got) != 1 || len(got[0].Chains) != 1 || got[0].Chains[0].File != "ui/chain.ts" {
		t.Fatalf("got %+v", got)
	}
	if want := []string{"ui/dynamic.ts"}; !reflect.DeepEqual(got[0].Undecided, want) {
		t.Errorf("undecided = %v", got[0].Undecided)
	}
	if files[0].Complete || len(files[0].Unknowns) != 1 {
		t.Errorf("caller's records changed: %+v", files[0])
	}
}

func TestEvaluateReachableColonIsNotExternalEvidence(t *testing.T) {
	rules := reachRules(t, reachDB)
	source := reachFile("ui/a.ts", true, "npm:local")
	for _, res := range []deps.Resolution{deps.ResolvedFile, deps.ResolvedDirectory, deps.ResolvedExternal} {
		source.Edges[0].Resolution = res
		tree := ImportTree{Files: []deps.FileDeps{source}}
		got := EvaluateReachable(rules, tree)[0]
		if res == deps.ResolvedExternal {
			if got.Verdict != VerdictClean {
				t.Errorf("valid external target: %+v", got)
			}
		} else if got.Verdict != VerdictUnverified || !reflect.DeepEqual(got.Undecided, []string{source.Path}) ||
			len(got.Unverified) != 1 || got.Unverified[0].Path != source.Path {
			t.Errorf("unsafe %s target should stop at source: %+v", res, got)
		}
	}
}
