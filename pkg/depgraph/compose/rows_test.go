package compose

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
)

func graphRowsOf(t *testing.T, a GraphAnswer) string {
	t.Helper()
	var buf, again bytes.Buffer
	if err := WriteGraphRows(&buf, a); err != nil {
		t.Fatal(err)
	}
	if err := WriteGraphRows(&again, a); err != nil {
		t.Fatal(err)
	}
	if buf.String() != again.String() {
		t.Fatal("a rerun is not byte-equal")
	}
	return buf.String()
}

func TestWriteGraphRows(t *testing.T) {
	got := graphRowsOf(t, GraphAnswer{
		SchemaVersion: 1, Kinds: []string{"deps"},
		Nodes: []NodeOut{{ID: "a", Kind: "file", Path: "a"}},
		Arcs:  []ArcOut{{From: "a", To: "a", Kind: "import", Line: 1}},
		Stoppers: []StopperOut{{ID: "a", Class: "may", Stops: []StopOut{
			{Code: "dynamic-import", Line: 2, Inward: true}, {Code: "parse-error", Line: 3},
		}}},
	})
	want := `{"row":"header","rows_version":1,"schema_version":1,"reverse":false,"depth":0,"kinds":["deps"],"deps_kinds":[],"trusted":[],"schema":"closure-rows","tier":"provisional"}
{"row":"node","i":0,"id":"a","kind":"file","path":"a","key":"","name":"","depth":0}
{"row":"arc","i":0,"from":"a","to":"a","kind":"import","detail":"","line":1}
{"row":"stopper","i":0,"id":"a","class":"may","code":"dynamic-import","line":2,"reason":"","inward":true}
{"row":"stopper","i":1,"id":"a","class":"may","code":"parse-error","line":3,"reason":"","inward":false}
{"row":"coverage","i":0,"scope":"tree","family":"closure","state":"partial","grounds":["dynamic-import","incomplete","parse-error","unmeasured-reader"],"complete":false,"tree_complete":false,"depth_cut":false}
`
	if got != want {
		t.Errorf("rows:\n%s\nwant:\n%s", got, want)
	}
}

func TestWriteGraphRowsCoverageState(t *testing.T) {
	stop := func(code string) []StopperOut {
		return []StopperOut{{ID: "a", Stops: []StopOut{{Code: code}}}}
	}
	for _, c := range []struct {
		name  string
		a     GraphAnswer
		state string
	}{
		{"complete", GraphAnswer{Complete: true}, "vouched"},
		{"depth cut", GraphAnswer{Complete: true, DepthCut: true}, "partial"},
		{"outside tree", GraphAnswer{Stoppers: stop("outside-tree")}, "partial"},
		{"unknown code", GraphAnswer{Stoppers: stop("no-such-code")}, "unvouched"},
	} {
		if got := graphRowsOf(t, c.a); !strings.Contains(got, `"state":"`+c.state+`"`) {
			t.Errorf("%s: want state %s:\n%s", c.name, c.state, got)
		}
	}
}

func TestGraphCoverageFollowsReaderLimits(t *testing.T) {
	for _, tc := range []struct {
		name        string
		kinds, deps []string
		state       string
		grounds     []coverage.Code
	}{
		{"import", []string{"deps"}, []string{"import"}, "vouched", []coverage.Code{}},
		{"default", []string{"deps"}, nil, "partial", []coverage.Code{"unmeasured-reader"}},
		{"build", []string{"deps"}, []string{"build-input"}, "partial", []coverage.Code{"unmeasured-reader"}},
		{"config", []string{"deps"}, []string{"config-ref"}, "partial", []coverage.Code{"unmeasured-reader"}},
		{"include", []string{"deps"}, []string{"include"}, "partial", []coverage.Code{"unmeasured-reader"}},
		{"embed", []string{"deps"}, []string{"embed"}, "partial", []coverage.Code{"unmeasured-reader"}},
		{"exec", []string{"deps"}, []string{"exec"}, "partial", []coverage.Code{"unsupported-construct"}},
		{"combined", []string{"deps"}, []string{"exec", "import", "embed", "include"}, "partial", []coverage.Code{"unmeasured-reader", "unsupported-construct"}},
		{"new kind", []string{"deps"}, []string{"future"}, "unvouched", []coverage.Code{"unrecognized"}},
		{"other feeder", []string{"deps", "links"}, []string{"import"}, "partial", []coverage.Code{"unmeasured-reader"}},
	} {
		r := graphCoverage(GraphAnswer{Complete: true, TreeComplete: true, Kinds: tc.kinds, DepsKinds: tc.deps})
		if string(r.State) != tc.state || !slices.Equal(r.Grounds, tc.grounds) || r.Family != "closure" || r.Scope != "tree" {
			t.Errorf("%s: got %+v, want %s %v", tc.name, r, tc.state, tc.grounds)
		}
	}
}
