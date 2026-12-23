package main

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The verbs print tree_complete beside complete, each stopper's class, and the
// DOT picture a tree_complete comment line after deps_kinds.
func TestGraphVerbsReportTreeComplete(t *testing.T) {
	type doc struct {
		Complete     bool `json:"complete"`
		TreeComplete bool `json:"tree_complete"`
		Stoppers     []struct {
			ID    string `json:"id"`
			Class string `json:"class"`
		} `json:"stoppers"`
	}
	for _, c := range []struct {
		args           []string
		complete, tree bool
	}{
		{[]string{"closure", "-root", tsconfigRoot, "-deps-kinds", "import", "src/a.ts"}, true, true},
		{[]string{"closure", "-root", tsconfigRoot, "-reverse", "src/b.ts"}, false, false},
		{[]string{"cycles", "-root", tsconfigRoot}, false, false},
		{[]string{"paths", "-root", tsconfigRoot, "-deps-kinds", "import", "src/a.ts", "src/b.ts"}, true, true},
	} {
		out, errw, code := runGraph(t, c.args...)
		if code != 0 {
			t.Fatalf("%v: exit %d: %s", c.args, code, errw)
		}
		var d doc
		if err := json.Unmarshal([]byte(out), &d); err != nil {
			t.Fatal(err)
		}
		if d.Complete != c.complete || d.TreeComplete != c.tree {
			t.Errorf("%v: complete %v tree_complete %v, want %v %v", c.args, d.Complete, d.TreeComplete, c.complete, c.tree)
		}
		for _, s := range d.Stoppers {
			if s.Class != "may" {
				t.Errorf("%v: stopper %s class %q, want may", c.args, s.ID, s.Class)
			}
		}
	}
	out, _, _ := runGraph(t, "closure", "-root", tsconfigRoot, "-format", "dot", "-deps-kinds", "import", "src/a.ts")
	if !strings.HasPrefix(out, "// deps_kinds=import\n// tree_complete=true\n// complete=true") {
		t.Errorf("DOT header: %q", strings.SplitN(out, "\n", 4))
	}
	if err := checkDOT(out); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// K405 and the Q2 differential, through the CLI over the outside-tree fixture
// (b.py imports a.py; each imports only names the Python reader proved outside
// the tree). The scalar answer of every verb is the one commit 1 (complete_kinds
// certification alone) gives: complete and each stopper's stops, inward flags
// included, are pinned from that commit's binary. In particular a reverse
// closure and a cycle search still stop on an outside-tree stop (F28-R3 and
// F33-R2 keep the scalar answers apart from F31-R4). The F40-R4 table class
// (outside-tree cannot) reaches only tree_complete and each stopper's class:
// every answer here reads tree_complete true and every stopper cannot. The
// goldens graph-closure-outsidetree.json, .dot and graph-paths-outsidetree.json
// pin the forward bytes.
func TestGraphVerbsOutsideTreeScalarEqualsCommitOne(t *testing.T) {
	type doc struct {
		Complete     bool  `json:"complete"`
		TreeComplete *bool `json:"tree_complete"`
		Stoppers     []struct {
			ID    string `json:"id"`
			Class string `json:"class"`
			Stops []struct {
				Code   string `json:"code"`
				Line   int    `json:"line"`
				Inward bool   `json:"inward"`
			} `json:"stops"`
		} `json:"stoppers"`
	}
	// Each stopper is written id=code:line:inward, stops in output order.
	a, b := "f:a.py=outside-tree:1:true", "f:b.py=outside-tree:2:true"
	for _, c := range []struct {
		args     []string
		complete bool     // commit 1
		stoppers []string // commit 1
	}{
		{[]string{"closure", "-root", outsideTreeRoot, "b.py"}, false, []string{a, b}},
		{[]string{"closure", "-root", outsideTreeRoot, "a.py"}, false, []string{a}},
		{[]string{"closure", "-root", outsideTreeRoot, "-reverse", "a.py"}, true, nil},
		{[]string{"closure", "-root", outsideTreeRoot, "-reverse", "b.py"}, false, []string{a}},
		{[]string{"closure", "-root", outsideTreeRoot, "-reverse", "-depth", "1", "b.py"}, false, []string{a}},
		{[]string{"cycles", "-root", outsideTreeRoot}, false, []string{a, b}},
		{[]string{"paths", "-root", outsideTreeRoot, "b.py", "a.py"}, false, []string{a, b}},
		{[]string{"paths", "-root", outsideTreeRoot, "a.py", "b.py"}, false, []string{a}},
	} {
		out, errw, code := runGraph(t, c.args...)
		if code != 0 {
			t.Fatalf("%v: exit %d: %s", c.args, code, errw)
		}
		var d doc
		if err := json.Unmarshal([]byte(out), &d); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, s := range d.Stoppers {
			var stops []string
			for _, st := range s.Stops {
				stops = append(stops, st.Code+":"+strconv.Itoa(st.Line)+":"+strconv.FormatBool(st.Inward))
			}
			got = append(got, s.ID+"="+strings.Join(stops, ","))
			if s.Class != "cannot" {
				t.Errorf("%v: stopper %s class %q, want cannot (F40-R4)", c.args, s.ID, s.Class)
			}
		}
		if d.Complete != c.complete || !slices.Equal(got, c.stoppers) {
			t.Errorf("%v: complete %v stoppers %v, want commit 1's %v %v", c.args, d.Complete, got, c.complete, c.stoppers)
		}
		if d.TreeComplete == nil || !*d.TreeComplete {
			t.Errorf("%v: tree_complete %v, want true (every stopper cannot)", c.args, d.TreeComplete)
		}
	}
	out, _, _ := runGraph(t, "closure", "-root", outsideTreeRoot, "-format", "dot", "b.py")
	if !strings.Contains(out, "// tree_complete=true\n// complete=false") {
		t.Errorf("DOT header: %q", strings.SplitN(out, "\n", 4))
	}
}

// K422: LX-56 gives a Python file implied import arcs to its own package
// initializers. The graph follows them as ordinary import arcs, so a parent
// initializer's inward stop reaches every member's forward closure: the member
// reads neither complete nor tree complete although its own only stop is the
// cannot-classed outside-tree. The reverse closure of the initializer holds the
// package's members and is complete.
func TestGraphFollowsImpliedInitializerArcs(t *testing.T) {
	root := filepath.Join("testdata", "graph-pyinit")
	type doc struct {
		Nodes []struct {
			ID string `json:"id"`
		} `json:"nodes"`
		Arcs []struct {
			From   string `json:"from"`
			To     string `json:"to"`
			Detail string `json:"detail"`
		} `json:"arcs"`
		Complete     bool `json:"complete"`
		TreeComplete bool `json:"tree_complete"`
		Stoppers     []struct {
			ID    string `json:"id"`
			Class string `json:"class"`
		} `json:"stoppers"`
	}
	read := func(args ...string) doc {
		t.Helper()
		out, errw, code := runGraph(t, args...)
		if code != 0 {
			t.Fatalf("%v: exit %d: %s", args, code, errw)
		}
		var d doc
		if err := json.Unmarshal([]byte(out), &d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	ids := func(d doc) []string {
		var s []string
		for _, n := range d.Nodes {
			s = append(s, n.ID)
		}
		return s
	}
	all := []string{"f:pkg/__init__.py", "f:pkg/sub/__init__.py", "f:pkg/sub/leaf.py"}
	fwd := read("closure", "-root", root, "pkg/sub/leaf.py")
	if got := ids(fwd); !slices.Equal(got, all) {
		t.Fatalf("forward closure nodes %v, want %v", got, all)
	}
	arcs := map[string]bool{}
	for _, a := range fwd.Arcs {
		arcs[a.From+" -> "+a.To+" "+a.Detail] = true
	}
	for _, want := range []string{"f:pkg/sub/leaf.py -> f:pkg/__init__.py import", "f:pkg/sub/leaf.py -> f:pkg/sub/__init__.py import",
		"f:pkg/sub/__init__.py -> f:pkg/__init__.py import"} {
		if !arcs[want] {
			t.Errorf("forward closure lacks the implied arc %s: %v", want, arcs)
		}
	}
	if fwd.Complete || fwd.TreeComplete {
		t.Errorf("forward closure: complete %v tree_complete %v, want false false (the parent initializer's dynamic import may name a tree file)",
			fwd.Complete, fwd.TreeComplete)
	}
	classes := map[string]string{}
	for _, s := range fwd.Stoppers {
		classes[s.ID] = s.Class
	}
	if classes["f:pkg/__init__.py"] != "may" || classes["f:pkg/sub/leaf.py"] != "cannot" {
		t.Errorf("forward stoppers %v, want pkg/__init__.py may and pkg/sub/leaf.py cannot", classes)
	}
	rev := read("closure", "-root", root, "-reverse", "pkg/__init__.py")
	if got := ids(rev); !slices.Equal(got, all) || !rev.Complete || !rev.TreeComplete {
		t.Errorf("reverse closure: nodes %v complete %v tree_complete %v, want %v true true", got, rev.Complete, rev.TreeComplete, all)
	}
}
