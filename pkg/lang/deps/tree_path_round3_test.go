package deps_test

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// LX-63 round 3: a written Dockerfile operand outside the operand grammar
// reads unsupported-construct, whether it is a wildcard part or a literal
// that names no tracked path; matched entry names stay tree data.

func dockerLineCodes(f deps.FileDeps, line int) []deps.UnknownCode {
	var codes []deps.UnknownCode
	for _, u := range f.Unknowns {
		if u.Line == line {
			codes = append(codes, u.Code)
		}
	}
	return codes
}

func TestTreePathDockerWildcardPartKeepsOperandGrammar(t *testing.T) {
	repo := fstest.MapFS{
		"a(1)":              {},
		"(x)":               {},
		"#h":                {},
		"a1":                {},
		"site/[slug]/p.txt": {},
	}
	for _, operand := range []string{"a(*)", "[(]*", "#*", "{a,b}*"} {
		f := readDockerFixture(t, "Dockerfile", "FROM scratch\nCOPY "+operand+" /dst/\n", repo)
		for _, e := range f.Edges {
			if e.Kind == deps.KindBuildInput {
				t.Errorf("%s: wildcard outside the operand grammar read an edge: %+v", operand, e)
			}
		}
		if !slices.Contains(dockerLineCodes(f, 2), deps.UnknownUnsupportedConstruct) {
			t.Errorf("%s: unknowns = %+v, want unsupported-construct on line 2", operand, f.Unknowns)
		}
	}
	f := readDockerFixture(t, "Dockerfile", "FROM scratch\nCOPY site/*/p.txt .\n", repo)
	if len(f.Edges) == 0 || !slices.ContainsFunc(f.Edges, func(e deps.Edge) bool { return e.To == "site/[slug]/p.txt" }) {
		t.Errorf("site/*/p.txt did not reach site/[slug]/p.txt: %+v", f)
	}
}

func TestTreePathDockerLiteralOperandRefusedBeforeProbe(t *testing.T) {
	for _, present := range []bool{false, true} {
		repo := fstest.MapFS{"a1/keep.txt": {}}
		if present {
			repo["(x)"] = &fstest.MapFile{}
			repo["a1/(x)"] = &fstest.MapFile{}
		}
		for _, operand := range []string{"(x)", "a*/(x)"} {
			f := readDockerFixture(t, "Dockerfile", "FROM scratch\nCOPY "+operand+" .\n", repo)
			if !slices.Contains(dockerLineCodes(f, 2), deps.UnknownUnsupportedConstruct) {
				t.Errorf("%s (present=%v): unknowns = %+v, want unsupported-construct on line 2", operand, present, f.Unknowns)
			}
			for _, e := range f.Edges {
				if e.Kind == deps.KindBuildInput {
					t.Errorf("%s (present=%v): read an edge: %+v", operand, present, e)
				}
			}
		}
	}
}
