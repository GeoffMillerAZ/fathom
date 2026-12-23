package iac_test

import (
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"reflect"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
)

// declaredUnknownCodes reads every UnknownCode constant from types.go, so a new reason fails the closure test until
// it has a ground.
func declaredUnknownCodes(t *testing.T) []iac.UnknownCode {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "types.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := (&types.Config{}).Check("iac", fset, []*ast.File{file}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out []iac.UnknownCode
	for _, name := range pkg.Scope().Names() {
		c, ok := pkg.Scope().Lookup(name).(*types.Const)
		if ok && c.Type() == pkg.Scope().Lookup("UnknownCode").Type() {
			out = append(out, iac.UnknownCode(constant.StringVal(c.Val())))
		}
	}
	return out
}

func record(path string, state coverage.State, grounds ...coverage.Code) iac.ResourceCoverage {
	return iac.ResourceCoverage{Path: path, Record: coverage.Record{
		Scope: coverage.ScopeFile, Family: iac.FamilyResources, State: state, Grounds: append([]coverage.Code{}, grounds...),
	}}
}

func TestProjectResourceCoverageMapsEveryUnknownReason(t *testing.T) {
	want := map[iac.UnknownCode]coverage.Code{
		iac.UnknownExpression:      coverage.CodeExpression,
		iac.UnknownSyntax:          coverage.CodeSyntaxError,
		iac.UnknownUnreadInput:     coverage.CodeUnreadInput,
		iac.UnknownUnboundCatalog:  coverage.CodeUnboundCatalog,
		iac.UnknownUnsupportedForm: coverage.CodeUnsupportedForm,
		iac.UnknownReadLimit:       coverage.CodeReadLimit,
	}
	declared := declaredUnknownCodes(t)
	if len(declared) != len(want) {
		t.Fatalf("declared reasons %v, mapped %d", declared, len(want))
	}
	for _, code := range append(declared, "not-a-reason") {
		ground, ok := want[code]
		state := coverage.Partial
		if !ok {
			if code != "not-a-reason" {
				t.Fatalf("reason %q has no ground", code)
			}
			ground, state = coverage.CodeUnrecognized, coverage.Unvouched
		}
		got := iac.ProjectResourceCoverage(&iac.ResourceSet{Evidence: iac.ReadEvidence{
			Read: []string{"a.tf"}, Unknowns: []iac.UnknownReason{{Code: code, Span: iac.Span{File: "a.tf"}}},
		}})
		if w := []iac.ResourceCoverage{record("a.tf", state, ground)}; !reflect.DeepEqual(got, w) {
			t.Errorf("%q: %+v, want %+v", code, got, w)
		}
	}
}

func TestProjectResourceCoverageGaps(t *testing.T) {
	read := func(paths ...string) iac.ReadEvidence { return iac.ReadEvidence{Read: paths} }
	unknownAttr := func(file string) []iac.Resource {
		return []iac.Resource{{Attrs: []iac.Attr{{Class: iac.ClassUnknown, Span: iac.Span{File: file}}}}}
	}
	for _, c := range []struct {
		name string
		set  *iac.ResourceSet
		want []iac.ResourceCoverage
	}{
		{"nil set", nil, []iac.ResourceCoverage{record("", coverage.Unvouched, coverage.CodeUnrecognized)}},
		{"no evidence", &iac.ResourceSet{}, []iac.ResourceCoverage{record("", coverage.Unvouched, coverage.CodeUnrecognized)}},
		{"complete", &iac.ResourceSet{Evidence: read("b.tf", "a.tf")},
			[]iac.ResourceCoverage{record("a.tf", coverage.Vouched), record("b.tf", coverage.Vouched)}},
		{"unread", &iac.ResourceSet{Evidence: iac.ReadEvidence{Unread: []string{"a.tf"}}},
			[]iac.ResourceCoverage{record("a.tf", coverage.Partial, coverage.CodeUnreadInput)}},
		{"unknown class", &iac.ResourceSet{Evidence: read("a.tf", "b.tf"), Resources: unknownAttr("b.tf")},
			[]iac.ResourceCoverage{record("a.tf", coverage.Vouched), record("b.tf", coverage.Partial, coverage.CodeUnsupportedForm)}},
		{"unplaced unknown class", &iac.ResourceSet{Evidence: read("a.tf", "b.tf"), Resources: unknownAttr("/x/b.tf")},
			[]iac.ResourceCoverage{record("a.tf", coverage.Partial, coverage.CodeUnsupportedForm), record("b.tf", coverage.Partial, coverage.CodeUnsupportedForm)}},
		{"dropped and unplaced syntax", &iac.ResourceSet{Evidence: read("a.tf"), SyntaxErrors: 1, Dropped: []iac.Dropped{{Name: "n"}}},
			[]iac.ResourceCoverage{record("a.tf", coverage.Partial, coverage.CodeDroppedEntry, coverage.CodeSyntaxError)}},
	} {
		if got := iac.ProjectResourceCoverage(c.set); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}
