package main

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

var tsconfigRoot = filepath.Join("testdata", "graph-tsconfig")

// allDepsKinds is the closed set of deps.Kind wire values, sorted.
var allDepsKinds = []string{"build-input", "config-ref", "embed", "exec", "import", "include"}

type depsKindsDoc struct {
	DepsKinds []string `json:"deps_kinds"`
	graphDoc
}

func decodeDepsKinds(t *testing.T, out string) depsKindsDoc {
	t.Helper()
	var d depsKindsDoc
	if err := json.Unmarshal([]byte(out), &d); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if err := json.Unmarshal([]byte(out), &d.graphDoc); err != nil {
		t.Fatal(err)
	}
	return d
}

func (d depsKindsDoc) details() []string {
	var out []string
	for _, a := range d.Arcs {
		out = append(out, a.Detail)
	}
	return out
}

// The closed set is the deps package's own: a Kind added there fails here.
func TestDepsKindsClosedSetMatchesDepsPackage(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "../../pkg/lang/deps/types.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			vs := spec.(*ast.ValueSpec)
			if id, ok := vs.Type.(*ast.Ident); ok && id.Name == "Kind" {
				for _, v := range vs.Values {
					kinds = append(kinds, strings.Trim(v.(*ast.BasicLit).Value, `"`))
				}
			}
		}
	}
	slices.Sort(kinds)
	if !slices.Equal(kinds, allDepsKinds) || !slices.Equal(depsKindNames, allDepsKinds) {
		t.Fatalf("deps.Kind %v, depsKindNames %v, want %v", kinds, depsKindNames, allDepsKinds)
	}
}

// F33-R3: without -deps-kinds the verbs follow the load arcs only.
var defaultLoadKinds = []string{"build-input", "embed", "import"}

func TestClosureDepsKindsDefaultIsLoadArcs(t *testing.T) {
	def, _, code := runGraph(t, "closure", "-root", tsconfigRoot, "src/a.ts")
	if code != 0 {
		t.Fatal(code)
	}
	explicit, _, _ := runGraph(t, "closure", "-root", tsconfigRoot, "-deps-kinds", strings.Join(defaultLoadKinds, ","), "src/a.ts")
	if def != explicit {
		t.Errorf("default differs from the explicit load list:\n%s\n%s", def, explicit)
	}
	if got := decodeDepsKinds(t, def).DepsKinds; !slices.Equal(got, defaultLoadKinds) {
		t.Errorf("deps_kinds %v, want %v", got, defaultLoadKinds)
	}
	// Every kind stays expressible, and config-ref, include and exec are opt-in.
	all, _, _ := runGraph(t, "closure", "-root", tsconfigRoot, "-deps-kinds", strings.Join(allDepsKinds, ","), "src/a.ts")
	if got := decodeDepsKinds(t, all).DepsKinds; !slices.Equal(got, allDepsKinds) {
		t.Errorf("every-kind deps_kinds %v, want %v", got, allDepsKinds)
	}
	for _, opt := range []string{"config-ref", "include", "exec"} {
		if slices.Contains(defaultLoadKinds, opt) {
			t.Errorf("%s must be opt-in", opt)
		}
		out, _, code := runGraph(t, "closure", "-root", tsconfigRoot, "-deps-kinds", opt, "src/a.ts")
		if code != 0 {
			t.Fatalf("%s: exit %d", opt, code)
		}
		if got := decodeDepsKinds(t, out).DepsKinds; !slices.Equal(got, []string{opt}) {
			t.Errorf("%s: deps_kinds %v", opt, got)
		}
	}
	for _, verb := range [][]string{{"cycles", "-root", tsconfigRoot}, {"paths", "-root", tsconfigRoot, "src/a.ts", "src/b.ts"}} {
		out, _, _ := runGraph(t, verb...)
		if got := decodeDepsKinds(t, out).DepsKinds; !slices.Equal(got, defaultLoadKinds) {
			t.Errorf("%s: deps_kinds %v, want %v", verb[0], got, defaultLoadKinds)
		}
	}
}

func TestGraphUsageAndSchemaStateDefaultKinds(t *testing.T) {
	for _, verb := range []string{"closure", "cycles", "paths"} {
		_, errw, _ := runGraph(t, verb, "-h")
		out, _, _ := runGraph(t, verb, "-h")
		if !strings.Contains(out+errw, "import, embed, build-input") {
			t.Errorf("%s usage does not state the default kinds", verb)
		}
		sch, _, _ := runGraph(t, "schema", verb)
		if !strings.Contains(sch, "import, embed, build-input") {
			t.Errorf("%s schema does not state the default kinds", verb)
		}
	}
	// K151: the top-level help names -deps-kinds on every graph synopsis and
	// states the load-arc default and the opt-in kinds.
	out, errw, _ := runGraph(t, "-h")
	top := out + errw
	for _, verb := range []string{"closure", "cycles", "paths"} {
		i := strings.Index(top, "fathom-lang "+verb+" [")
		if i < 0 {
			t.Fatalf("top-level usage has no %s synopsis", verb)
		}
		line := top[i:]
		if j := strings.Index(line, "\n  fathom-lang "); j >= 0 {
			line = line[:j]
		}
		if !strings.Contains(line, "-deps-kinds LIST") {
			t.Errorf("top-level %s synopsis omits -deps-kinds: %q", verb, line)
		}
	}
	if !strings.Contains(top, "import, embed, build-input") || !strings.Contains(top, "config-ref, include and exec") {
		t.Error("top-level help does not state the default deps kinds and the opt-in kinds")
	}
}

func TestClosureDepsKindsEachKindSelectsOnlyItsArcs(t *testing.T) {
	for _, kind := range allDepsKinds {
		out, errw, code := runGraph(t, "closure", "-root", graphRoot, "-trust-unmeasured", "go", "-deps-kinds", kind, "main.go")
		if code != 0 {
			t.Fatalf("%s: exit %d: %s", kind, code, errw)
		}
		d := decodeDepsKinds(t, out)
		if !slices.Equal(d.DepsKinds, []string{kind}) {
			t.Errorf("%s: deps_kinds %v", kind, d.DepsKinds)
		}
		memberArcs := 0
		for _, arc := range d.Arcs {
			if kind == "import" && arc.Detail == "package-member" && arc.Kind == "deps" &&
				arc.From == "d:lib/" && arc.To == "f:lib/lib.go" && arc.Line == 0 {
				memberArcs++
				continue
			}
			if arc.Detail != kind {
				t.Errorf("%s: unexpected arc followed: %+v", kind, arc)
			}
		}
		if kind == "import" && memberArcs != 1 {
			t.Errorf("import reached %d package members, want only lib/lib.go", memberArcs)
		}
		hasDir := slices.Contains(d.nodeIDs(), "d:lib/")
		if kind == "import" && !hasDir {
			t.Errorf("import must reach the directory lib/")
		}
		if kind != "import" && hasDir {
			t.Errorf("%s must not expand the import directory", kind)
		}
	}
	// Two kinds are a union, reported sorted whatever the flag order.
	out, _, _ := runGraph(t, "closure", "-root", graphRoot, "-trust-unmeasured", "go", "-deps-kinds", "import,config-ref", "main.go")
	if got := decodeDepsKinds(t, out).DepsKinds; !slices.Equal(got, []string{"config-ref", "import"}) {
		t.Errorf("deps_kinds %v", got)
	}
}

func TestGraphAdapterDirectoryStopFollowsEdgeKind(t *testing.T) {
	tree := graphTree{
		Inventory: []string{"ctx/a", "main.go"},
		Deps: []deps.FileDeps{{Path: "main.go", Edges: []deps.Edge{
			{Kind: deps.KindBuildInput, To: "ctx", Resolution: deps.ResolvedDirectory, Line: 1},
		}}},
	}
	imp := buildGraph(tree, graphKinds{Deps: true, DepsKinds: []string{"import"}}, lang.CapabilityMatrix{})
	if _, ok := nodeByID(imp.g, "d:ctx/"); ok {
		t.Error("an import-only graph expanded a build-input directory")
	}
	bi := buildGraph(tree, graphKinds{Deps: true, DepsKinds: []string{"build-input"}}, lang.CapabilityMatrix{})
	if !hasArc(bi.g, "f:main.go", "d:ctx/", "deps") || hasArc(bi.g, "d:ctx/", "f:ctx/a", "deps") {
		t.Error("a build-input graph must end at the directory")
	}
}

// Every-kind TypeScript closures reach package.json and tsconfig.json by
// config-ref and stop there. The default load arcs do not.
func TestClosureDepsKindsImportOnlyDoesNotReachConfig(t *testing.T) {
	out, _, code := runGraph(t, "closure", "-root", tsconfigRoot, "src/a.ts")
	if code != 0 {
		t.Fatal(code)
	}
	def := decodeDepsKinds(t, out)
	if !def.Complete {
		t.Errorf("default closure must be complete: %+v", def.Stoppers)
	}
	for _, id := range []string{"f:package.json", "f:tsconfig.json"} {
		if slices.Contains(def.nodeIDs(), id) {
			t.Errorf("default closure must not reach %s by config-ref: %v", id, def.nodeIDs())
		}
	}
	out, _, _ = runGraph(t, "closure", "-root", tsconfigRoot, "-deps-kinds", strings.Join(allDepsKinds, ","), "src/a.ts")
	every := decodeDepsKinds(t, out)
	if every.Complete {
		t.Error("every-kind closure must stop at the config files")
	}
	for _, id := range []string{"f:package.json", "f:tsconfig.json"} {
		if !slices.Contains(every.nodeIDs(), id) || len(every.stopCodes(id)) == 0 {
			t.Errorf("every-kind closure should reach and stop at %s: %v", id, every.nodeIDs())
		}
	}
	out, _, code = runGraph(t, "closure", "-root", tsconfigRoot, "-deps-kinds", "import", "src/a.ts")
	if code != 0 {
		t.Fatal(code)
	}
	imp := decodeDepsKinds(t, out)
	if want := []string{"f:src/a.ts", "f:src/b.ts"}; !slices.Equal(imp.nodeIDs(), want) {
		t.Errorf("import-only nodes %v, want %v", imp.nodeIDs(), want)
	}
	if !imp.Complete || len(imp.Stoppers) != 0 {
		t.Errorf("import-only closure must be complete: %+v", imp.Stoppers)
	}
	// Unfollowed kinds still stop: config-ref alone reaches the configs.
	out, _, _ = runGraph(t, "closure", "-root", tsconfigRoot, "-deps-kinds", "config-ref", "src/a.ts")
	if cfg := decodeDepsKinds(t, out); cfg.Complete || slices.Contains(cfg.nodeIDs(), "f:src/b.ts") {
		t.Errorf("config-ref only: %v complete=%v", cfg.nodeIDs(), cfg.Complete)
	}
	// Reverse: what imports b.ts, without the config fan-in. Reverse
	// completeness is judged over every tree file outside the set. The JSON
	// config files are incomplete reads with no unknown (LX-58) whose
	// complete_kinds certifies import and embed, so an import-only or an
	// import-and-embed answer is complete (F31-R4).
	for _, kinds := range []string{"import", "embed,import"} {
		out, _, _ = runGraph(t, "closure", "-root", tsconfigRoot, "-reverse", "-deps-kinds", kinds, "src/b.ts")
		rev := decodeDepsKinds(t, out)
		if !slices.Equal(rev.nodeIDs(), []string{"f:src/a.ts", "f:src/b.ts"}) {
			t.Errorf("reverse %s nodes %v", kinds, rev.nodeIDs())
		}
		if got := rev.details(); !slices.Equal(got, []string{"import"}) {
			t.Errorf("reverse %s arcs %v, want the one import arc", kinds, got)
		}
		if !rev.Complete || len(rev.Stoppers) != 0 {
			t.Errorf("reverse %s closure must be complete: %+v", kinds, rev.Stoppers)
		}
		// Forward from a JSON file: it certifies the followed kinds, reads no
		// edge and stops nothing.
		out, _, _ = runGraph(t, "closure", "-root", tsconfigRoot, "-deps-kinds", kinds, "package.json")
		fwd := decodeDepsKinds(t, out)
		if !fwd.Complete || !slices.Equal(fwd.nodeIDs(), []string{"f:package.json"}) || len(fwd.details()) != 0 {
			t.Errorf("forward %s closure from package.json: nodes %v arcs %v complete %v; want the file alone, no arc, complete", kinds, fwd.nodeIDs(), fwd.details(), fwd.Complete)
		}
	}
	// Reverse over config-ref, the default load arcs and every kind, none of
	// which the JSON reader certifies: the config files outside the set stop
	// the answer, each with unmeasured-reader alone.
	for _, kinds := range []string{"config-ref", "", strings.Join(allDepsKinds, ",")} {
		args := []string{"closure", "-root", tsconfigRoot, "-reverse"}
		if kinds != "" {
			args = append(args, "-deps-kinds", kinds)
		}
		out, _, _ = runGraph(t, append(args, "src/b.ts")...)
		rev := decodeDepsKinds(t, out)
		if rev.Complete {
			t.Errorf("reverse %q closure must not be complete", kinds)
		}
		for _, id := range []string{"f:package.json", "f:tsconfig.json"} {
			if !slices.Equal(rev.stopCodes(id), []string{"unmeasured-reader"}) {
				t.Errorf("reverse %q closure should stop at %s with unmeasured-reader alone: %v", kinds, id, rev.stopCodes(id))
			}
		}
	}
	// Forward from a JSON file over config-ref: not certified, so incomplete.
	out, _, _ = runGraph(t, "closure", "-root", tsconfigRoot, "-deps-kinds", "config-ref", "package.json")
	if fwd := decodeDepsKinds(t, out); fwd.Complete || !slices.Equal(fwd.stopCodes("f:package.json"), []string{"unmeasured-reader"}) {
		t.Errorf("forward config-ref closure from package.json must stop at it: complete %v stops %v", fwd.Complete, fwd.stopCodes("f:package.json"))
	}
}

// An unknown on a reached file still stops the answer: the reader does not say
// which kind of arc it hides.
func TestClosureDepsKindsUnknownOnReachedFileStillStops(t *testing.T) {
	out, _, code := runGraph(t, "closure", "-root", graphRoot, "-deps-kinds", "import", "ts/index.ts")
	if code != 0 {
		t.Fatal(code)
	}
	d := decodeDepsKinds(t, out)
	if d.Complete || !slices.Contains(d.stopCodes("f:ts/index.ts"), "dynamic-import") {
		t.Errorf("a dynamic import must still stop an import-only closure: %+v", d.Stoppers)
	}
}

func TestPathsAndCyclesDepsKinds(t *testing.T) {
	out, _, _ := runGraph(t, "paths", "-root", tsconfigRoot, "src/a.ts", "tsconfig.json")
	if p := decodeDepsKinds(t, out); p.Found {
		t.Error("default paths must not follow the config-ref arc")
	}
	out, _, _ = runGraph(t, "paths", "-root", tsconfigRoot, "-deps-kinds", "config-ref", "src/a.ts", "tsconfig.json")
	if p := decodeDepsKinds(t, out); !p.Found {
		t.Error("opt-in config-ref paths should find the config-ref arc")
	}
	out, _, code := runGraph(t, "paths", "-root", tsconfigRoot, "-deps-kinds", "import", "src/a.ts", "tsconfig.json")
	if code != 0 {
		t.Fatal(code)
	}
	p := decodeDepsKinds(t, out)
	if p.Found || !p.Complete || !slices.Equal(p.DepsKinds, []string{"import"}) {
		t.Errorf("import-only paths: found=%v complete=%v kinds=%v", p.Found, p.Complete, p.DepsKinds)
	}
	out, _, code = runGraph(t, "cycles", "-root", tsconfigRoot, "-deps-kinds", "import")
	if code != 0 {
		t.Fatal(code)
	}
	c := decodeDepsKinds(t, out)
	if !slices.Equal(c.DepsKinds, []string{"import"}) || len(c.Components) != 0 {
		t.Errorf("cycles: %+v", c)
	}
	// The JSON config files certify import (complete_kinds, F31-R4), so an
	// import-only cycle search over them is complete.
	if !c.Complete || len(c.Stoppers) != 0 {
		t.Errorf("import-only cycles must be complete: %+v", c.Stoppers)
	}
	out, _, _ = runGraph(t, "cycles", "-root", filepath.Join("testdata", "graph"), "-deps-kinds", "config-ref")
	if c := decodeDepsKinds(t, out); len(c.Components) != 0 {
		t.Errorf("py import cycle must not appear under config-ref: %+v", c.Components)
	}
	out, _, _ = runGraph(t, "cycles", "-root", filepath.Join("testdata", "graph"))
	if c := decodeDepsKinds(t, out); len(c.Components) == 0 {
		t.Error("default cycles lost the python import cycle")
	}
}

func TestDepsKindsExitCodes(t *testing.T) {
	for _, c := range []struct {
		name string
		args []string
		code int
	}{
		{"unknown value", []string{"closure", "-root", graphRoot, "-deps-kinds", "import,nope", "main.go"}, 2},
		{"empty value", []string{"closure", "-root", graphRoot, "-deps-kinds", "", "main.go"}, 2},
		{"links only", []string{"closure", "-root", graphRoot, "-kinds", "links", "-deps-kinds", "import", "main.go"}, 2},
		{"order only", []string{"cycles", "-root", graphRoot, "-kinds", "order", "-deps-kinds", "import"}, 2},
		{"paths links only", []string{"paths", "-root", graphRoot, "-kinds", "links", "-deps-kinds", "import", "main.go", "go.mod"}, 2},
		{"deps and links", []string{"closure", "-root", graphRoot, "-kinds", "deps,links", "-deps-kinds", "import", "ts/util.ts"}, 0},
		{"valid", []string{"cycles", "-root", graphRoot, "-deps-kinds", "import,embed"}, 0},
	} {
		if _, errw, code := runGraph(t, c.args...); code != c.code {
			t.Errorf("%s: exit %d, want %d: %s", c.name, code, c.code, errw)
		}
	}
}

func TestDepsKindsEmptyWhenDepsNotSelected(t *testing.T) {
	out, _, code := runGraph(t, "closure", "-root", graphRoot, "-kinds", "order", ".github/workflows/ci.yml#ci.test")
	if code != 0 {
		t.Fatal(code)
	}
	if d := decodeDepsKinds(t, out); d.DepsKinds == nil || len(d.DepsKinds) != 0 {
		t.Errorf("deps_kinds %v, want an empty array", d.DepsKinds)
	}
}

func TestClosureDOTStatesDepsKinds(t *testing.T) {
	out, _, code := runGraph(t, "closure", "-root", tsconfigRoot, "-format", "dot", "-deps-kinds", "import,embed", "src/a.ts")
	if code != 0 {
		t.Fatal(code)
	}
	if !strings.HasPrefix(out, "// deps_kinds=embed,import\n") {
		t.Errorf("DOT header: %q", strings.SplitN(out, "\n", 3))
	}
	if err := checkDOT(out); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestDepsKindsDeterministicGOMAXPROCS(t *testing.T) {
	prev := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(prev)
	var first []string
	for _, procs := range []int{1, 4} {
		runtime.GOMAXPROCS(procs)
		var outs []string
		for _, c := range depsKindsCases {
			out, _, _ := runGraph(t, c.args...)
			outs = append(outs, out)
		}
		if first == nil {
			first = outs
			continue
		}
		for i := range outs {
			if outs[i] != first[i] {
				t.Errorf("%s differs between GOMAXPROCS 1 and 4", depsKindsCases[i].golden)
			}
		}
	}
}

// depsKindsCases are goldens of the filter, validated against the schemas too.
var depsKindsCases = []struct {
	golden string
	args   []string
}{
	{"graph-closure-depskinds-import.json", []string{"closure", "-root", tsconfigRoot, "-deps-kinds", "import", "src/a.ts"}},
	{"graph-closure-depskinds-import.dot", []string{"closure", "-root", tsconfigRoot, "-format", "dot", "-deps-kinds", "import", "src/a.ts"}},
	{"graph-cycles-depskinds.json", []string{"cycles", "-root", tsconfigRoot, "-deps-kinds", "import"}},
	{"graph-paths-depskinds.json", []string{"paths", "-root", tsconfigRoot, "-deps-kinds", "import", "src/a.ts", "tsconfig.json"}},
}

func TestDepsKindsGoldenAndSchema(t *testing.T) {
	check := map[string]func([]byte) error{}
	for _, name := range []string{"closure", "cycles", "paths"} {
		out, _, _ := runGraph(t, "schema", name)
		check[name] = schemaChecker(t, name, []byte(out))
	}
	for _, c := range depsKindsCases {
		out, errw, code := runGraph(t, c.args...)
		if code != 0 {
			t.Fatalf("%s: exit %d: %s", c.golden, code, errw)
		}
		checkGolden(t, c.golden, []byte(out))
		if strings.HasSuffix(c.golden, ".dot") {
			continue
		}
		if err := check[c.args[0]]([]byte(out)); err != nil {
			t.Errorf("%s fails its schema: %v", c.golden, err)
		}
		// deps_kinds is required, and only the closed set is accepted.
		var m map[string]any
		_ = json.Unmarshal([]byte(out), &m)
		bad := map[string]any{}
		for k, v := range m {
			bad[k] = v
		}
		bad["deps_kinds"] = []string{"nope"}
		raw, _ := json.Marshal(bad)
		if check[c.args[0]](raw) == nil {
			t.Errorf("%s: schema accepted an unknown deps kind", c.golden)
		}
		delete(bad, "deps_kinds")
		raw, _ = json.Marshal(bad)
		if check[c.args[0]](raw) == nil {
			t.Errorf("%s: schema does not require deps_kinds", c.golden)
		}
	}
}

// One edge of each kind, resolved to a file, a directory and an external: only
// the followed kinds leave an arc, and an unfollowed directory is not declared, and a followed one is never expanded.
func TestGraphAdapterEachKindFollowedOnlyWhenSelected(t *testing.T) {
	for _, kind := range allDepsKinds {
		k := deps.Kind(kind)
		tree := graphTree{
			Inventory: []string{"ctx/a", "main.go", "t.go"},
			Deps: []deps.FileDeps{{Path: "main.go", Edges: []deps.Edge{
				{Kind: k, To: "t.go", Resolution: deps.ResolvedFile, Line: 1},
				{Kind: k, To: "ctx", Resolution: deps.ResolvedDirectory, Line: 2},
				{Kind: k, To: "ext.example/x", Resolution: deps.ResolvedExternal, Line: 3},
			}}},
		}
		for _, sel := range allDepsKinds {
			g := buildGraph(tree, graphKinds{Deps: true, DepsKinds: []string{sel}}, lang.CapabilityMatrix{}).g
			want := sel == kind
			if got := hasArc(g, "f:main.go", "f:t.go", "deps"); got != want {
				t.Errorf("edge %s, filter %s: file arc %v, want %v", kind, sel, got, want)
			}
			if got := hasArc(g, "f:main.go", "d:ctx/", "deps"); got != want {
				t.Errorf("edge %s, filter %s: directory arc %v, want %v", kind, sel, got, want)
			}
			if hasArc(g, "d:ctx/", "f:ctx/a", "deps") {
				t.Errorf("edge %s, filter %s: a directory must not expand", kind, sel)
			}
		}
		g := buildGraph(tree, graphKinds{Deps: true, DepsKinds: []string{"embed", "import"}}, lang.CapabilityMatrix{}).g
		want := kind == "embed" || kind == "import"
		if got := hasArc(g, "f:main.go", "f:t.go", "deps"); got != want {
			t.Errorf("edge %s, filter embed,import: arc %v, want %v", kind, got, want)
		}
	}
}

func TestParseDepsKindsTrimsAndDedups(t *testing.T) {
	got, err := parseDepsKinds("import, embed,import")
	if err != nil || !slices.Equal(got, []string{"embed", "import"}) {
		t.Errorf("got %v, %v", got, err)
	}
}

// The default (nil DepsKinds) reaches build-input, embed and import arcs and
// drops config-ref, include and exec arcs, not only echoes the list.
func TestGraphAdapterDefaultFollowsLoadArcsOnly(t *testing.T) {
	for _, kind := range allDepsKinds {
		tree := graphTree{
			Inventory: []string{"main.go", "t.go"},
			Deps: []deps.FileDeps{{Path: "main.go", Edges: []deps.Edge{
				{Kind: deps.Kind(kind), To: "t.go", Resolution: deps.ResolvedFile, Line: 1},
			}}},
		}
		g := buildGraph(tree, graphKinds{Deps: true}, lang.CapabilityMatrix{}).g
		want := slices.Contains(defaultLoadKinds, kind)
		if got := hasArc(g, "f:main.go", "f:t.go", "deps"); got != want {
			t.Errorf("default, edge %s: arc %v, want %v", kind, got, want)
		}
		none := buildGraph(tree, graphKinds{Deps: true, DepsKinds: []string{"import"}}, lang.CapabilityMatrix{}).g
		if got := hasArc(none, "f:main.go", "f:t.go", "deps"); got != (kind == "import") {
			t.Errorf("import-only, edge %s: arc %v", kind, got)
		}
	}
}
