package iac_test

import (
	"go/constant"
	"go/types"
	"os"
	"reflect"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
	"golang.org/x/tools/go/packages"
)

// declaredUnknownCodes checks all compiled non-test files, including unexported
// reasons and inferred constants, so a new reason must have a ground.
func declaredUnknownCodes(t *testing.T) []iac.UnknownCode {
	t.Helper()
	pkgs, err := packages.Load(&packages.Config{Context: t.Context(), Mode: packages.LoadSyntax}, ".")
	if err != nil {
		t.Fatal(err)
	}
	if len(pkgs) != 1 {
		t.Fatalf("expected one package, got %d", len(pkgs))
	}
	if len(pkgs[0].Errors) != 0 {
		t.Fatal(pkgs[0].Errors)
	}
	scope := pkgs[0].Types.Scope()
	code := scope.Lookup("UnknownCode")
	if code == nil {
		t.Fatal("missing UnknownCode")
	}
	var out []iac.UnknownCode
	for _, name := range scope.Names() {
		c, ok := scope.Lookup(name).(*types.Const)
		if ok && types.Identical(c.Type(), code.Type()) {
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

func TestDeclaredUnknownCodesAcrossFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("GOWORK", "off")
	for path, data := range map[string]string{
		"go.mod":          "module example.org/fixture\n\ngo 1.24\n",
		"types.go":        "package iac\ntype UnknownCode string\nconst One UnknownCode = \"one\"\n",
		"new_reason.go":   "package iac\nconst two = UnknownCode(\"two\")\n",
		"control_test.go": "package iac\nconst TestCode UnknownCode = \"test only\"\n",
	} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if got := declaredUnknownCodes(t); !reflect.DeepEqual(got, []iac.UnknownCode{"one", "two"}) {
		t.Fatalf("declared %v", got)
	}
}
