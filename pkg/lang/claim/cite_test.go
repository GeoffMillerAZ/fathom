package claim_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/claim"
	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
)

const twin = "v1:sha256:0123456789abcdef"

func record(family coverage.Family, state coverage.State, grounds ...coverage.Code) coverage.Record {
	return coverage.Record{Scope: coverage.ScopeFile, Family: family, State: state, Grounds: grounds}
}

// source is a file with symbols f (lines 3 to 5), g (line 7) and two h, and arcs to a file and a directory.
func source(records ...coverage.Record) claim.File {
	return claim.File{
		Path: "a.go",
		Result: lang.Result{Dialect: "go", Symbols: []lang.Symbol{
			{Key: "m.f", Canonical: "function", Line: 3, EndLine: 5, SignatureFingerprint: twin},
			{Key: "m.g", Canonical: "function", Line: 7},
			{Key: "m.h", Canonical: "function", Line: 9, EndLine: 9},
			{Key: "m.h", Canonical: "function", Line: 10, EndLine: 10},
			{Key: "m.route", Line: 12, EndLine: 12},
		}},
		Arcs:     []claim.Arc{{To: "lib/b.go", Line: 1}, {To: "dir", Line: 2}, {To: "init.go", Implied: true}, {To: "go:fmt", Line: 2}},
		Coverage: records,
	}
}

// seeded holds claims with the answer a full read gives them.
var seeded = []struct {
	claim  claim.Claim
	answer claim.Answer
	ground claim.Ground
}{
	{claim.Claim{Kind: claim.Defines, Subject: "a.go#m.f"}, claim.Yes, claim.GroundSymbol},
	{claim.Claim{Kind: claim.Defines, Subject: "a.go#m.f~0123456789ab"}, claim.Yes, claim.GroundSymbol},
	{claim.Claim{Kind: claim.Defines, Subject: "a.go#m.h"}, claim.Yes, claim.GroundSymbol},
	{claim.Claim{Kind: claim.Encloses, Subject: "a.go#m.f", Line: 5}, claim.Yes, claim.GroundSymbol},
	{claim.Claim{Kind: claim.Imports, Subject: "a.go", Target: "lib/b.go"}, claim.Yes, claim.GroundArc},
	{claim.Claim{Kind: claim.Imports, Subject: "a.go", Target: "dir"}, claim.Yes, claim.GroundArc},
	{claim.Claim{Kind: claim.Imports, Subject: "a.go", Target: "go:fmt"}, claim.Yes, claim.GroundArc},

	{claim.Claim{Kind: claim.Defines, Subject: "a.go#m.gone"}, claim.No, claim.GroundAbsent},
	{claim.Claim{Kind: claim.Defines, Subject: "a.go#m.f~ffffffffffff"}, claim.No, claim.GroundAbsent},
	{claim.Claim{Kind: claim.Encloses, Subject: "a.go#m.f", Line: 6}, claim.No, claim.GroundAbsent},
	{claim.Claim{Kind: claim.Encloses, Subject: "a.go#m.gone", Line: 4}, claim.No, claim.GroundAbsent},
	{claim.Claim{Kind: claim.Imports, Subject: "a.go", Target: "lib/c.go"}, claim.No, claim.GroundAbsent},

	{claim.Claim{Kind: claim.Defines, Subject: "a.go#m.g~ffffffffffff"}, claim.Unknown, claim.GroundFingerprintUnknown},
	{claim.Claim{Kind: claim.Defines, Subject: "a.go#m.route"}, claim.Unknown, claim.GroundNotADefinition},
	{claim.Claim{Kind: claim.Encloses, Subject: "a.go#m.g", Line: 7}, claim.Unknown, claim.GroundSpanUnknown},
	{claim.Claim{Kind: claim.Encloses, Subject: "a.go#m.h", Line: 9}, claim.Unknown, claim.GroundSeveralOfKey},
	{claim.Claim{Kind: claim.Imports, Subject: "a.go", Target: "dir/x.go"}, claim.Unknown, claim.GroundDirectoryArc},
	{claim.Claim{Kind: claim.Imports, Subject: "a.go", Target: "lib"}, claim.Unknown, claim.GroundDirectoryArc},
	{claim.Claim{Kind: claim.Imports, Subject: "a.go", Target: "init.go"}, claim.Unknown, claim.GroundImpliedArc},
	{claim.Claim{Kind: claim.Imports, Subject: "a.go", Target: "go:os"}, claim.Unknown, claim.GroundExternalTarget},
	{claim.Claim{Kind: claim.Imports, Subject: "gone.go", Target: "lib/b.go"}, claim.Unknown, claim.GroundUnreadFile},
}

func family(k claim.Kind) coverage.Family {
	if k == claim.Imports {
		return claim.FamilyImports
	}
	return claim.FamilySymbols
}

func cite(t *testing.T, c claim.Claim, f claim.File) claim.Cited {
	t.Helper()
	got, err := claim.CiteClaims([]claim.Claim{c}, []claim.File{f})
	if err != nil || len(got) != 1 {
		t.Fatalf("%+v: %d answers, %v", c, len(got), err)
	}
	return got[0]
}

func TestCiteClaimsAnswersUnderVouchedCoverage(t *testing.T) {
	f := source(record(claim.FamilySymbols, coverage.Vouched), record(claim.FamilyImports, coverage.Vouched))
	for _, s := range seeded {
		if got := cite(t, s.claim, f); got.Answer != s.answer || got.Ground != s.ground {
			t.Errorf("%+v reads %s %s, want %s %s", s.claim, got.Answer, got.Ground, s.answer, s.ground)
		}
	}
}

// Every state and every ground code, alone, for every seeded claim. A claim seeded false never reads yes, and
// none reads no unless the record that answers it is vouched.
func TestCiteClaimsNeverAnswersNoUnderUnvouchedCoverage(t *testing.T) {
	nos := 0
	for _, s := range seeded {
		fam := family(s.claim.Kind)
		cases := [][]coverage.Record{nil, {record("other", coverage.Vouched)}, {record(fam, "")}, {record(fam, coverage.Vouched, "no-such-code")}}
		for _, state := range []coverage.State{coverage.Vouched, coverage.Partial, coverage.Unvouched} {
			cases = append(cases, []coverage.Record{record(fam, state)}, []coverage.Record{record(fam, coverage.Vouched), record(fam, state)})
			for _, code := range coverage.Codes() {
				cases = append(cases, []coverage.Record{record(fam, state, code)})
			}
		}
		for _, records := range cases {
			got := cite(t, s.claim, source(records...))
			vouched := len(records) > 0
			for _, r := range records {
				vouched = vouched && r.Family == fam && coverage.MeetCoverage(r, r).State == coverage.Vouched
			}
			if got.Answer == claim.No {
				nos++
				if !vouched || got.Coverage.State != coverage.Vouched {
					t.Errorf("%+v reads no under %+v", s.claim, records)
				}
			}
			if got.Answer == claim.Yes && s.answer != claim.Yes {
				t.Errorf("%+v is seeded %s and reads yes under %+v", s.claim, s.answer, records)
			}
			if got.Answer == claim.No && s.answer != claim.No {
				t.Errorf("%+v is seeded %s and reads no under %+v", s.claim, s.answer, records)
			}
		}
	}
	if nos == 0 {
		t.Fatal("no claim read no, so the property was not exercised")
	}
}

// What the reader says of its own read holds, whatever record the caller gives.
func TestCiteClaimsHoldsSymbolsToTheRead(t *testing.T) {
	for name, change := range map[string]func(*lang.Result){
		"skipped":    func(r *lang.Result) { r.Skipped = "generated" },
		"incomplete": func(r *lang.Result) { r.Incomplete = true },
		"stop":       func(r *lang.Result) { r.Stop = "parse-deadline" },
		"syntax":     func(r *lang.Result) { r.SyntaxErrorCount = 1 },
		"dialect":    func(r *lang.Result) { r.Dialect = "ada" },
	} {
		f := source(record(claim.FamilySymbols, coverage.Vouched))
		change(&f.Result)
		for _, s := range seeded {
			if s.claim.Kind != claim.Imports {
				if got := cite(t, s.claim, f); got.Answer != claim.Unknown {
					t.Errorf("%s: %+v reads %s", name, s.claim, got.Answer)
				}
			}
		}
	}
	if got := claim.SymbolCoverage(source().Result); got.State == coverage.Vouched {
		t.Errorf("symbols read %+v, and no reading vouches for them", got)
	}
}

// An import that the reader saw and could not name hides an external target and no tracked file.
func TestCiteClaimsExternalTargets(t *testing.T) {
	c := claim.Claim{Kind: claim.Imports, Subject: "a.go", Target: "pypi:numpy"}
	f := claim.File{Path: "a.go", Coverage: []coverage.Record{record(claim.FamilyImports, coverage.Vouched)}}
	if got := cite(t, c, f); got.Answer != claim.No {
		t.Errorf("a file with no import reads %s %s", got.Answer, got.Ground)
	}
	f.Coverage = []coverage.Record{record(claim.FamilyImports, coverage.Vouched, coverage.CodeOutsideTree)}
	if got := cite(t, c, f); got.Answer != claim.Unknown || got.Ground != claim.GroundExternalTarget {
		t.Errorf("an import from outside the tree reads %s %s", got.Answer, got.Ground)
	}
	c.Target = "lib/c.py"
	if got := cite(t, c, f); got.Answer != claim.No {
		t.Errorf("a tracked target reads %s %s", got.Answer, got.Ground)
	}
	f.Arcs = []claim.Arc{{Line: 1}}
	if got := cite(t, c, f); got.Answer != claim.Unknown || got.Ground != claim.GroundUnresolvedArc {
		t.Errorf("an arc with no target reads %s %s", got.Answer, got.Ground)
	}
}

func TestCiteClaimsSortsAndRefuses(t *testing.T) {
	var claims []claim.Claim
	for _, s := range seeded {
		claims = append(claims, s.claim)
	}
	files := []claim.File{source(record(claim.FamilyImports, coverage.Vouched))}
	want, err := claim.CiteClaims(claims, files)
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(claims)
	got, err := claim.CiteClaims(append(claims, claims[0]), files)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("the answers depend on the order of the claims: %v", err)
	}
	for _, bad := range []claim.Claim{
		{},
		{Kind: "calls", Subject: "a.go#f"},
		{Kind: claim.Defines, Subject: "a.go"},
		{Kind: claim.Defines, Subject: "a.go#"},
		{Kind: claim.Defines, Subject: "#f"},
		{Kind: claim.Defines, Subject: "a.go#f#g"},
		{Kind: claim.Defines, Subject: "a%20.go#f"},
		{Kind: claim.Defines, Subject: "../a.go#f"},
		{Kind: claim.Defines, Subject: "a.go#f", Line: 1},
		{Kind: claim.Encloses, Subject: "a.go#f"},
		{Kind: claim.Encloses, Subject: "a.go#f", Line: 1, Target: "x"},
		{Kind: claim.Imports, Subject: "a.go"},
		{Kind: claim.Imports, Subject: "/a.go", Target: "b.go"},
		{Kind: claim.Imports, Subject: "a.go", Target: "./b.go"},
		{Kind: claim.Imports, Subject: "a.go", Target: "b.go", Line: 1},
	} {
		if _, err := claim.CiteClaims([]claim.Claim{bad}, nil); err == nil {
			t.Errorf("%+v was accepted", bad)
		}
	}
	if _, err := claim.CiteClaims(nil, []claim.File{{Path: "a.go"}, {Path: "a.go"}}); err == nil {
		t.Error("a file given twice was accepted")
	}
}
