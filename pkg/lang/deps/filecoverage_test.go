package deps

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
)

var coverageKinds = []Kind{KindBuildInput, KindConfigRef, KindEmbed, KindExec, KindImport, KindInclude}

// declaredUnknownCodes reads the UnknownCode constants of types.go, so a new code cannot be left out of a test.
func declaredUnknownCodes(t *testing.T) []UnknownCode {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "types.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var codes []UnknownCode
	for _, decl := range file.Decls {
		group, ok := decl.(*ast.GenDecl)
		if !ok || group.Tok != token.CONST {
			continue
		}
		for _, spec := range group.Specs {
			value := spec.(*ast.ValueSpec)
			kind, _ := value.Type.(*ast.Ident)
			typed := kind != nil && kind.Name == "UnknownCode"
			for i, name := range value.Names {
				if !typed {
					if strings.HasPrefix(name.Name, "Unknown") {
						t.Fatalf("%s is not declared as an UnknownCode", name.Name)
					}
					continue
				}
				literal, ok := value.Values[i].(*ast.BasicLit)
				if !ok {
					t.Fatalf("%s is not a string literal", name.Name)
				}
				code, err := strconv.Unquote(literal.Value)
				if err != nil {
					t.Fatal(err)
				}
				codes = append(codes, UnknownCode(code))
			}
		}
	}
	if len(codes) == 0 {
		t.Fatal("types.go declares no UnknownCode")
	}
	return codes
}

// demoted gives the record a kind reads when import would read state with grounds.
func demoted(kind coverage.Family, state coverage.State, grounds []coverage.Code) (coverage.State, []coverage.Code) {
	code := coverage.CodeUnmeasuredReader
	switch Kind(kind) {
	case KindImport:
		return state, grounds
	case KindExec:
		code = coverage.CodeUnsupportedConstruct
	}
	if state == coverage.Vouched {
		state = coverage.Partial
	}
	out := append(slices.Clone(grounds), code)
	slices.Sort(out)
	return state, slices.Compact(out)
}

// Every unknown code is one recognized ground of the same spelling.
func TestProjectFileCoverageClosure(t *testing.T) {
	for _, code := range declaredUnknownCodes(t) {
		if !validUnknownCode(code) {
			t.Fatalf("%q is not an unknown code", code)
		}
		for _, r := range ProjectFileCoverage(FileDeps{Unknowns: []Unknown{{Code: code}}}) {
			_, want := demoted(r.Family, coverage.Partial, []coverage.Code{coverage.Code(code)})
			if !slices.Equal(r.Grounds, want) || !slices.Contains(coverage.Codes(), coverage.Code(code)) {
				t.Errorf("%q gives grounds %q", code, r.Grounds)
			}
		}
	}
}

func TestProjectFileCoverageStates(t *testing.T) {
	for _, c := range []struct {
		name   string
		file   FileDeps
		states map[Kind]coverage.State
		ground []coverage.Code
	}{
		{"complete", FileDeps{Complete: true}, map[Kind]coverage.State{KindImport: coverage.Vouched, KindExec: coverage.Vouched}, []coverage.Code{}},
		// Each state above and below is the one a kind reads before its demotion.
		{"incomplete with no unknown", FileDeps{}, map[Kind]coverage.State{KindImport: coverage.Partial}, []coverage.Code{coverage.CodeIncomplete}},
		{"cannot-hide unknown", FileDeps{Unknowns: []Unknown{{Code: UnknownOutsideTree}}},
			map[Kind]coverage.State{KindImport: coverage.Vouched}, []coverage.Code{coverage.CodeOutsideTree}},
		{"repeated unknown", FileDeps{Unknowns: []Unknown{{Code: UnknownParseError}, {Code: UnknownParseError, Line: 2}}},
			map[Kind]coverage.State{KindImport: coverage.Partial}, []coverage.Code{coverage.CodeParseError}},
		{"unrecognized code", FileDeps{Unknowns: []Unknown{{Code: "seeded"}}},
			map[Kind]coverage.State{KindImport: coverage.Unvouched}, []coverage.Code{"seeded"}},
	} {
		got := ProjectFileCoverage(c.file)
		if len(got) != len(coverageKinds) {
			t.Fatalf("%s: %d records", c.name, len(got))
		}
		for i, r := range got {
			if r.Family != coverage.Family(coverageKinds[i]) || r.Scope != coverage.ScopeFile {
				t.Errorf("%s: record %d is %q %q", c.name, i, r.Family, r.Scope)
			}
			if state, ok := c.states[coverageKinds[i]]; ok {
				want, ground := demoted(r.Family, state, c.ground)
				if r.State != want || !slices.Equal(r.Grounds, ground) {
					t.Errorf("%s %s: %q %q, want %q %q", c.name, r.Family, r.State, r.Grounds, want, ground)
				}
			}
		}
	}
}

// A kind in CompleteKinds is independent of the unknowns. embed is complete here and still unmeasured.
func TestProjectFileCoverageCompleteKinds(t *testing.T) {
	file := FileDeps{CompleteKinds: []Kind{KindEmbed, KindImport}, Unknowns: []Unknown{{Code: UnknownMissingConfig}}}
	for _, r := range ProjectFileCoverage(file) {
		want := coverage.Partial
		if r.Family == coverage.Family(KindImport) {
			want = coverage.Vouched
		}
		if r.State != want || (want == coverage.Vouched) != (len(r.Grounds) == 0) || r.Grounds == nil {
			t.Errorf("%s: %q %q", r.Family, r.State, r.Grounds)
		}
	}
}

// A skip, a stop and a syntax error of an engine read reach the records, even on a file with no unknown.
func TestProjectFileCoverageEngine(t *testing.T) {
	for _, c := range []struct {
		got    lang.Result
		state  coverage.State
		ground []coverage.Code
	}{
		{lang.Result{}, coverage.Vouched, []coverage.Code{}},
		{lang.Result{SyntaxErrorCount: 1}, coverage.Partial, []coverage.Code{coverage.CodeSyntaxError}},
		{lang.Result{Skipped: lang.SkipOversize}, coverage.Unvouched, []coverage.Code{coverage.CodeOversize}},
		{lang.Result{Incomplete: true, Stop: string(coverage.CodeParseDeadline)}, coverage.Partial,
			[]coverage.Code{coverage.CodeIncomplete, coverage.CodeParseDeadline}},
	} {
		file := FileDeps{Complete: true, engineGrounds: engineGrounds(c.got, nil)}
		for _, r := range ProjectFileCoverage(file) {
			state, ground := demoted(r.Family, c.state, c.ground)
			if r.State != state || !slices.Equal(r.Grounds, ground) {
				t.Errorf("%+v %s: %q %q, want %q %q", c.got, r.Family, r.State, r.Grounds, state, ground)
			}
		}
	}
}

// Syntax errors can be reported without Incomplete. Their parse-error unknown
// survives a FileDeps wire round trip even though detailed engine grounds do not.
func TestPackSyntaxErrorWithoutIncomplete(t *testing.T) {
	f := newResult("file.task.json", "task-spec")
	recordPackEngine(&f, lang.Result{SyntaxErrorCount: 1}, nil)
	f.Complete = len(f.Unknowns) == 0
	b, err := json.Marshal(f.FileDeps)
	if err != nil {
		t.Fatal(err)
	}
	var decoded FileDeps
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, r := range ProjectFileCoverage(decoded) {
		if r.Family == coverage.Family(KindImport) && (r.State != coverage.Partial || !slices.Contains(r.Grounds, coverage.CodeParseError)) {
			t.Fatalf("decoded import = %+v", r)
		}
	}
}

// Check every kind without using the demotion helper as an oracle.
func TestProjectFileCoverageBestCase(t *testing.T) {
	got := ProjectFileCoverage(FileDeps{Complete: true, CompleteKinds: coverageKinds})
	want := []coverage.Record{
		{Scope: "file", Family: "build-input", State: "partial", Grounds: []coverage.Code{"unmeasured-reader"}},
		{Scope: "file", Family: "config-ref", State: "partial", Grounds: []coverage.Code{"unmeasured-reader"}},
		{Scope: "file", Family: "embed", State: "partial", Grounds: []coverage.Code{"unmeasured-reader"}},
		{Scope: "file", Family: "exec", State: "partial", Grounds: []coverage.Code{"unsupported-construct"}},
		{Scope: "file", Family: "import", State: "vouched", Grounds: []coverage.Code{}},
		{Scope: "file", Family: "include", State: "partial", Grounds: []coverage.Code{"unmeasured-reader"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("complete input: got %+v, want %+v", got, want)
	}
}
