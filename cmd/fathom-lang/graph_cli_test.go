package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

var graphRoot = filepath.Join("testdata", "graph")

func runGraph(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errw bytes.Buffer
	code = run(context.Background(), args, strings.NewReader(""), &out, &errw)
	return out.String(), errw.String(), code
}

// goldenCases are the graph verbs pinned by checked-in goldens. Regenerate
// deliberately: go test ./cmd/fathom-lang -run TestGraphVerbsGolden -args -update-golden
var goldenCases = []struct {
	golden string
	args   []string
	code   int
}{
	// main.go reaches lib/ (a directory), where the graph stops: the directory is not expanded.
	{"graph-closure.json", []string{"closure", "-root", graphRoot, "-trust-unmeasured", "go", "main.go"}, 0},
	{"graph-closure.dot", []string{"closure", "-root", graphRoot, "-trust-unmeasured", "go", "-format", "dot", "main.go"}, 0},
	{"graph-closure-reverse.json", []string{"closure", "-root", graphRoot, "-reverse", "-trust-unmeasured", "go", "lib/lib.go"}, 0},
	{"graph-closure-depth.json", []string{"closure", "-root", graphRoot, "-depth", "1", "ts/index.ts"}, 0},
	{"graph-closure-order.json", []string{"closure", "-root", graphRoot, "-kinds", "order", ".github/workflows/ci.yml#ci.test"}, 0},
	{"graph-cycles.json", []string{"cycles", "-root", graphRoot}, 0},
	{"graph-paths.json", []string{"paths", "-root", graphRoot, "py/c.py", "py/b.py"}, 0},
	{"graph-paths-none.json", []string{"paths", "-root", graphRoot, "ts/util.ts", "py/a.py"}, 0},
	// LX-40d (K405): b.py imports a.py, and each imports only names the Python
	// reader proved outside the tree (outside-tree, classed cannot): complete
	// false, tree_complete true, every stopper class cannot.
	{"graph-closure-outsidetree.json", []string{"closure", "-root", outsideTreeRoot, "b.py"}, 0},
	{"graph-closure-outsidetree.dot", []string{"closure", "-root", outsideTreeRoot, "-format", "dot", "b.py"}, 0},
	{"graph-paths-outsidetree.json", []string{"paths", "-root", outsideTreeRoot, "b.py", "a.py"}, 0},
}

var outsideTreeRoot = filepath.Join("testdata", "graph-outsidetree")

func TestGraphVerbsGolden(t *testing.T) {
	for _, c := range goldenCases {
		out, errw, code := runGraph(t, c.args...)
		if code != c.code {
			t.Fatalf("%v: exit %d, want %d: %s", c.args, code, c.code, errw)
		}
		checkGolden(t, c.golden, []byte(out))
	}
}

type graphDoc struct {
	SchemaVersion int  `json:"schema_version"`
	Complete      bool `json:"complete"`
	Found         bool `json:"found"`
	Nodes         []struct {
		ID    string `json:"id"`
		Depth int    `json:"depth"`
	} `json:"nodes"`
	Arcs []struct {
		From, To, Kind, Detail string
		Line                   int
	} `json:"arcs"`
	FilesRead int `json:"files_read"`
	Stoppers  []struct {
		ID    string `json:"id"`
		Stops []struct {
			Code   string `json:"code"`
			Inward bool   `json:"inward"`
		} `json:"stops"`
	} `json:"stoppers"`
	Components []struct {
		Nodes []string `json:"nodes"`
	} `json:"components"`
	Skipped []linkSkip `json:"skipped"`
}

func decodeGraph(t *testing.T, out string) graphDoc {
	t.Helper()
	var d graphDoc
	if err := json.Unmarshal([]byte(out), &d); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return d
}

func (d graphDoc) nodeIDs() []string {
	var ids []string
	for _, n := range d.Nodes {
		ids = append(ids, n.ID)
	}
	return ids
}

func (d graphDoc) stopCodes(id string) []string {
	var codes []string
	for _, s := range d.Stoppers {
		if s.ID == id {
			for _, st := range s.Stops {
				codes = append(codes, st.Code)
			}
		}
	}
	return codes
}

func TestClosureStopsAtDirectory(t *testing.T) {
	out, errw, code := runGraph(t, "closure", "-root", graphRoot, "-trust-unmeasured", "go", "main.go")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	if strings.Contains(out, "via_directory") {
		t.Error("no node may carry via_directory")
	}
	d := decodeGraph(t, out)
	ids := d.nodeIDs()
	if !slices.Contains(ids, "d:lib/") || slices.Contains(ids, "f:lib/lib.go") || slices.Contains(ids, "f:lib/lib_test.go") {
		t.Errorf("the closure must end at d:lib/ and not enter it: %v", ids)
	}
	if d.Complete || !slices.Contains(d.stopCodes("d:lib/"), "directory-dependency") {
		t.Errorf("forward closure through a directory must carry directory-dependency: complete=%v stoppers=%+v", d.Complete, d.Stoppers)
	}
	for _, s := range d.Stoppers {
		if s.ID != "d:lib/" {
			continue
		}
		for _, st := range s.Stops {
			if !st.Inward {
				t.Errorf("directory-dependency is class may: %+v", st)
			}
		}
	}
	// Reverse: a file directly inside a directory some edge names may be named
	// by the directory itself, so the answer is incomplete and says why.
	out, _, _ = runGraph(t, "closure", "-root", graphRoot, "-reverse", "-trust-unmeasured", "go", "lib/lib.go")
	if strings.Contains(out, "via_directory") {
		t.Error("no node may carry via_directory in reverse")
	}
	r := decodeGraph(t, out)
	if slices.Contains(r.nodeIDs(), "f:main.go") {
		t.Errorf("main.go must not be reached through an expansion: %v", r.nodeIDs())
	}
	if r.Complete || !slices.Contains(r.stopCodes("d:lib/"), "directory-dependency") {
		t.Errorf("reverse closure of a file in a named directory must carry directory-dependency: %+v", r.Stoppers)
	}
}

func TestClosureThroughUnknownIsIncompleteCLI(t *testing.T) {
	out, _, code := runGraph(t, "closure", "-root", graphRoot, "ts/index.ts")
	if code != 0 {
		t.Fatal(code)
	}
	d := decodeGraph(t, out)
	if d.Complete || !slices.Contains(d.stopCodes("f:ts/index.ts"), "dynamic-import") {
		t.Errorf("a dynamic import must stop the closure: %+v", d)
	}
	if !slices.Contains(d.nodeIDs(), "f:ts/util.ts") {
		t.Errorf("the static import is still followed: %v", d.nodeIDs())
	}
	// An unrelated unknown outside the set makes an impact set incomplete.
	out, _, _ = runGraph(t, "closure", "-root", graphRoot, "-reverse", "ts/util.ts")
	r := decodeGraph(t, out)
	if r.Complete {
		t.Error("reverse closure is complete although unread constructs exist elsewhere in the tree")
	}
}

func TestClosureOrderEdges(t *testing.T) {
	out, errw, code := runGraph(t, "closure", "-root", graphRoot, "-kinds", "order", ".github/workflows/ci.yml#ci.test")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	d := decodeGraph(t, out)
	if !slices.Contains(d.nodeIDs(), "s:.github/workflows/ci.yml#ci.build") {
		t.Errorf("needs edge not followed: %v", d.nodeIDs())
	}
	if d.Complete {
		t.Error("order edges are unmeasured in the capability matrix: the closure must say so")
	}
	var codes []string
	for _, s := range d.Stoppers {
		for _, st := range s.Stops {
			codes = append(codes, st.Code)
		}
	}
	if !slices.Contains(codes, "capability-unmeasured") {
		t.Errorf("stop codes %v", codes)
	}
}

func TestCyclesAndPathsCLI(t *testing.T) {
	out, _, code := runGraph(t, "cycles", "-root", graphRoot)
	if code != 0 {
		t.Fatal(code)
	}
	d := decodeGraph(t, out)
	if len(d.Components) != 1 || !slices.Equal(d.Components[0].Nodes, []string{"f:py/a.py", "f:py/b.py"}) {
		t.Errorf("components %+v", d.Components)
	}
	out, _, _ = runGraph(t, "paths", "-root", graphRoot, "py/c.py", "py/b.py")
	p := decodeGraph(t, out)
	if !p.Found || len(p.Arcs) != 2 || p.Arcs[0].To != "f:py/a.py" || p.Arcs[1].To != "f:py/b.py" {
		t.Errorf("path %+v", p)
	}
	out, _, _ = runGraph(t, "paths", "-root", graphRoot, "ts/util.ts", "py/a.py")
	if n := decodeGraph(t, out); n.Found || len(n.Arcs) != 0 {
		t.Errorf("no path expected: %+v", n)
	}
}

func TestGraphVerbsExitCodes(t *testing.T) {
	for _, c := range []struct {
		name string
		args []string
		code int
	}{
		{"closure no PATH", []string{"closure", "-root", graphRoot}, 2},
		{"paths one arg", []string{"paths", "-root", graphRoot, "main.go"}, 2},
		{"paths three args", []string{"paths", "-root", graphRoot, "main.go", "go.mod", "lib/lib.go"}, 2},
		{"cycles with PATH", []string{"cycles", "-root", graphRoot, "main.go"}, 2},
		{"unknown kind", []string{"closure", "-root", graphRoot, "-kinds", "deps,nope", "main.go"}, 2},
		{"empty kind", []string{"closure", "-root", graphRoot, "-kinds", "", "main.go"}, 2},
		{"negative depth", []string{"closure", "-root", graphRoot, "-depth", "-1", "main.go"}, 2},
		{"dot on closure ok", []string{"closure", "-root", graphRoot, "-format", "dot", "main.go"}, 0},
		{"unknown format", []string{"closure", "-root", graphRoot, "-format", "svg", "main.go"}, 2},
		{"dot on cycles", []string{"cycles", "-root", graphRoot, "-format", "dot"}, 2},
		{"dot on paths", []string{"paths", "-root", graphRoot, "-format", "dot", "main.go", "go.mod"}, 2},
		{"escaping path", []string{"closure", "-root", graphRoot, "../main.go"}, 2},
		{"absolute path", []string{"closure", "-root", graphRoot, "/main.go"}, 2},
		{"empty key", []string{"closure", "-root", graphRoot, "main.go#"}, 2},
		{"bad memory", []string{"closure", "-root", graphRoot, "-max-memory", "lots", "main.go"}, 2},
		{"unread seed", []string{"closure", "-root", graphRoot, "nope.go"}, 1},
		{"unread endpoint", []string{"paths", "-root", graphRoot, "py/a.py", "nope.go"}, 1},
		{"missing root", []string{"closure", "-root", filepath.Join(graphRoot, "absent"), "main.go"}, 1},
		{"answered but incomplete", []string{"closure", "-root", graphRoot, "ts/index.ts"}, 0},
	} {
		if _, errw, code := runGraph(t, c.args...); code != c.code {
			t.Errorf("%s: exit %d, want %d: %s", c.name, code, c.code, errw)
		}
	}
}

func TestGraphVerbsSchemas(t *testing.T) {
	check := map[string]func(doc []byte) error{}
	for _, name := range []string{"closure", "cycles", "paths"} {
		out, errw, code := runGraph(t, "schema", name)
		if code != 0 {
			t.Fatalf("schema %s: exit %d: %s", name, code, errw)
		}
		check[name] = schemaChecker(t, name, []byte(out))
	}
	for _, c := range goldenCases {
		verb := c.args[0]
		if strings.HasSuffix(c.golden, ".dot") {
			continue
		}
		out, _, _ := runGraph(t, c.args...)
		if err := check[verb]([]byte(out)); err != nil {
			t.Errorf("%s output fails its schema: %v", c.golden, err)
		}
	}
	// A schema that accepts everything proves nothing.
	if err := check["closure"]([]byte(`{"schema_version":1}`)); err == nil {
		t.Error("closure schema accepted an empty document")
	}
	if err := check["paths"]([]byte(`{"schema_version":2}`)); err == nil {
		t.Error("paths schema accepted the wrong version")
	}
}

// The adapter runs nothing concurrently, so this cannot fail for scheduling
// reasons today. It pins that the output does not depend on GOMAXPROCS, which
// matters once the reader or the tree walk goes parallel.
func TestGraphVerbsDeterministicGOMAXPROCS(t *testing.T) {
	prev := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(prev)
	var first []string
	for _, procs := range []int{1, 4} {
		runtime.GOMAXPROCS(procs)
		var outs []string
		for _, c := range goldenCases {
			out, _, _ := runGraph(t, c.args...)
			outs = append(outs, out)
		}
		if first == nil {
			first = outs
			continue
		}
		for i := range outs {
			if outs[i] != first[i] {
				t.Errorf("%s differs between GOMAXPROCS 1 and 4", goldenCases[i].golden)
			}
		}
	}
}

func TestGraphVerbsTreeLimitsDisclosed(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.py", "b.py", "c.py", "d.py"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x = 1\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	reader, _ := deps.New()
	limits := defaultTreeLimits()
	limits.files = 2
	tree, err := readGraphTree(context.Background(), root, graphKinds{Deps: true}, limits, 1<<30, reader)
	if err != nil {
		t.Fatal(err)
	}
	var reasons []string
	for _, s := range tree.Skipped {
		reasons = append(reasons, s.Path+":"+s.Reason)
	}
	if !slices.Equal(reasons, []string{"c.py:file-limit", "d.py:file-limit"}) {
		t.Fatalf("skipped %v", reasons)
	}
	if tree.FilesRead != 2 || treeReadExit(tree.Skipped, "x") == nil {
		t.Errorf("files read %d, exit %v", tree.FilesRead, treeReadExit(tree.Skipped, "x"))
	}
	b := buildGraph(tree, graphKinds{Deps: true}, lang0())
	// Unread files stop both directions, whether or not they are reached.
	r, _ := depgraph.Closure(b.g, []string{"f:a.py"}, depgraph.WalkOptions{Reverse: true})
	if r.Complete {
		t.Error("an unread tree file must make a reverse closure incomplete")
	}
	if b.reason("f:c.py", depgraph.Stop{Code: depgraph.StopNotRead}) != "file-limit" {
		t.Error("the stop reason names the limit")
	}
	// A byte limit.
	limits = defaultTreeLimits()
	limits.bytes = 12
	tree, _ = readGraphTree(context.Background(), root, graphKinds{Deps: true}, limits, 1<<30, reader)
	if len(tree.Skipped) != 2 || tree.Skipped[0].Reason != "byte-limit" {
		t.Errorf("byte limit skipped %+v", tree.Skipped)
	}
}

func TestGraphUsageNamesTheVerbs(t *testing.T) {
	out, _, _ := runGraph(t, "help")
	for _, want := range []string{
		"fathom-lang closure [-root DIR]", "fathom-lang cycles [-root DIR]", "fathom-lang paths [-root DIR]",
		"fathom-lang schema [extract|rows|at|window|outline|links|inventory|check|find|facts|closure|cycles|paths|deps|\n                      deps-rows|deps-tree|needs|occurrences|annotate|dialects]",
		"proven unconditional Go directories", "Other directory dependencies carry directory-dependency",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("usage lacks %q", want)
		}
	}
	for _, verb := range []string{"closure", "cycles", "paths"} {
		out, _, code := runGraph(t, verb, "-h")
		if code != 0 || !strings.Contains(out, "usage") {
			t.Errorf("%s -h: exit %d, out %q", verb, code, out)
		}
		for _, bad := range []string{"expand to", "expands to", "exact in neither direction", "rests on an expansion", "directly in"} {
			if strings.Contains(out, bad) {
				t.Errorf("%s -h still describes the expansion: %q", verb, bad)
			}
		}
		if verb == "closure" {
			for _, want := range []string{"-deps-kinds import or import,embed", "package-member", "Every other walk leaves directory imports"} {
				if !strings.Contains(out, want) {
					t.Errorf("closure -h lacks %q", want)
				}
			}
		} else if !strings.Contains(out, "unexpanded") {
			t.Errorf("%s -h does not name the unexpanded directory node", verb)
		}
	}
}

// Order edges belong to symbols, so a seed symbol must still see the file's
// capability stop.
func TestGraphAdapterSymbolInheritsFileOrderCapability(t *testing.T) {
	b := newGraphBuild()
	b.addFile("ci.yml")
	b.capabilityStop("ci.yml", "github-actions", capFactOrder, "unmeasured", true)
	b.symbolNode("ci.yml", "late")
	n, _ := nodeByID(b.graph(), "s:ci.yml#late")
	if len(n.Stops) != 1 || n.Stops[0].Code != "capability-unmeasured" {
		t.Errorf("symbol stops %+v", n.Stops)
	}
}

// DOT: a golden file pins the bytes and a small grammar check pins the form,
// with no Graphviz involved.
func TestGraphDOTGrammar(t *testing.T) {
	out, _, _ := runGraph(t, "closure", "-root", graphRoot, "-format", "dot", "main.go")
	if err := checkDOT(out); err != nil {
		t.Fatalf("closure -format dot: %v\n%s", err, out)
	}
	nasty := depgraph.Reach{
		Nodes:    []depgraph.Reached{{ID: "f:a \"b\"\\c\nd\x01", Depth: 0}, {ID: "f:é\xff", Depth: 1}, {ID: "f:app/[id]/page.ts", Depth: 1}, {ID: "f:app/q\"x/(g)/{a,b}.ts", Depth: 1}},
		Arcs:     []depgraph.Arc{{From: "f:a \"b\"\\c\nd\x01", To: "f:é\xff", Kind: "deps", Line: 3}},
		Stoppers: []depgraph.Stopper{{ID: "f:é\xff", Stops: []depgraph.Stop{{Code: "dynamic-import"}}}},
	}
	var buf bytes.Buffer
	if err := depgraph.WriteDOTLabeled(&buf, nasty, map[string]string{"f:é\xff": "label \"x\""}); err != nil {
		t.Fatal(err)
	}
	if err := checkDOT(buf.String()); err != nil {
		t.Fatalf("%v\n%s", err, buf.String())
	}
	for _, bad := range []string{
		"",
		"digraph closure {\n",
		"digraph closure {\n  \"a\" -> \"b\"\n}\n",
		"digraph closure {\n  a [label=\"x\"];\n}\n",
		"digraph closure {\n  \"a\" [label=\"x];\n}\n",
		"digraph closure {\n  \"a\" [label];\n}\n",
		"digraph closure {\n  \"a\" -> \"b\" [label=\"x\"];\n}\ntrailing\n",
		"graph closure {\n}\n",
	} {
		if checkDOT(bad) == nil {
			t.Errorf("checker accepted %q", bad)
		}
	}
}

// checkDOT is a small checker for the DOT subset WriteDOT writes: optional
// "//" comment lines, a "digraph NAME {" header, node and arc statements with
// quoted IDs and attribute lists, and a closing brace.
func checkDOT(src string) error {
	lines := strings.Split(strings.TrimSuffix(src, "\n"), "\n")
	if src == "" || !strings.HasSuffix(src, "\n") {
		return fmt.Errorf("empty or unterminated document")
	}
	i := 0
	for i < len(lines) && strings.HasPrefix(lines[i], "//") {
		i++
	}
	if i >= len(lines) || !strings.HasPrefix(lines[i], "digraph ") || !strings.HasSuffix(lines[i], " {") {
		return fmt.Errorf("line %d: want a digraph header", i+1)
	}
	name := strings.TrimSuffix(strings.TrimPrefix(lines[i], "digraph "), " {")
	if name == "" || strings.ContainsAny(name, " \"{}[];") {
		return fmt.Errorf("line %d: bad graph name %q", i+1, name)
	}
	i++
	closed := false
	for ; i < len(lines); i++ {
		line := lines[i]
		if closed {
			return fmt.Errorf("line %d: text after the closing brace", i+1)
		}
		if line == "}" {
			closed = true
			continue
		}
		rest, ok := strings.CutPrefix(line, "  ")
		if !ok {
			return fmt.Errorf("line %d: statements are indented", i+1)
		}
		p := &dotParser{s: rest}
		if err := p.statement(); err != nil {
			return fmt.Errorf("line %d: %v: %s", i+1, err, line)
		}
	}
	if !closed {
		return fmt.Errorf("no closing brace")
	}
	return nil
}

type dotParser struct {
	s   string
	pos int
}

func (p *dotParser) quoted() error {
	if p.pos >= len(p.s) || p.s[p.pos] != '"' {
		return fmt.Errorf("want a quoted ID at %d", p.pos)
	}
	p.pos++
	for p.pos < len(p.s) {
		switch c := p.s[p.pos]; {
		case c == '\\':
			if p.pos+1 >= len(p.s) {
				return fmt.Errorf("dangling backslash")
			}
			switch e := p.s[p.pos+1]; {
			case e == '"' || e == '\\' || e == 'n':
				p.pos += 2
			case e == 'x' && p.pos+3 < len(p.s) && isHex(p.s[p.pos+2]) && isHex(p.s[p.pos+3]):
				p.pos += 4
			default:
				return fmt.Errorf("bad escape \\%c", e)
			}
		case c == '"':
			p.pos++
			return nil
		case c < 0x20 || c == 0x7f:
			return fmt.Errorf("raw control byte %#x in a quoted ID", c)
		default:
			p.pos++
		}
	}
	return fmt.Errorf("unterminated quoted ID")
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f'
}

func (p *dotParser) expect(lit string) error {
	if !strings.HasPrefix(p.s[p.pos:], lit) {
		return fmt.Errorf("want %q at %d", lit, p.pos)
	}
	p.pos += len(lit)
	return nil
}

func (p *dotParser) ident() error {
	start := p.pos
	for p.pos < len(p.s) && (p.s[p.pos] >= 'a' && p.s[p.pos] <= 'z' || p.s[p.pos] >= '0' && p.s[p.pos] <= '9' || p.s[p.pos] == '_') {
		p.pos++
	}
	if p.pos == start {
		return fmt.Errorf("want an identifier at %d", p.pos)
	}
	return nil
}

func (p *dotParser) attrs() error {
	if err := p.expect("["); err != nil {
		return err
	}
	for {
		if err := p.ident(); err != nil {
			return err
		}
		if err := p.expect("="); err != nil {
			return err
		}
		if p.pos < len(p.s) && p.s[p.pos] == '"' {
			if err := p.quoted(); err != nil {
				return err
			}
		} else if err := p.ident(); err != nil {
			return err
		}
		if strings.HasPrefix(p.s[p.pos:], ", ") {
			p.pos += 2
			continue
		}
		return p.expect("]")
	}
}

func (p *dotParser) statement() error {
	if err := p.quoted(); err != nil {
		return err
	}
	if strings.HasPrefix(p.s[p.pos:], " -> ") {
		p.pos += 4
		if err := p.quoted(); err != nil {
			return err
		}
	}
	if err := p.expect(" "); err != nil {
		return err
	}
	if err := p.attrs(); err != nil {
		return err
	}
	if err := p.expect(";"); err != nil {
		return err
	}
	if p.pos != len(p.s) {
		return fmt.Errorf("trailing text at %d", p.pos)
	}
	return nil
}

// K11: a symbol seed is answered only where the chosen kinds can see symbol
// edges. Anywhere else it is refused or disclosed, never "complete".
func TestGraphSymbolSeedNeedsOrderKind(t *testing.T) {
	for _, args := range [][]string{
		{"closure", "-root", graphRoot, "-trust-unmeasured", "go", "main.go#main.main"},
		{"closure", "-root", graphRoot, "-kinds", "links", "main.go#main.main"},
		{"paths", "-root", graphRoot, "-trust-unmeasured", "go", "main.go#main.main", "lib/lib.go"},
		{"paths", "-root", graphRoot, "-trust-unmeasured", "go", "lib/lib.go", "main.go#main.main"},
	} {
		if out, errw, code := runGraph(t, args...); code != 2 {
			t.Errorf("%v: exit %d, want 2 (%s %s)", args, code, out, errw)
		}
	}
}

func TestGraphSymbolSeedUnknownKeyIsUnread(t *testing.T) {
	out, _, code := runGraph(t, "closure", "-root", graphRoot, "-kinds", "order", ".github/workflows/ci.yml#ci.nope")
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if d := decodeGraph(t, out); d.Complete {
		t.Error("a symbol that is not in the file must not read complete")
	}
}

func TestGraphSymbolSeedInDialectWithoutOrderTableIsIncomplete(t *testing.T) {
	out, errw, code := runGraph(t, "closure", "-root", graphRoot, "-kinds", "order", "main.go#main.main")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	d := decodeGraph(t, out)
	if d.Complete || !slices.Contains(d.stopCodes("s:main.go#main.main"), "order-unmodelled") {
		t.Errorf("a dialect with no modelled order edges must stop its symbols: %+v", d)
	}
	out, _, _ = runGraph(t, "paths", "-root", graphRoot, "-kinds", "deps,order", "-trust-unmeasured", "go", "main.go#main.main", "lib/lib.go")
	if p := decodeGraph(t, out); p.Found || p.Complete {
		t.Errorf("no path may read complete: %+v", p)
	}
}

// K14: a symlink in the tree is a tree file the build may read. It stops a
// reverse closure.
func TestClosureSkippedSymlinkStopsReverse(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"shared/t.go": "package shared\n", "lib/lib.go": "package lib\n"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("../shared/t.go", filepath.Join(dir, "lib", "link.go")); err != nil {
		t.Skip("symlinks unavailable")
	}
	out, _, code := runGraph(t, "closure", "-root", dir, "-reverse", "-trust-unmeasured", "go", "shared/t.go")
	d := decodeGraph(t, out)
	if d.Complete || !slices.Contains(d.stopCodes("f:lib/link.go"), "not-read") {
		t.Errorf("a skipped symlink must stop a reverse closure: %+v", d.Stoppers)
	}
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
}

// K17: a path that contains # is a file before it is a symbol seed, unless the split names a declared symbol (then it is refused as ambiguous). A tracked
// name with # is literal data (LX-63) and is read; one the tree reader still
// refuses (a control character) is disclosed as unread under its own name, not
// split into symbol ".md" of "docs/C".
func TestGraphSeedPathWithHash(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "docs"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "D#\x01.md"), []byte("# c\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, errw, code := runGraph(t, "closure", "-root", dir, "docs/D#\x01.md")
	if code != 1 || !strings.Contains(errw, "docs/D#\x01.md was not read") {
		t.Fatalf("exit %d: %s", code, errw)
	}
	d := decodeGraph(t, out)
	if !slices.Equal(d.nodeIDs(), []string{"f:docs/D#\x01.md"}) || d.Complete {
		t.Errorf("nodes %v complete %v", d.nodeIDs(), d.Complete)
	}
	lit := t.TempDir()
	if err := os.WriteFile(filepath.Join(lit, "C#.md"), []byte("# c\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, errw, code = runGraph(t, "closure", "-root", lit, "C#.md")
	if d := decodeGraph(t, out); code != 0 || !slices.Equal(d.nodeIDs(), []string{"f:C#.md"}) {
		t.Errorf("a literal # name is read as a file: exit %d nodes %v: %s", code, d.nodeIDs(), errw)
	}
}

// K16: the links feeder reads the tree a second time next to deps. It must not
// change what deps alone says on a tree with no links, and it reads the same
// files.
func TestClosureLinksFeeder(t *testing.T) {
	base, _, _ := runGraph(t, "closure", "-root", graphRoot, "-trust-unmeasured", "go", "main.go")
	both, errw, code := runGraph(t, "closure", "-root", graphRoot, "-kinds", "deps,links", "-trust-unmeasured", "go", "main.go")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	a, b := decodeGraph(t, base), decodeGraph(t, both)
	if !slices.Equal(a.nodeIDs(), b.nodeIDs()) || a.Complete != b.Complete {
		t.Errorf("deps %v/%v, deps+links %v/%v", a.nodeIDs(), a.Complete, b.nodeIDs(), b.Complete)
	}
	out, errw, code := runGraph(t, "closure", "-root", graphRoot, "-kinds", "links", "main.go")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	if d := decodeGraph(t, out); len(d.Arcs) != 0 || !d.Complete {
		t.Errorf("links alone on a tree without links: %+v", d)
	}
}

// A directory stop is class may: it sits outside a reverse set and still
// stops it, because the directory may name any file directly in it.
func TestClosureReverseDirectoryStopsOutsideTheSet(t *testing.T) {
	out, _, _ := runGraph(t, "closure", "-root", graphRoot, "-reverse", "-trust-unmeasured", "go", "ts/util.ts")
	d := decodeGraph(t, out)
	if slices.Contains(d.nodeIDs(), "d:lib/") {
		t.Fatalf("the set must not reach d:lib/: %v", d.nodeIDs())
	}
	if !slices.Contains(d.stopCodes("d:lib/"), "directory-dependency") || d.Complete {
		t.Errorf("a may-class directory stop outside the set must stop a reverse closure: %+v", d.Stoppers)
	}
}

// d: is a node with no outgoing arcs in cycles and paths, with its stop.
func TestCyclesAndPathsTreatDirectoryAsLeaf(t *testing.T) {
	out, _, _ := runGraph(t, "cycles", "-root", graphRoot, "-trust-unmeasured", "go")
	if strings.Contains(out, "via_directory") {
		t.Error("cycles output carries via_directory")
	}
	c := decodeGraph(t, out)
	if c.Complete || !slices.Contains(c.stopCodes("d:lib/"), "directory-dependency") {
		t.Errorf("cycles must stop on the directory: %+v", c.Stoppers)
	}
	for _, comp := range c.Components {
		for _, n := range comp.Nodes {
			if strings.HasPrefix(n, "d:") {
				t.Errorf("a directory is in a cycle: %v", comp.Nodes)
			}
		}
	}
	out, _, _ = runGraph(t, "paths", "-root", graphRoot, "-trust-unmeasured", "go", "main.go", "lib/lib.go")
	p := decodeGraph(t, out)
	if p.Found || p.Complete {
		t.Errorf("no path may run through a directory: %+v", p)
	}
	for _, a := range p.Arcs {
		if strings.HasPrefix(a.From, "d:") {
			t.Errorf("arc out of a directory: %+v", a)
		}
	}
}

// TestGraphStopTableExternalUnpinnedWorkspaceControl is the table's control
// for a same-tree workspace package. The JavaScript package resolver proves
// package absence before it asserts an external spec (LX-61), so the importer
// carries a typed refusal, not external-unpinned, and the reverse closure of
// the workspace package stays incomplete on that stop. The fixture is read
// through the real deps reader and adapter, the path the closure verb uses.
func TestGraphStopTableExternalUnpinnedWorkspaceControl(t *testing.T) {
	root := filepath.Join("testdata", "graph-jsworkspace")
	fwd, errw, _ := runGraph(t, "closure", "-root", root, "app.js")
	d := decodeGraph(t, fwd)
	codes := d.stopCodes("f:app.js")
	if slices.Contains(codes, "external-unpinned") || !slices.Contains(codes, workspaceRefusal) {
		t.Fatalf("app.js must carry the typed refusal %q and not external-unpinned: %+v %s", workspaceRefusal, d.Stoppers, errw)
	}
	rev, errw, _ := runGraph(t, "closure", "-root", root, "-reverse", "packages/pkg/index.js")
	r := decodeGraph(t, rev)
	if r.Complete || !slices.Contains(r.stopCodes("f:app.js"), workspaceRefusal) {
		t.Fatalf("reverse closure of the workspace package must be incomplete with app.js stopped on %q: %+v %s", workspaceRefusal, r, errw)
	}
	if !stopInward(workspaceRefusal) {
		t.Errorf("%q must stay a stopper on a reverse walk", workspaceRefusal)
	}
}

// workspaceRefusal is the typed refusal the JavaScript resolver gives a bare
// import of a package that exists in the tree (provePackageAbsent).
const workspaceRefusal = "unresolved-alias"
