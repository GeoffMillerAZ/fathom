package coverage

import (
	"go/ast"
	"go/parser"
	"go/token"
	"math/rand/v2"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The wire strings are those pkg/lang, pkg/lang/deps and pkg/lang/iac write,
// spelled out so this leaf imports none of them.
func TestMeetCoverageEveryCode(t *testing.T) {
	const v, p, u = Vouched, Partial, Unvouched
	want := map[Code]State{
		// pkg/lang/deps unknown codes
		"dynamic-import": p, "computed-path": p, "unresolved-alias": p, "missing-config": p,
		"unbounded-glob": p, "unsupported-construct": p, "parse-error": p, "unmeasured-reader": p,
		"external-unpinned": p, "read-limit": p, "outside-tree": v, "config-extends-unread": p,
		// pkg/lang skip and stop reasons, Incomplete and syntax errors
		"binary": u, "oversize": u, "generated": u, "ambiguous": u, "unclassified": u,
		"not-linked": u, "busy": u, "read-deadline": u,
		"module-memory-limit": p, "parse-deadline": p, "incomplete": p, "syntax-error": p,
		// pkg/lang notes
		"extractor-error": p, "siblings-empty": p,
		// pkg/lang/iac unknown codes and read set
		"expression": p, "unread-input": p, "unbound-catalog": p, "unsupported-form": p, "dropped-entry": p,
		// deps CompleteKinds, and this package
		"kind-not-complete": p, "mixed-family": u, "unrecognized": u,
	}
	if got := Codes(); len(got) != len(want) || !slices.IsSorted(got) {
		t.Fatalf("Codes() has %d codes, sorted %v, want %d", len(got), slices.IsSorted(got), len(want))
	}
	for _, c := range Codes() {
		state, ok := want[c]
		if !ok {
			t.Errorf("%s: no expectation", c)
			continue
		}
		class := MayHide
		if state == Vouched {
			class = CannotHide
		}
		if c.Class() != class {
			t.Errorf("%s: class %s, want %s", c, c.Class(), class)
		}
		in := Record{ScopeFile, "deps", Vouched, []Code{c}}
		if got := MeetCoverage(in, in); got.State != state || !slices.Equal(got.Grounds, []Code{c}) {
			t.Errorf("%s: got %s %v, want %s", c, got.State, got.Grounds, state)
		}
	}
}

// Every gap constant the readers declare has a code. The source is parsed, so this package imports none of them.
func TestMeetCoverageHasEveryReaderConstant(t *testing.T) {
	for _, src := range []struct {
		file, group string
		in          func(name, typ string) bool
	}{
		{"../types.go", "skip", func(name, _ string) bool { return strings.HasPrefix(name, "Skip") }},
		{"../types.go", "stop", func(name, _ string) bool { return strings.HasPrefix(name, "Stop") }},
		{"../deps/types.go", "deps unknown", func(_, typ string) bool { return typ == "UnknownCode" }},
		{"../iac/types.go", "iac unknown", func(_, typ string) bool { return typ == "UnknownCode" }},
	} {
		file, err := parser.ParseFile(token.NewFileSet(), src.file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		ast.Inspect(file, func(n ast.Node) bool {
			spec, ok := n.(*ast.ValueSpec)
			if !ok {
				return true
			}
			typ := ""
			if id, ok := spec.Type.(*ast.Ident); ok {
				typ = id.Name
			}
			for i, name := range spec.Names {
				if !name.IsExported() || !src.in(name.Name, typ) {
					continue
				}
				lit, ok := spec.Values[i].(*ast.BasicLit)
				if !ok {
					t.Fatalf("%s: %s is not a literal", src.file, name.Name)
				}
				value, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatal(err)
				}
				found++
				if !slices.Contains(Codes(), Code(value)) {
					t.Errorf("%s: %s has no code", src.file, name.Name)
				}
			}
			return true
		})
		if found == 0 {
			t.Errorf("no %s constant read from %s", src.group, src.file)
		}
	}
}

func TestMeetCoverageUnrecognizedReadsWeakest(t *testing.T) {
	clean := Record{ScopeFile, "deps", Vouched, nil}
	seeded := Code("seeded-unknown-code")
	if seeded.Class() != MayHide {
		t.Fatalf("class %s", seeded.Class())
	}
	for name, in := range map[string]Record{
		"code":   {ScopeFile, "deps", Vouched, []Code{seeded}},
		"state":  {ScopeFile, "deps", "sure", nil},
		"scope":  {"repo", "deps", Vouched, nil},
		"family": {ScopeFile, "", Vouched, nil},
		"zero":   {},
	} {
		if got := MeetCoverage(in, in); got.State != Unvouched {
			t.Errorf("%s: %s", name, got.State)
		}
		if got := MeetCoverage(clean, in); got.State != Unvouched {
			t.Errorf("%s met with a clean record: %s", name, got.State)
		}
	}
}

func TestMeetCoverageScopeAndFamily(t *testing.T) {
	a := Record{ScopeFile, "deps", Vouched, nil}
	got := MeetCoverage(a, Record{ScopeTree, "deps", Vouched, nil})
	if want := (Record{ScopeTree, "deps", Vouched, []Code{}}); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
	got = MeetCoverage(a, Record{ScopeUnit, "facts", Vouched, nil})
	if want := (Record{ScopeUnit, "", Unvouched, []Code{CodeMixedFamily}}); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestMeetCoverageNotes(t *testing.T) {
	for text, want := range map[string]Code{
		"busy: 4 reads":                   CodeBusy,
		"read-deadline: the read":         CodeReadDeadline,
		"incomplete: line 3":              CodeIncomplete,
		"extractor error: line 3":         CodeExtractorError,
		"siblings-empty: this file's":     CodeSiblingsEmpty,
		"seeded: a note no reader writes": CodeUnrecognized,
		"incomplete":                      CodeUnrecognized,
		"external-unpinned: not a note":   CodeUnrecognized,
		"expression at line 7":            CodeExpression,
		"expression":                      CodeUnrecognized,
		"":                                CodeUnrecognized,
	} {
		if got := ReadNote(text); got != (Note{want, text}) {
			t.Errorf("ReadNote(%q) = %+v, want %s", text, got, want)
		}
	}
}

func TestMeetCoverageProperties(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	codes := append(Codes(), "seeded-unknown-code")
	pick := func(n int) int { return r.IntN(n) }
	draw := func() Record {
		rec := Record{
			[]Scope{ScopeFile, ScopeUnit, ScopeTree, "bad"}[pick(4)],
			[]Family{"deps", "deps", "facts", ""}[pick(4)],
			[]State{Vouched, Vouched, Partial, Unvouched, "bad"}[pick(5)],
			nil,
		}
		for range pick(3) {
			rec.Grounds = append(rec.Grounds, codes[pick(len(codes))])
		}
		return rec
	}
	rank := map[State]int{Unvouched: 0, Partial: 1, Vouched: 2}
	// below says a claims no more than b.
	below := func(a, b Record) bool {
		return rank[a.State] <= rank[b.State] &&
			!slices.ContainsFunc(b.Grounds, func(c Code) bool { return !slices.Contains(a.Grounds, c) })
	}
	for i := range 20000 {
		a, b, c := draw(), draw(), draw()
		ab := MeetCoverage(a, b)
		na, nb := MeetCoverage(a, a), MeetCoverage(b, b)
		switch {
		case !reflect.DeepEqual(ab, MeetCoverage(b, a)):
			t.Fatalf("%d: not commutative: %+v %+v", i, a, b)
		case !reflect.DeepEqual(MeetCoverage(ab, c), MeetCoverage(a, MeetCoverage(b, c))):
			t.Fatalf("%d: not associative: %+v %+v %+v", i, a, b, c)
		case !reflect.DeepEqual(na, MeetCoverage(na, na)) || !reflect.DeepEqual(ab, MeetCoverage(ab, a)):
			t.Fatalf("%d: not idempotent: %+v %+v", i, a, b)
		case !below(ab, na) || !below(ab, nb) || rank[na.State] > rank[a.State] && a.State != "bad":
			t.Fatalf("%d: meet raised coverage: %+v %+v gave %+v", i, a, b, ab)
		case !below(MeetCoverage(ab, c), MeetCoverage(a, c)):
			t.Fatalf("%d: not monotone: %+v %+v %+v", i, a, b, c)
		}
	}
}
