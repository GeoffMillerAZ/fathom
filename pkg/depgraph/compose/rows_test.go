package compose

import (
	"bytes"
	"strings"
	"testing"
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
{"row":"coverage","i":0,"scope":"tree","family":"closure","state":"partial","grounds":["dynamic-import","incomplete","parse-error"],"complete":false,"tree_complete":false,"depth_cut":false}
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
