package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

// Checkers for recipes 18 to 25 (window, delta, facts, sbom, closure, cycles, paths, review). Each one compares the
// verb's answer with an oracle that does not use the verb: the Go parser and scanner of the standard library, the
// fixture's own source text read from disk, or a regular-expression import reader over the fixture files.

// cookbookFile reads a fixture file.
func cookbookFile(t *testing.T, root, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// checkCookbookWindow: recipe 18. The queries are ver/ver.go:3 (a line of the doc block) and ver/ver.go:6 (a line of
// the body). The oracle is go/parser: the func's doc comment starts the window and the closing brace ends it, and the
// window holds fewer lines than -size 20, so both snap to the symbol.
func checkCookbookWindow(t *testing.T, root, out string) {
	t.Helper()
	src := cookbookFile(t, root, "ver/ver.go")
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "ver.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	var fn *ast.FuncDecl
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Name.Name == "Version" {
			fn = fd
		}
	}
	if fn == nil || fn.Doc == nil {
		t.Fatalf("the fixture's ver/ver.go has no documented func Version")
	}
	wantStart, wantEnd := fset.Position(fn.Doc.Pos()).Line, fset.Position(fn.End()).Line
	wantDocEnd := fset.Position(fn.Doc.End()).Line
	wantLines := strings.Count(src, "\n")
	var d struct {
		Queries []struct {
			Path  string `json:"path"`
			Line  int    `json:"line"`
			Size  int    `json:"size"`
			Lines int    `json:"lines"`
			Error string `json:"error"`
			Plan  *struct {
				Start, End int
				Snap       string
				Status     string
				Snapped    *struct {
					Name       string
					DocLine    int `json:"doc_line"`
					DocEndLine int `json:"doc_end_line"`
				}
				Breadcrumb []struct{ Name string }
			} `json:"plan"`
		} `json:"queries"`
	}
	cookbookDecode(t, "window", out, &d)
	if len(d.Queries) != 2 {
		t.Fatalf("window answered %d queries, want 2: %s", len(d.Queries), out)
	}
	for i, q := range d.Queries {
		p := q.Plan
		if q.Error != "" || p == nil || q.Path != "ver/ver.go" || q.Size != 20 || q.Lines != wantLines {
			t.Fatalf("query %d: %+v", i, q)
		}
		if p.Snap != "symbol" || p.Start != wantStart || p.End != wantEnd || p.End-p.Start+1 > q.Size ||
			p.Snapped == nil || p.Snapped.Name != "Version" || p.Snapped.DocLine != wantStart || p.Snapped.DocEndLine != wantDocEnd {
			t.Errorf("query %d snaps to %+v, want the symbol Version over lines %d-%d (doc block included)", i, p, wantStart, wantEnd)
		}
	}
	// The doc line is no symbol's body: status none and no breadcrumb. The body line is inside Version.
	doc, body := d.Queries[0].Plan, d.Queries[1].Plan
	if d.Queries[0].Line != 3 || doc.Status != "none" || len(doc.Breadcrumb) != 0 {
		t.Errorf("the doc-block line: status %q, breadcrumb %v, want none and empty", doc.Status, doc.Breadcrumb)
	}
	if d.Queries[1].Line != 6 || body.Status != "found" || len(body.Breadcrumb) != 1 || body.Breadcrumb[0].Name != "Version" {
		t.Errorf("the body line: status %q, breadcrumb %v, want found inside Version", body.Status, body.Breadcrumb)
	}
	if strings.Contains(out, "release") {
		t.Errorf("window printed source text")
	}
}

// goFuncTokens returns, per top-level func, the token stream of its whole declaration, from the standard
// library's scanner: the comparison delta makes, made without delta.
func goFuncTokens(t *testing.T, src string) map[string]string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "a.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		start, end := fset.Position(fd.Pos()).Offset, fset.Position(fd.End()).Offset
		var s scanner.Scanner
		part := []byte(src[start:end])
		file := token.NewFileSet().AddFile("", -1, len(part))
		s.Init(file, part, nil, 0)
		var b strings.Builder
		for {
			_, tok, lit := s.Scan()
			if tok == token.EOF {
				break
			}
			b.WriteString(tok.String() + "\x00" + lit + "\x01")
		}
		out[fd.Name.Name] = b.String()
	}
	return out
}

// checkCookbookDelta: recipe 19. The commit holds the old pkg/a.go and the working tree the new one. The functions
// whose token streams differ (the oracle) are exactly the entries delta reports as changed, and nothing is added or
// removed. A snapshot compared with itself reports no entry, so the oracle is not vacuous.
func checkCookbookDelta(t *testing.T, root, out string) {
	t.Helper()
	old, errOut, code := runIn(root, "git", "show", "HEAD:pkg/a.go")
	if code != 0 {
		t.Fatalf("git show: %s", errOut)
	}
	oldTok, newTok := goFuncTokens(t, old), goFuncTokens(t, cookbookFile(t, root, "pkg/a.go"))
	var want []string
	for name, tok := range newTok {
		if oldTok[name] != tok {
			want = append(want, name)
		}
	}
	sort.Strings(want)
	if !reflect.DeepEqual(want, []string{"A", "B"}) {
		t.Fatalf("the oracle expects the fixture change to touch A and B, got %v", want)
	}
	var d struct {
		Path    string `json:"path"`
		Partial bool   `json:"partial"`
		Entries []struct {
			Kind     string `json:"kind"`
			Identity struct {
				Dialect, Kind, Name, Owner string
			} `json:"identity"`
		} `json:"entries"`
		Residuals []struct {
			Record, Reason string
			Before, After  int
		} `json:"residuals"`
	}
	cookbookDecode(t, "delta", out, &d)
	var got []string
	for _, e := range d.Entries {
		if e.Kind != "changed" || e.Identity.Dialect != "go" || e.Identity.Kind != "GoFunc" || e.Identity.Owner != "pkg" {
			t.Errorf("unexpected entry %+v", e)
		}
		got = append(got, e.Identity.Name)
	}
	if d.Path != "pkg/a.go" || d.Partial || !reflect.DeepEqual(got, want) {
		t.Errorf("delta path %q partial %v changed %v, want pkg/a.go, false, %v", d.Path, d.Partial, got, want)
	}
	// What it does not compare is counted, not dropped: references are outside the exact scope.
	if len(d.Residuals) != 1 || d.Residuals[0].Record != "reference" || d.Residuals[0].Reason != "outside-exact-scope" ||
		d.Residuals[0].Before != 2 || d.Residuals[0].After != 3 {
		t.Errorf("residuals %+v, want the one reference residual", d.Residuals)
	}
	same, _, code := runIn(root, "fathom-lang", "delta", "pkg/a.go", "pkg/a.go")
	if code != 0 || strings.Contains(same, `"kind": "changed"`) || !strings.Contains(same, `"entries": []`) {
		t.Errorf("a snapshot against itself must report no entry (exit %d): %s", code, same)
	}
}

// checkCookbookFacts: recipe 20. The oracle reads the Dockerfile's FROM lines and classifies each image by its
// written text, then compares with the facts the policy input carries for that line. The unavailable section, the
// unknown action pin, the unresolved links and the withheld resource value are exact.
func checkCookbookFacts(t *testing.T, root, out string) {
	t.Helper()
	var d struct {
		SchemaVersion int `json:"schema_version"`
		Files         []struct {
			Path  string `json:"path"`
			Facts []struct {
				Key    string `json:"key"`
				Value  string `json:"value"`
				Line   int    `json:"line"`
				Entity string `json:"entity"`
			} `json:"facts"`
			Unresolved []struct {
				Edge, Reason string
				Line         int
			} `json:"unresolved"`
		} `json:"files"`
		Resources []struct {
			Path   string `json:"path"`
			Result struct {
				Resources []struct {
					Type, Name string
					Attrs      []struct{ Path, Class string }
				} `json:"resources"`
			} `json:"result"`
		} `json:"resources"`
		Inventory []struct {
			Reference string `json:"reference"`
			PinClass  string `json:"pin_class"`
		} `json:"inventory"`
		Links []struct {
			Family, Status, Reason string
			Line                   int
		} `json:"links"`
		Unavailable []struct{ Name, State, Reason string } `json:"unavailable_sections"`
	}
	cookbookDecode(t, "facts", out, &d)
	// Unavailable sections are named, so an agent never reads a missing check as a passing one.
	if !reflect.DeepEqual(d.Unavailable, []struct{ Name, State, Reason string }{{"checks", "unmeasured", "syntax-check-view-not-published"}}) {
		t.Errorf("unavailable_sections = %+v", d.Unavailable)
	}
	// Oracle: classify each FROM line of the Dockerfile from its written text.
	from := regexp.MustCompile(`^FROM (\S+)$`)
	want := map[int]string{}
	for i, line := range strings.Split(cookbookFile(t, root, "Dockerfile"), "\n") {
		if m := from.FindStringSubmatch(line); m != nil {
			switch ref := m[1]; {
			case strings.Contains(ref, "@sha256:"):
				want[i+1] = "digest"
			case strings.Contains(ref, ":"):
				want[i+1] = "tag"
			default:
				want[i+1] = "untagged"
			}
		}
	}
	got := map[int]string{}
	for _, f := range d.Files {
		for _, fact := range f.Facts {
			if f.Path == "Dockerfile" && fact.Key == "image.pin_class" {
				got[fact.Line] = fact.Value
			}
		}
	}
	if !reflect.DeepEqual(got, want) || len(want) != 2 {
		t.Errorf("Dockerfile pin classes by line %v, want %v from its FROM lines", got, want)
	}
	// An action pinned by a mutable tag cannot be classified: the fact says unknown, and the entry is unresolved.
	var unknownPin, unresolvedPin bool
	for _, f := range d.Files {
		if f.Path != ".github/workflows/ci.yml" {
			continue
		}
		for _, fact := range f.Facts {
			unknownPin = unknownPin || fact.Key == "gha.uses.pin_class" && fact.Value == "unknown" && fact.Line == 10
		}
		for _, u := range f.Unresolved {
			unresolvedPin = unresolvedPin || u.Edge == "gha.uses.pin_class" && u.Reason == "tag-or-branch" && u.Line == 10
		}
	}
	if !unknownPin || !unresolvedPin {
		t.Errorf("actions/checkout@v4 (line 10): pin unknown %v, unresolved tag-or-branch %v", unknownPin, unresolvedPin)
	}
	refs := map[string]string{}
	for _, in := range d.Inventory {
		refs[in.Reference] = in.PinClass
	}
	if !reflect.DeepEqual(refs, map[string]string{"golang:1.22": "tag", "alpine": "untagged", "example/web:1.0": "tag",
		"actions/checkout@v4": "unknown", "x/y@refs/heads/main": "branch"}) {
		t.Errorf("inventory section %v", refs)
	}
	var links []string
	for _, l := range d.Links {
		links = append(links, fmt.Sprintf("%s|%s|%d|%s", l.Family, l.Status, l.Line, l.Reason))
	}
	sort.Strings(links)
	if !reflect.DeepEqual(links, cookbookWantLinks) {
		t.Errorf("link sites %q, want %q (the two remote actions, the missing kustomize resource and the undeclared Terraform variable)", links, cookbookWantLinks)
	}
	// Resources: the Terraform bucket's classes are there, its written value is not (no -values).
	var tf bool
	for _, r := range d.Resources {
		for _, res := range r.Result.Resources {
			if r.Path == "infra/main.tf" && res.Type == "aws_s3_bucket" && res.Name == "logs" {
				class := map[string]string{}
				for _, a := range res.Attrs {
					class[a.Path] = a.Class
				}
				tf = reflect.DeepEqual(class, map[string]string{"bucket": "literal", "acl": "reference"})
			}
		}
	}
	if !tf || strings.Contains(out, "example-logs") {
		t.Errorf("terraform resource classes read %v, and the written bucket value must be withheld", tf)
	}
}

// cookbookWantLinks is recipe 20's link section: family|status|line|reason, sorted.
var cookbookWantLinks = []string{"github-actions|unknown|10|remote", "github-actions|unknown|11|remote",
	"kustomize|missing|3|target-not-in-tree", "terraform|missing|3|name-not-declared"}

// cookbookRef is the written reference a component came from (its fathom:reference property), so the occurrence
// oracle matches the full written text and not a one-letter name.
func cookbookRef(c struct {
	Type     string `json:"type"`
	Name     string `json:"name"`
	Version  string `json:"version"`
	Evidence struct {
		Occurrences []struct {
			Location string `json:"location"`
			Line     int    `json:"line"`
		} `json:"occurrences"`
	} `json:"evidence"`
	Properties []struct{ Name, Value string } `json:"properties"`
}) string {
	for _, p := range c.Properties {
		if p.Name == "fathom:reference" {
			return p.Value
		}
	}
	return c.Name
}

// checkCookbookSBOM: recipe 21. Each component's occurrence is a place in a real file whose line names the
// component, read here from disk. Versions are only the written ones, and a missing one carries its reason.
func checkCookbookSBOM(t *testing.T, root, out string) {
	t.Helper()
	var d struct {
		BomFormat   string `json:"bomFormat"`
		SpecVersion string `json:"specVersion"`
		Metadata    struct {
			Properties []struct{ Name, Value string } `json:"properties"`
		} `json:"metadata"`
		Components []struct {
			Type     string `json:"type"`
			Name     string `json:"name"`
			Version  string `json:"version"`
			Evidence struct {
				Occurrences []struct {
					Location string `json:"location"`
					Line     int    `json:"line"`
				} `json:"occurrences"`
			} `json:"evidence"`
			Properties []struct{ Name, Value string } `json:"properties"`
		} `json:"components"`
		Compositions []struct{ Aggregate string } `json:"compositions"`
	}
	cookbookDecode(t, "sbom", out, &d)
	if d.BomFormat != "CycloneDX" || d.SpecVersion != "1.6" {
		t.Errorf("format %q %q", d.BomFormat, d.SpecVersion)
	}
	type comp struct{ typ, version, reason string }
	got := map[string]comp{}
	for _, c := range d.Components {
		var reason string
		for _, p := range c.Properties {
			if p.Name == "fathom:version-reason" {
				reason = p.Value
			}
		}
		got[c.Name] = comp{c.Type, c.Version, reason}
		if len(c.Evidence.Occurrences) == 0 {
			t.Errorf("component %s has no source line", c.Name)
		}
		for _, o := range c.Evidence.Occurrences {
			lines := strings.Split(cookbookFile(t, root, o.Location), "\n")
			if o.Line < 1 || o.Line > len(lines) || !strings.Contains(lines[o.Line-1], cookbookRef(c)) {
				t.Errorf("component %s: %s line %d is not a line naming it", c.Name, o.Location, o.Line)
			}
		}
	}
	want := map[string]comp{
		"golang":      {"container", "1.22", ""},
		"alpine":      {"container", "", "no-exact-written-version"},
		"example/web": {"container", "1.0", ""},
		"checkout":    {"library", "", "no-exact-written-version"},
		"y":           {"library", "", "no-exact-written-version"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("components %v, want %v", got, want)
	}
	// Coverage: the aggregate is incomplete, and the file no dialect reads is named as a stop.
	var unclassified bool
	for _, p := range d.Metadata.Properties {
		unclassified = unclassified || p.Name == "fathom:coverage-stop" && strings.Contains(p.Value, `"notes.xyz"`) && strings.Contains(p.Value, "unclassified")
	}
	if len(d.Compositions) != 1 || d.Compositions[0].Aggregate != "incomplete" || !unclassified {
		t.Errorf("compositions %+v, notes.xyz stop %v: want one incomplete aggregate and notes.xyz named", d.Compositions, unclassified)
	}
}

// cookbookImportGraph reads the fixture's TypeScript and Python files for in-tree imports and returns file -> files
// it imports, the way a reader of the source would, with no use of the graph verbs.
func cookbookImportGraph(t *testing.T, root string) map[string][]string {
	t.Helper()
	tsImport := regexp.MustCompile(`(?m)^import .* from "(\.[^"]*)";`)
	pyImport := regexp.MustCompile(`(?m)^(?:from|import) ([A-Za-z_][A-Za-z0-9_]*)`)
	g := map[string][]string{}
	err := filepath.WalkDir(root, func(p string, de os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if de.IsDir() {
			if rel == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		src := cookbookFile(t, root, rel)
		switch path.Ext(rel) {
		case ".ts":
			for _, m := range tsImport.FindAllStringSubmatch(src, -1) {
				g[rel] = append(g[rel], path.Join(path.Dir(rel), m[1])+".ts")
			}
		case ".py":
			for _, m := range pyImport.FindAllStringSubmatch(src, -1) {
				if _, err := os.Stat(filepath.Join(root, path.Dir(rel), m[1]+".py")); err == nil {
					g[rel] = append(g[rel], path.Join(path.Dir(rel), m[1]+".py"))
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// cookbookReach returns the files reachable from seed over g (forward), or that reach seed (reverse), seed included.
func cookbookReach(g map[string][]string, seed string, reverse bool) []string {
	adj := map[string][]string{}
	for from, tos := range g {
		for _, to := range tos {
			if reverse {
				adj[to] = append(adj[to], from)
			} else {
				adj[from] = append(adj[from], to)
			}
		}
	}
	seen := map[string]bool{seed: true}
	queue := []string{seed}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		for _, m := range adj[n] {
			if !seen[m] {
				seen[m] = true
				queue = append(queue, m)
			}
		}
	}
	var out []string
	for n := range seen {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

type cookbookStopper struct {
	ID    string `json:"id"`
	Stops []struct {
		Code string `json:"code"`
		Line int    `json:"line"`
	} `json:"stops"`
}

func (s cookbookStopper) has(code string, line int) bool {
	for _, st := range s.Stops {
		if st.Code == code && st.Line == line {
			return true
		}
	}
	return false
}

type cookbookClosure struct {
	Seeds    []string `json:"seeds"`
	Reverse  bool     `json:"reverse"`
	Complete bool     `json:"complete"`
	Nodes    []struct {
		Path  string `json:"path"`
		Depth int    `json:"depth"`
	} `json:"nodes"`
	Stoppers []cookbookStopper `json:"stoppers"`
}

func (c cookbookClosure) paths() []string {
	var out []string
	for _, n := range c.Nodes {
		out = append(out, n.Path)
	}
	sort.Strings(out)
	return out
}

func decodeClosure(t *testing.T, out string) cookbookClosure {
	t.Helper()
	var c cookbookClosure
	cookbookDecode(t, "closure", out, &c)
	return c
}

// checkCookbookClosure: recipe 22, web/index.ts forward. Nothing it imports is hidden, so complete is true and the
// set equals the transitive imports the regular-expression reader finds.
func checkCookbookClosure(t *testing.T, root, out string) {
	t.Helper()
	c := decodeClosure(t, out)
	want := cookbookReach(cookbookImportGraph(t, root), "web/index.ts", false)
	if !reflect.DeepEqual(want, []string{"web/index.ts", "web/lib.ts"}) {
		t.Fatalf("the oracle's closure of web/index.ts is %v", want)
	}
	if !c.Complete || c.Reverse || len(c.Stoppers) != 0 || !reflect.DeepEqual(c.paths(), want) {
		t.Errorf("closure of web/index.ts: complete %v, stoppers %d, nodes %v, want complete with exactly %v", c.Complete, len(c.Stoppers), c.paths(), want)
	}
}

func checkCookbookGoPackageClosure(t *testing.T, out string) {
	t.Helper()
	var c closureReport
	if err := json.Unmarshal([]byte(out), &c); err != nil {
		t.Fatal(err)
	}
	var files, members []string
	for _, node := range c.Nodes {
		if node.Kind == "file" {
			files = append(files, node.Path)
		}
	}
	for _, arc := range c.Arcs {
		if arc.Detail == "package-member" {
			members = append(members, arc.To)
		}
	}
	slices.Sort(files)
	slices.Sort(members)
	if !c.Complete || len(c.Stoppers) != 0 || !slices.Equal(files, []string{"cmd/tool/main.go", "pkg/a.go", "svc/svc.go"}) ||
		!slices.Equal(members, []string{"f:pkg/a.go", "f:svc/svc.go"}) {
		t.Errorf("forward Go package closure: complete %v, files %v, members %v, stoppers %+v", c.Complete, files, members, c.Stoppers)
	}
}

// checkCookbookClosureFloor: recipe 22, app.py forward. The set is right as far as it goes (util.py, the one in-tree
// import) and complete is false because line 1 imports os, which the tree cannot place. An agent that stopped at the
// node list would call util.py the whole answer.
func checkCookbookClosureFloor(t *testing.T, root, out string) {
	t.Helper()
	c := decodeClosure(t, out)
	want := cookbookReach(cookbookImportGraph(t, root), "app.py", false)
	var stop bool
	for _, s := range c.Stoppers {
		stop = stop || s.ID == "f:app.py" && s.has("outside-tree", 1)
	}
	if c.Complete || !stop || !reflect.DeepEqual(c.paths(), want) || !reflect.DeepEqual(want, []string{"app.py", "util.py"}) {
		t.Errorf("closure of app.py: complete %v, outside-tree stop at app.py:1 %v, nodes %v (want %v, incomplete)", c.Complete, stop, c.paths(), want)
	}
}

// checkCookbookClosureReverse: recipe 22, what depends on web/lib.ts. web/index.ts is the one importer in the
// oracle and is found at depth 1. Configuration files and directory imports can still hide another importer.
func checkCookbookClosureReverse(t *testing.T, root, out string) {
	t.Helper()
	c := decodeClosure(t, out)
	want := cookbookReach(cookbookImportGraph(t, root), "web/lib.ts", true)
	var index int = -1
	for _, n := range c.Nodes {
		if n.Path == "web/index.ts" {
			index = n.Depth
		}
	}
	var dirStop bool
	for _, s := range c.Stoppers {
		dirStop = dirStop || strings.HasPrefix(s.ID, "d:") && s.has("directory-dependency", 0)
	}
	if !c.Reverse || c.Complete || len(c.Stoppers) == 0 || !dirStop || index != 1 || !reflect.DeepEqual(c.paths(), want) {
		t.Errorf("reverse closure of web/lib.ts: complete %v, stoppers %d, directory stop %v, index.ts depth %d, nodes %v, want floor %v", c.Complete, len(c.Stoppers), dirStop, index, c.paths(), want)
	}
}

type cookbookCycles struct {
	Complete   bool `json:"complete"`
	FilesRead  int  `json:"files_read"`
	Components []struct {
		Nodes []string `json:"nodes"`
		Arcs  []struct {
			From, To string
			Line     int
		} `json:"arcs"`
	} `json:"components"`
	Stoppers []cookbookStopper `json:"stoppers"`
}

// checkCookbookCycles: recipe 23, the whole tree. No cycle is named, and the answer is incomplete, so it does not
// say the tree has none: the stoppers are the files and imports that could hide one.
func checkCookbookCycles(t *testing.T, root, out string) {
	t.Helper()
	var c cookbookCycles
	cookbookDecode(t, "cycles", out, &c)
	g := cookbookImportGraph(t, root)
	for from, tos := range g {
		for _, to := range tos {
			if slices.Contains(cookbookReach(g, to, false), from) {
				t.Fatalf("the fixture has an import cycle through %s, and the recipe says it has none", from)
			}
		}
	}
	if len(c.Components) != 0 || c.Complete || len(c.Stoppers) == 0 {
		t.Errorf("whole-tree cycles: %d components, complete %v, %d stoppers, want none named and incomplete", len(c.Components), c.Complete, len(c.Stoppers))
	}
}

// checkCookbookCyclesSubtree: recipe 23, web/ alone. Nothing in it is hidden, so "no cycle" is a sound answer.
func checkCookbookCyclesSubtree(t *testing.T, root, out string) {
	t.Helper()
	var c cookbookCycles
	cookbookDecode(t, "cycles", out, &c)
	if len(c.Components) != 0 || !c.Complete || len(c.Stoppers) != 0 || c.FilesRead != 2 {
		t.Errorf("cycles under web: %d components, complete %v, %d stoppers, %d files read, want none, complete, none, 2", len(c.Components), c.Complete, len(c.Stoppers), c.FilesRead)
	}
}

// checkCookbookCyclesFound: recipe 23, a scratch directory whose a.py imports b and b.py imports a (line 1 of each,
// written by the recipe itself).
func checkCookbookCyclesFound(t *testing.T, out string) {
	t.Helper()
	var c cookbookCycles
	cookbookDecode(t, "cycles", out, &c)
	if len(c.Components) != 1 || !c.Complete || len(c.Stoppers) != 0 {
		t.Fatalf("cycles found: %d components, complete %v: %s", len(c.Components), c.Complete, out)
	}
	comp := c.Components[0]
	type arc struct {
		From, To string
		Line     int
	}
	var arcs []arc
	for _, a := range comp.Arcs {
		arcs = append(arcs, arc{a.From, a.To, a.Line})
	}
	if !reflect.DeepEqual(comp.Nodes, []string{"f:a.py", "f:b.py"}) ||
		!reflect.DeepEqual(arcs, []arc{{"f:a.py", "f:b.py", 1}, {"f:b.py", "f:a.py", 1}}) {
		t.Errorf("the cycle is %v with arcs %v", comp.Nodes, arcs)
	}
}

type cookbookPath struct {
	From, To string
	Found    bool `json:"found"`
	Complete bool `json:"complete"`
	Arcs     []struct {
		From, To string
		Line     int
	} `json:"arcs"`
	Stoppers []cookbookStopper `json:"stoppers"`
}

// checkCookbookPaths: recipe 24, app.py to util.py. The path is the one the oracle finds (one arc, line 2) and it is
// found, but complete is false: a hidden import at app.py line 1 could, in principle, give a shorter path.
func checkCookbookPaths(t *testing.T, root, out string) {
	t.Helper()
	var p cookbookPath
	cookbookDecode(t, "paths", out, &p)
	g := cookbookImportGraph(t, root)
	reachable := cookbookReach(g, "app.py", false)
	if !reflect.DeepEqual(reachable, []string{"app.py", "util.py"}) {
		t.Fatalf("oracle reach of app.py is %v", reachable)
	}
	if !p.Found || p.Complete || len(p.Arcs) != 1 || p.Arcs[0].From != "f:app.py" || p.Arcs[0].To != "f:util.py" || p.Arcs[0].Line != 2 {
		t.Errorf("paths app.py util.py: found %v complete %v arcs %+v", p.Found, p.Complete, p.Arcs)
	}
}

// checkCookbookPathsNone: recipe 24, web/index.ts to util.py. The oracle finds no import chain and the answer is
// complete, so not found is a sound "no path". An incomplete not-found would not be.
func checkCookbookPathsNone(t *testing.T, root, out string) {
	t.Helper()
	var p cookbookPath
	cookbookDecode(t, "paths", out, &p)
	for _, n := range cookbookReach(cookbookImportGraph(t, root), "web/index.ts", false) {
		if n == "util.py" {
			t.Fatalf("the oracle finds a chain from web/index.ts to util.py")
		}
	}
	if p.Found || !p.Complete || len(p.Arcs) != 0 || len(p.Stoppers) != 0 {
		t.Errorf("paths web/index.ts util.py: found %v complete %v stoppers %d, want not found and complete", p.Found, p.Complete, len(p.Stoppers))
	}
}

// The two edits recipe 25 makes to its copy of the working tree: one Go file added and one removed. The oracle
// builds the same new tree from these constants and the fixture files on disk, so a drift between the recipe's
// text and this pair fails the line and name comparison below.
const (
	reviewAddedPath   = "pkg/c.go"
	reviewAddedSrc    = "package pkg\n\nfunc C() {}\n"
	reviewRemovedPath = "svc/svc.go"
)

// reviewTreeFile is one file of an oracle tree: its bytes and its executable bit.
type reviewTreeFile struct {
	src  []byte
	exec bool
}

// reviewOracleTrees builds the two trees recipe 25 compares, without the verb. Old is HEAD, read with git ls-tree
// and git show. New is the working tree on disk without .git, with the recipe's two edits applied.
func reviewOracleTrees(t *testing.T, root string) (old, cur map[string]reviewTreeFile) {
	t.Helper()
	listing, errOut, code := runIn(root, "git", "ls-tree", "-r", "-z", "HEAD")
	if code != 0 {
		t.Fatalf("git ls-tree: %s", errOut)
	}
	old = map[string]reviewTreeFile{}
	for _, rec := range strings.Split(listing, "\x00") {
		if rec == "" {
			continue
		}
		meta, name, ok := strings.Cut(rec, "\t")
		if !ok {
			t.Fatalf("unexpected git ls-tree record %q", rec)
		}
		body, errOut, code := runIn(root, "git", "show", "HEAD:"+name)
		if code != 0 {
			t.Fatalf("git show HEAD:%s: %s", name, errOut)
		}
		old[name] = reviewTreeFile{src: []byte(body), exec: strings.HasPrefix(meta, "100755")}
	}
	cur = map[string]reviewTreeFile{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		cur[filepath.ToSlash(rel)] = reviewTreeFile{src: b, exec: info.Mode()&0o111 != 0}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cur[reviewRemovedPath]; !ok {
		t.Fatalf("the fixture must hold %s for the recipe to remove", reviewRemovedPath)
	}
	if _, ok := cur[reviewAddedPath]; ok {
		t.Fatalf("the fixture must not hold %s: the recipe adds it", reviewAddedPath)
	}
	delete(cur, reviewRemovedPath)
	cur[reviewAddedPath] = reviewTreeFile{src: []byte(reviewAddedSrc)}
	return old, cur
}

// goFuncLines returns, per top-level func, its first and last line from go/parser.
func goFuncLines(t *testing.T, src []byte) map[string][2]int {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "a.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][2]int{}
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok {
			out[fd.Name.Name] = [2]int{fset.Position(fd.Pos()).Line, fset.Position(fd.End()).Line}
		}
	}
	return out
}

// goFuncSignatures maps each top-level func name to its source text from the func keyword to the body's opening
// brace, trimmed, read with go/parser (the oracle for a symbol's signature text).
func goFuncSignatures(t *testing.T, src []byte) map[string]string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "a.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
			out[fd.Name.Name] = strings.TrimSpace(string(src[fset.Position(fd.Pos()).Offset:fset.Position(fd.Body.Lbrace).Offset]))
		}
	}
	return out
}

// reviewSymbolKey names one symbol change as "path kind name".
func reviewSymbolKey(path, kind, name string) string { return path + " " + kind + " " + name }

// checkCookbookReview: recipe 25. review (provisional, LX-43a verdict MISS) composes one document for two trees.
// The test asserts only what the core makes exact and compares each of those sections with an oracle that does
// not use the verb: file added, removed and changed by byte and mode comparison of the two trees, the per-side
// dialect from the file extension, Go symbol changes by go/parser token streams (with their lines), and the
// non-Go changed files as unknown. The properties section is not graded here: B7 was not reached, so the test
// only requires that a "yes" is never false (symbol_set yes would be false here) and that new_syntax_error follows
// its syntax section (N43e-D8). A tree compared with itself must report nothing, so the oracle is not vacuous.
func checkCookbookReview(t *testing.T, root, out string) {
	t.Helper()
	old, cur := reviewOracleTrees(t, root)

	var wantAdded, wantRemoved, wantChanged []string
	for name, n := range cur {
		o, ok := old[name]
		switch {
		case !ok:
			wantAdded = append(wantAdded, name)
		case sha256.Sum256(o.src) != sha256.Sum256(n.src) || o.exec != n.exec:
			wantChanged = append(wantChanged, name)
		}
	}
	for name := range old {
		if _, ok := cur[name]; !ok {
			wantRemoved = append(wantRemoved, name)
		}
	}
	sort.Strings(wantAdded)
	sort.Strings(wantRemoved)
	sort.Strings(wantChanged)
	if !reflect.DeepEqual(wantAdded, []string{reviewAddedPath}) || !reflect.DeepEqual(wantRemoved, []string{reviewRemovedPath}) ||
		!reflect.DeepEqual(wantChanged, []string{"app.py", "pkg/a.go", "util.py"}) {
		t.Fatalf("oracle: added %v removed %v changed %v, want the recipe's edit and the fixture's three changed files", wantAdded, wantRemoved, wantChanged)
	}

	var d struct {
		SchemaVersion int `json:"schema_version"`
		Header        struct {
			Old, New struct {
				Label string `json:"label"`
				Files int    `json:"files"`
			}
			Complete bool                            `json:"complete"`
			Refused  struct{ Old, New string }       `json:"refused"`
			Trust    []string                        `json:"trust"`
			Limits   []string                        `json:"limits_hit"`
			Skipped  []struct{ Path, Reason string } `json:"skipped"`
			Ambig    int                             `json:"ambiguous_moves"`
			Failures []json.RawMessage               `json:"failures"`
			Canceled bool                            `json:"canceled"`
		} `json:"header"`
		Files struct {
			Added, Removed, Changed []string
			Moved, Groups           []json.RawMessage
			Residuals               []json.RawMessage
		} `json:"files"`
		ChangedFiles []struct {
			Path   string `json:"path"`
			Status string `json:"status"`
			Old    *struct {
				Dialect  string `json:"dialect"`
				Complete bool   `json:"complete"`
			} `json:"old"`
			New *struct {
				Dialect  string `json:"dialect"`
				Complete bool   `json:"complete"`
			} `json:"new"`
		} `json:"changed_files"`
		Symbols struct {
			Files []struct {
				Path    string `json:"path"`
				Entries []struct {
					Kind     string `json:"kind"`
					Identity struct{ Dialect, Kind, Name, Owner string }
					Before   *struct {
						Signature string `json:"signature"`
						Line      int    `json:"line"`
						EndLine   int    `json:"end_line"`
					} `json:"before"`
					After *struct {
						Signature string `json:"signature"`
						Line      int    `json:"line"`
						EndLine   int    `json:"end_line"`
					} `json:"after"`
				} `json:"entries"`
			} `json:"files"`
			Residual []json.RawMessage               `json:"residual"`
			Unknown  []struct{ Path, Reason string } `json:"unknown_files"`
		} `json:"symbols"`
		Inputs           []json.RawMessage `json:"inputs"`
		InputsUnknown    []json.RawMessage `json:"inputs_unknown"`
		Resources        []json.RawMessage `json:"resources"`
		ResourcesUnknown []json.RawMessage `json:"resources_unknown"`
		Syntax           []json.RawMessage `json:"syntax"`
		Properties       map[string]string `json:"properties"`
	}
	cookbookDecode(t, "review", out, &d)

	// Header: the labels the recipe passed, the file count of each side, and no refusal, limit, skip, failure or
	// cancel. Both roots hold no .git, so the delta is complete and the exit is 0.
	h := d.Header
	if d.SchemaVersion != 1 || h.Old.Label != "HEAD" || h.New.Label != "tree" || h.Old.Files != len(old) || h.New.Files != len(cur) {
		t.Errorf("header labels/counts: schema %d old %+v new %+v, oracle %d and %d files", d.SchemaVersion, h.Old, h.New, len(old), len(cur))
	}
	if !h.Complete || h.Refused.Old != "" || h.Refused.New != "" || len(h.Trust) != 0 || len(h.Limits) != 0 || len(h.Skipped) != 0 ||
		h.Ambig != 0 || len(h.Failures) != 0 || h.Canceled {
		t.Errorf("header must read complete with no refusal, limit, skip, failure or cancel: %+v", h)
	}

	// Files: exactly the oracle's byte and mode comparison, and no move (the added and the removed file differ).
	if !reflect.DeepEqual(d.Files.Added, wantAdded) || !reflect.DeepEqual(d.Files.Removed, wantRemoved) || !reflect.DeepEqual(d.Files.Changed, wantChanged) {
		t.Errorf("files added %v removed %v changed %v, oracle %v %v %v", d.Files.Added, d.Files.Removed, d.Files.Changed, wantAdded, wantRemoved, wantChanged)
	}
	if len(d.Files.Moved) != 0 || len(d.Files.Groups) != 0 || len(d.Files.Residuals) != 0 {
		t.Errorf("no move, group or residual expected: %v %v %v", d.Files.Moved, d.Files.Groups, d.Files.Residuals)
	}
	// A Python module has no exact node, so the two changed Python files each leave one symbol out. Go leaves none.
	wantResidual := `[{"reason":"no-fingerprint","before":2,"after":2}]`
	residual, err := json.Marshal(d.Symbols.Residual)
	if err != nil || string(residual) != wantResidual {
		t.Errorf("symbols.residual %s, oracle %s (%v)", residual, wantResidual, err)
	}

	// Changed files: one row per changed path in path order, the side that exists and its dialect from the extension.
	dialect := func(p string) string {
		switch path.Ext(p) {
		case ".go":
			return "go"
		case ".py":
			return "python"
		}
		return "?"
	}
	all := append(append(append([]string{}, wantAdded...), wantRemoved...), wantChanged...)
	sort.Strings(all)
	status := map[string]string{reviewAddedPath: "added", reviewRemovedPath: "removed"}
	var gotPaths []string
	for _, c := range d.ChangedFiles {
		gotPaths = append(gotPaths, c.Path)
		want := status[c.Path]
		if want == "" {
			want = "changed"
		}
		if c.Status != want || (c.Old != nil) != (want != "added") || (c.New != nil) != (want != "removed") {
			t.Errorf("changed_files %s: status %q old %v new %v, oracle %q", c.Path, c.Status, c.Old != nil, c.New != nil, want)
			continue
		}
		for _, side := range []*struct {
			Dialect  string `json:"dialect"`
			Complete bool   `json:"complete"`
		}{c.Old, c.New} {
			if side != nil && (side.Dialect != dialect(c.Path) || !side.Complete) {
				t.Errorf("changed_files %s: dialect %q complete %v, oracle %q and complete", c.Path, side.Dialect, side.Complete, dialect(c.Path))
			}
		}
	}
	if !reflect.DeepEqual(gotPaths, all) {
		t.Errorf("changed_files paths %v, oracle %v", gotPaths, all)
	}

	// Symbols: for every Go path in the union, the func token streams of the two sides decide added, removed or
	// changed, and go/parser gives each side's first and last line.
	want := map[string][2]int{}                                                        // key -> lines (after for added and changed, before for removed)
	oldSigs, newSigs := map[string]map[string]string{}, map[string]map[string]string{} // path -> func name -> signature text
	var wantUnknown []string
	for _, p := range all {
		if dialect(p) != "go" {
			// Every other changed file is named: a Python one for what has no entry, the rest as not compared.
			reason := "dialect-unmeasured"
			if dialect(p) == "python" {
				reason = "absence-unmeasured"
			}
			wantUnknown = append(wantUnknown, p+" "+reason)
			continue
		}
		var oldTok, newTok map[string]string
		var oldLines, newLines map[string][2]int
		if o, ok := old[p]; ok {
			oldTok, oldLines = goFuncTokens(t, string(o.src)), goFuncLines(t, o.src)
			oldSigs[p] = goFuncSignatures(t, o.src)
		}
		if n, ok := cur[p]; ok {
			newTok, newLines = goFuncTokens(t, string(n.src)), goFuncLines(t, n.src)
			newSigs[p] = goFuncSignatures(t, n.src)
		}
		for name, tok := range newTok {
			if ot, ok := oldTok[name]; !ok {
				want[reviewSymbolKey(p, "added", name)] = newLines[name]
			} else if ot != tok {
				want[reviewSymbolKey(p, "changed", name)] = newLines[name]
			}
		}
		for name := range oldTok {
			if _, ok := newTok[name]; !ok {
				want[reviewSymbolKey(p, "removed", name)] = oldLines[name]
			}
		}
	}
	if len(want) != 4 {
		t.Fatalf("oracle: want symbols A and B changed, C added and Run removed, got %v", want)
	}
	// The one edited line of app.py is in Greeter.hello, so the method and its class changed. util.py lost a comment.
	want[reviewSymbolKey("app.py", "changed", "Greeter")] = [2]int{4, 6}
	want[reviewSymbolKey("app.py", "changed", "Greeter.hello")] = [2]int{5, 6}
	// A Python entry carries no signature text.
	oldSigs["app.py"], newSigs["app.py"] = map[string]string{}, map[string]string{}
	got := map[string][2]int{}
	for _, f := range d.Symbols.Files {
		for _, e := range f.Entries {
			k := reviewSymbolKey(f.Path, e.Kind, e.Identity.Name)
			goFunc := e.Identity.Dialect == "go" && e.Identity.Kind == "GoFunc"
			python := e.Identity.Dialect == "python" && f.Path == "app.py"
			if _, dup := got[k]; dup || !goFunc && !python {
				t.Errorf("symbol entry %s repeated or not a Go func or a Python symbol of app.py: %+v", k, e.Identity)
			}
			side := e.After
			if e.Kind == "removed" {
				side = e.Before
			}
			if side == nil || (e.Kind == "changed") != (e.Before != nil && e.After != nil) || (e.Kind == "added" && e.Before != nil) || (e.Kind == "removed" && e.After != nil) {
				t.Errorf("symbol entry %s: before/after sides do not fit the kind", k)
				continue
			}
			got[k] = [2]int{side.Line, side.EndLine}
			// The signature is exactly the declaration's source from "func" to the body's opening brace, trimmed.
			for _, c := range []struct {
				side *struct {
					Signature string `json:"signature"`
					Line      int    `json:"line"`
					EndLine   int    `json:"end_line"`
				}
				sigs map[string]map[string]string
			}{{e.Before, oldSigs}, {e.After, newSigs}} {
				if c.side != nil && c.side.Signature != c.sigs[f.Path][e.Identity.Name] {
					t.Errorf("symbol entry %s: signature %q, oracle %q", k, c.side.Signature, c.sigs[f.Path][e.Identity.Name])
				}
			}
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("symbols %v, oracle %v", got, want)
	}
	var gotUnknown []string
	for _, u := range d.Symbols.Unknown {
		gotUnknown = append(gotUnknown, u.Path+" "+u.Reason)
	}
	if !reflect.DeepEqual(gotUnknown, wantUnknown) {
		t.Errorf("unknown_files %v, oracle %v (every changed non-Go file is counted, none dropped)", gotUnknown, wantUnknown)
	}

	// Inputs and resources: no input or resource file changed. The unknown lists are read, not graded.
	if len(d.Inputs) != 0 || len(d.Resources) != 0 {
		t.Errorf("no input or resource changed, got %d and %d rows", len(d.Inputs), len(d.Resources))
	}

	// Properties: not graded (B7 not reached). A yes must never be false.
	for _, k := range []string{"symbol_set", "signature_text", "dependency_edges", "new_syntax_error", "external_inputs"} {
		if v := d.Properties[k]; v != "yes" && v != "no" && v != "unknown" {
			t.Errorf("property %s = %q, want yes, no or unknown", k, v)
		}
	}
	if d.Properties["symbol_set"] == "yes" {
		t.Errorf("symbol_set reads yes though the oracle adds C and removes Run: a false yes")
	}
	if d.Properties["dependency_edges"] == "yes" {
		t.Errorf("dependency_edges reads yes on a non-empty change: the contract never says yes there")
	}
	// N43e-D8: yes exactly when the syntax section lists a file, otherwise unknown, never no.
	wantSyntax := "unknown"
	if len(d.Syntax) != 0 {
		wantSyntax = "yes"
	}
	if d.Properties["new_syntax_error"] != wantSyntax {
		t.Errorf("new_syntax_error = %q with %d syntax entries, want %s", d.Properties["new_syntax_error"], len(d.Syntax), wantSyntax)
	}

	// Control: a tree compared with itself reports no change, so the oracle's lists are not vacuous.
	same := t.TempDir()
	for name, f := range cur {
		p := filepath.Join(same, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		mode := os.FileMode(0o644)
		if f.exec {
			mode = 0o755
		}
		if err := os.WriteFile(p, f.src, mode); err != nil {
			t.Fatal(err)
		}
	}
	selfOut, selfErr, code := runIn(root, "fathom-lang", "review", same, same)
	if code != 0 {
		t.Fatalf("review of a tree against itself: exit %d: %s", code, selfErr)
	}
	var self struct {
		Files   struct{ Added, Removed, Changed []string }
		Changed []json.RawMessage `json:"changed_files"`
		Symbols struct {
			Files []json.RawMessage `json:"files"`
		} `json:"symbols"`
	}
	cookbookDecode(t, "review self", selfOut, &self)
	if len(self.Files.Added)+len(self.Files.Removed)+len(self.Files.Changed)+len(self.Changed)+len(self.Symbols.Files) != 0 {
		t.Errorf("a tree against itself reports a change: %s", selfOut)
	}
}

// cookbookNeeds is the part of the needs report recipe 26 grades.
type cookbookNeeds struct {
	Provider string   `json:"provider"`
	Consumer []string `json:"consumer"`
	Complete bool     `json:"complete"`
	Needed   []string `json:"needed_directories"`
	Kept     []struct {
		Path   string `json:"path"`
		Unit   string `json:"unit"`
		Label  string `json:"label"`
		Reason string `json:"reason"`
		Chain  []struct {
			File string `json:"file"`
			Line int    `json:"line"`
			Kind string `json:"kind"`
		} `json:"chain"`
	} `json:"kept"`
	Stoppers []struct {
		Cause  string `json:"cause"`
		File   string `json:"file"`
		Line   int    `json:"line"`
		Detail string `json:"detail"`
	} `json:"stoppers"`
	OutsideModules []struct {
		Module string `json:"module"`
	} `json:"outside_modules"`
	ConsumerDirs []string `json:"consumer_directories"`
}

// checkCookbookNeedsKept asserts the kept set the recipe's tree makes true by construction: cmd/app/main.go imports
// lib/a on line 3 and nothing imports lib/b, so lib/a/a.go is the one file kept, as a member of the imported unit,
// and lib/b is not needed.
func checkCookbookNeedsKept(t *testing.T, n cookbookNeeds, out string) {
	t.Helper()
	if n.Provider != "lib" || !reflect.DeepEqual(n.Needed, []string{"lib/a"}) ||
		!reflect.DeepEqual(n.ConsumerDirs, []string{"cmd/app"}) || len(n.Kept) != 1 || len(n.OutsideModules) != 0 {
		t.Fatalf("needs: provider %q, needed %v, consumer directories %v, %d kept, %d outside modules\n%s",
			n.Provider, n.Needed, n.ConsumerDirs, len(n.Kept), len(n.OutsideModules), out)
	}
	k := n.Kept[0]
	if k.Path != "lib/a/a.go" || k.Unit != "lib/a" || k.Label != "selected" || k.Reason != "unit member" ||
		len(k.Chain) != 1 || k.Chain[0].File != "cmd/app/main.go" || k.Chain[0].Line != 3 || k.Chain[0].Kind != "import" {
		t.Errorf("needs kept %+v, want lib/a/a.go, a selected unit member reached by the import on cmd/app/main.go line 3", k)
	}
}

// checkCookbookNeeds: recipe 26, the complete reading. No -consumer flag, no replace, no go.work and no vendor
// directory, so complete is true with no stopper.
func checkCookbookNeeds(t *testing.T, out string) {
	t.Helper()
	var n cookbookNeeds
	cookbookDecode(t, "needs", out, &n)
	if !n.Complete || len(n.Stoppers) != 0 || len(n.Consumer) != 0 {
		t.Errorf("needs: complete %v, stoppers %+v, consumer %v, want complete with no stopper\n%s", n.Complete, n.Stoppers, n.Consumer, out)
	}
	checkCookbookNeedsKept(t, n, out)
}

// checkCookbookNeedsStopper: recipe 26, the same tree read with -consumer cmd/app. The kept set is the same, and
// the reading is not complete with exactly one stopper: outside-complete-set, naming the -consumer flag.
func checkCookbookNeedsStopper(t *testing.T, out string) {
	t.Helper()
	var n cookbookNeeds
	cookbookDecode(t, "needs", out, &n)
	if n.Complete || len(n.Stoppers) != 1 || n.Stoppers[0].Cause != "outside-complete-set" ||
		!strings.Contains(n.Stoppers[0].Detail, "-consumer") || !reflect.DeepEqual(n.Consumer, []string{"cmd/app"}) {
		t.Errorf("needs -consumer: complete %v, stoppers %+v, consumer %v, want one outside-complete-set stopper naming -consumer\n%s",
			n.Complete, n.Stoppers, n.Consumer, out)
	}
	checkCookbookNeedsKept(t, n, out)
}

// checkCookbookNeedsCheck: recipe 26, the check (LX-68). Every provider file of the recipe's tree is proven or
// declared by construction: lib/a/a.go by the consumer's import, lib/tool/main.go through -entry (its chain starts
// with an entry step), lib/c/c.go through the entry's import, and lib/README.md by its declared line.
func checkCookbookNeedsCheck(t *testing.T, out string) {
	t.Helper()
	var n struct {
		cookbookNeeds
		Check struct {
			Verdict string `json:"verdict"`
			Counts  struct {
				Files, Proven, Declared, Unexplained, Absent int
			} `json:"counts"`
			Declared []struct {
				Path   string `json:"path"`
				Reason string `json:"reason"`
				Line   int    `json:"line"`
			} `json:"declared"`
		} `json:"check"`
	}
	cookbookDecode(t, "needs -check", out, &n)
	c := n.Check
	if c.Verdict != "pass" || c.Counts.Files != 4 || c.Counts.Proven != 3 || c.Counts.Declared != 1 || c.Counts.Unexplained != 0 ||
		c.Counts.Absent != 0 || len(c.Declared) != 1 || c.Declared[0].Path != "lib/README.md" || c.Declared[0].Line != 1 {
		t.Fatalf("needs -check: %+v\n%s", c, out)
	}
	entry := false
	for _, k := range n.Kept {
		if k.Path == "lib/tool/main.go" {
			entry = k.Reason == "unit member" && len(k.Chain) == 1 && k.Chain[0].Kind == "entry" && k.Chain[0].File == "lib/tool"
		}
	}
	if !entry || !n.Complete {
		t.Errorf("needs -check: complete %v, kept %+v, want lib/tool/main.go a unit member whose chain is one entry step", n.Complete, n.Kept)
	}
}

func checkCookbookNeedsExposure(t *testing.T, out string) {
	var report struct{ Exposure *exposureFixtureReport }
	cookbookDecode(t, "needs -exposure", out, &report)
	exposure := report.Exposure
	if exposure == nil || exposure.Totals == nil || exposure.Totals.Files != 2 || exposure.Totals.Bytes != 49 ||
		len(exposure.Directories) != 2 || len(exposure.DeclaredByReason) != 1 {
		t.Fatalf("unexpected exposure: %+v\n%s", exposure, out)
	}
	core, docs := exposure.Directories[0], exposure.Directories[1]
	if core.Directory != "lib/core" || core.ChainLength != 1 || core.ChainStart != "main.go" ||
		len(core.ByProof) != 1 || core.ByProof[0].Proof != "import" || docs.Directory != "lib/docs" ||
		exposure.DeclaredByReason[0].Reason != "read by people" {
		t.Errorf("unexpected directory ranking or proof: %+v", exposure)
	}
	goPackages := exposure.GoPackages
	if len(goPackages) != 1 || goPackages[0].Directory != "lib/core" ||
		!slices.Equal(goPackages[0].DeclaredNames, []string{"Idle", "Run"}) ||
		!goPackages[0].WrittenComplete || goPackages[0].WrittenShare == nil || *goPackages[0].WrittenShare != 0.5 ||
		len(goPackages[0].WrittenNames) != 1 || goPackages[0].WrittenNames[0].Name != "Run" ||
		goPackages[0].WrittenNames[0].ConsumerFiles != 1 {
		t.Errorf("unexpected Go package names: %+v", goPackages)
	}
}

// checkCookbookNeedsWritten: recipe 26, -written (LX-69a). lib/README.md is proven by the line of docs/guide.md
// that names it; lib/b/b.go is named too but a Go file is never kept by a written path, so it is listed in
// written_go and stays unexplained (fail, exit 1); lib.keep is excluded and echoed.
func checkCookbookNeedsWritten(t *testing.T, out string) {
	t.Helper()
	var n struct {
		cookbookNeeds
		Check struct {
			Verdict     string   `json:"verdict"`
			Unexplained []string `json:"unexplained"`
			Counts      struct {
				ProvenWritten *int `json:"proven_written"`
			} `json:"counts"`
		} `json:"check"`
		WrittenGo []struct {
			Path string `json:"path"`
		} `json:"written_go"`
		WrittenExclude []string `json:"written_exclude"`
	}
	cookbookDecode(t, "needs -written", out, &n)
	written := false
	for _, k := range n.Kept {
		if k.Path == "lib/README.md" {
			written = k.Reason == "written path" && len(k.Chain) == 1 && k.Chain[0].File == "docs/guide.md" && k.Chain[0].Line == 1
		}
	}
	c := n.Check
	if !written || c.Verdict != "fail" || c.Counts.ProvenWritten == nil || *c.Counts.ProvenWritten != 1 ||
		len(c.Unexplained) != 1 || c.Unexplained[0] != "lib/b/b.go" || len(n.WrittenGo) != 1 || n.WrittenGo[0].Path != "lib/b/b.go" ||
		len(n.WrittenExclude) != 1 || n.WrittenExclude[0] != "lib.keep" {
		t.Fatalf("needs -written: kept %+v check %+v written_go %+v\n%s", n.Kept, c, n.WrittenGo, out)
	}
}
