package deps_test

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// pageLoads is one seeded file: each line of it that loads something is one
// site. want names the local target of a site, or the unknown code after "?".
type pageLoads struct {
	src  []string
	want []string // by line; "" is a line that loads nothing
}

func pageRow(line, want string) [2]string { return [2]string{line, want} }

func pageFile(rows ...[2]string) pageLoads {
	var p pageLoads
	for _, r := range rows {
		p.src, p.want = append(p.src, r[0]), append(p.want, r[1])
	}
	return p
}

func TestPageDeps(t *testing.T) {
	const (
		remote  = "?external-unpinned"
		root    = "?unresolved-alias"
		odd     = "?unsupported-construct"
		missing = "?missing-config"
		dynamic = "?dynamic-import"
	)
	files := map[string]pageLoads{
		"p1.html": pageFile(
			pageRow(`<script src="js/a.js"></script>`, "js/a.js"),
			pageRow(`<script src="./js/b.js?v=2#x"></script>`, "js/b.js"),
			pageRow(`<link rel="stylesheet" href="css/s1.css">`, "css/s1.css"),
			pageRow(`<link rel="modulepreload" href="js/c.js">`, "js/c.js"),
			pageRow(`<link rel="icon" href="icon.png">`, ""),
			pageRow(`<!-- <script src="js/no.js"></script> -->`, ""),
			pageRow(`<script src="/js/a.js"></script>`, root),
			pageRow(`<script src="https://cdn.invalid/x.js"></script>`, remote),
			pageRow(`<script src="//cdn.invalid/y.js"></script>`, remote),
			pageRow(`<script src="js/{{.Name}}.js"></script>`, odd),
			pageRow(`<script src="js/gone.js"></script>`, missing),
			pageRow(`<script src="../out.js"></script>`, "?outside-tree"),
		),
		"p2.html": pageFile(
			pageRow(`<script type="module">`, ""),
			pageRow(`import "./js/a.js";`, "js/a.js"),
			pageRow(`export * from "./js/d.js";`, "js/d.js"),
			pageRow(`import("./js/e.js");`, "js/e.js"),
			pageRow(`import "/js/a.js";`, root),
			pageRow(`import "https://cdn.invalid/m.js";`, remote),
			pageRow(`</script>`, ""),
			pageRow(`<script>`, ""),
			pageRow(`import("./js/a.js"); const s = "import('./js/no.js')";`, dynamic),
			pageRow(`{{ end }}`, odd),
			pageRow(`</script>`, ""),
			pageRow(`<script type="application/ld+json">{"a":"import('x')"}</script>`, ""),
		),
		"sub/p3.html": pageFile(
			pageRow(`<script src="../js/a.js"></script>`, "js/a.js"),
			pageRow(`<link rel="alternate stylesheet" href="../css/s2.css"/>`, "css/s2.css"),
			pageRow(`<script src="own.js"></script>`, "sub/own.js"),
		),
		"p4.html": pageFile(
			pageRow(`<base href="sub/">`, odd),
			pageRow(`<script src="js/a.js"></script>`, odd),
			pageRow(`<link rel="stylesheet" href="css/s1.css">`, odd),
			pageRow(`<script type="module">import "./js/a.js";</script>`, odd),
		),
		"p5.html": pageFile(
			pageRow(`<script type="importmap">{"imports":{}}</script>`, odd),
			pageRow(`<script type="module">`, ""),
			pageRow(`import "bare";`, root),
			pageRow(`import "./js/b.js";`, "js/b.js"),
			pageRow(`</script>`, ""),
		),
		"p6.htm": pageFile(
			pageRow(`<style>`, ""),
			pageRow(`@import "css/s3.css";`, "css/s3.css"),
			pageRow(`{{ .Theme }}`, odd),
			pageRow(`</style>`, ""),
			pageRow(`<script src="js/e.js"></script>`, "js/e.js"),
		),
		"p7.html": pageFile(
			pageRow(`<script src="js/b.js"></script>`, "js/b.js"),
			pageRow(`{{ template "scripts" }}`, odd),
			pageRow(`<link rel="{{.Rel}}" href="css/s1.css">`, odd),
		),
		"p8.html": pageFile(
			pageRow(`<link href="css/s1.css" rel="STYLESHEET">`, "css/s1.css"),
			pageRow(`<script src="JS/a.js"></script>`, missing),
			pageRow(`<noscript><link rel="stylesheet" href="css/s5.css"></noscript>`, "css/s5.css"),
		),
		"css/s1.css": pageFile(
			pageRow(`@import "leaf.css";`, "css/leaf.css"),
			pageRow(`@import url(s4.css) screen;`, "css/s4.css"),
			pageRow(`@IMPORT url( "s5.css" );`, "css/s5.css"),
			pageRow(`/* @import "no.css"; */`, ""),
			pageRow(`a::after { content: "@import 'no.css'"; }`, ""),
		),
		"css/s2.css": pageFile(
			pageRow(`@import '/css/leaf.css';`, root),
			pageRow(`@import url(https://fonts.invalid/f.css);`, remote),
			pageRow(`@import "leaf.css";`, "css/leaf.css"),
		),
		"css/s3.css": pageFile(
			pageRow(`@import "gone.css";`, missing),
			pageRow(`b { background: url(x.png) }`, odd),
			pageRow(`{{ .Extra }}`, odd),
		),
		"css/s4.css":   pageFile(pageRow(`p {}`, "")),
		"css/s5.css":   pageFile(pageRow(`p {}`, "")),
		"css/leaf.css": pageFile(pageRow(`p {}`, "")),
	}
	tree := fstest.MapFS{}
	for name, f := range files {
		tree[name] = &fstest.MapFile{Data: []byte(strings.Join(f.src, "\n") + "\n")}
	}
	for _, name := range []string{"js/a.js", "js/b.js", "js/c.js", "js/d.js", "js/e.js", "sub/own.js"} {
		tree[name] = &fstest.MapFile{Data: []byte("export {}\n")}
	}
	reader, err := deps.New(deps.TrustUnmeasured("html"), deps.TrustUnmeasured("css"))
	if err != nil {
		t.Fatal(err)
	}
	read := func(name string, src []byte) deps.FileDeps {
		got, err := reader.ReadFile(context.Background(), tree, deps.Input{Path: name}, src)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	sites := 0
	for _, name := range slices.Sorted(maps.Keys(files)) {
		got := read(name, tree[name].Data)
		have := make([][]string, len(files[name].want))
		for _, e := range got.Edges {
			have[e.Line-1] = append(have[e.Line-1], e.To)
		}
		gaps := 0
		for _, u := range got.Unknowns {
			gaps++
			have[u.Line-1] = append(have[u.Line-1], "?"+string(u.Code))
		}
		for i, want := range files[name].want {
			if want != "" {
				sites++
			}
			if joined := strings.Join(have[i], " "); joined != want {
				t.Errorf("%s:%d: got %q, want %q", name, i+1, joined, want)
			}
		}
		if got.Complete != (gaps == 0) {
			t.Errorf("%s: complete=%t with %d unknowns", name, got.Complete, gaps)
		}
	}
	if sites < 30 {
		t.Fatalf("seeded %d sites", sites)
	}

	assertPageClosures(t, reader, tree, files)

	// An inline module agrees with the same code saved as a .js file.
	code := "import './js/a.js';\nimport 'bare';\nimport 'node:fs';\nimport('./js/' + x);\nexport * from './js/gone.js';\n"
	inline := read("m.html", []byte("<script type=module>"+code+"</script>"))
	saved, err := reader.ReadFile(context.Background(), tree, deps.Input{Path: "m.js"}, []byte(code))
	if err != nil {
		t.Fatal(err)
	}
	sitesOf := func(f deps.FileDeps) (out []string) {
		for _, e := range f.Edges {
			out = append(out, strings.Join([]string{"edge", e.Raw, e.To, string(e.Resolution), string(rune('0' + e.Line))}, " "))
		}
		for _, u := range f.Unknowns {
			out = append(out, strings.Join([]string{"unknown", u.Raw, string(u.Code), string(rune('0' + u.Line))}, " "))
		}
		return out
	}
	if a, b := sitesOf(inline), sitesOf(saved); !slices.Equal(a, b) || len(a) < 3 {
		t.Errorf("inline %q, saved %q", a, b)
	}

	// Without opting in, neither dialect claims complete.
	plain, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"p6.htm", "css/leaf.css"} {
		got, err := plain.ReadFile(context.Background(), tree, deps.Input{Path: name}, tree[name].Data)
		if err != nil || got.Complete || got.Measured {
			t.Errorf("%s: complete=%t measured=%t err=%v", name, got.Complete, got.Measured, err)
		}
	}
}

// assertPageClosures walks backwards from each seeded file that loads nothing,
// over the graph closure builds, and wants exactly the files that the table
// says reach it.
func assertPageClosures(t *testing.T, reader *deps.Reader, tree fstest.MapFS, files map[string]pageLoads) {
	t.Helper()
	var inputs []deps.Input
	for _, name := range slices.Sorted(maps.Keys(tree)) {
		inputs = append(inputs, deps.Input{Path: name})
	}
	reads, err := reader.ReadFiles(context.Background(), tree, inputs)
	if err != nil {
		t.Fatal(err)
	}
	graph := compose.BuildGraph(compose.Tree{Deps: reads}, compose.Kinds{Deps: true}, lang.CapabilityMatrix{})
	loads, loaders := map[string]bool{}, map[string][]string{}
	for name, f := range files {
		for _, want := range f.want {
			if want != "" && !strings.HasPrefix(want, "?") {
				loads[name] = true
				loaders[want] = append(loaders[want], name)
			}
		}
	}
	leaves := 0
	for leaf := range loaders {
		if loads[leaf] {
			continue
		}
		leaves++
		reached := map[string]bool{leaf: true}
		for queue := []string{leaf}; len(queue) > 0; queue = queue[1:] {
			for _, from := range loaders[queue[0]] {
				if !reached[from] {
					reached[from] = true
					queue = append(queue, from)
				}
			}
		}
		var want, got []string
		for name := range reached {
			want = append(want, "f:"+name)
		}
		walk, err := depgraph.Closure(graph.Digraph(), []string{"f:" + leaf}, depgraph.WalkOptions{Reverse: true})
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range walk.Nodes {
			got = append(got, n.ID)
		}
		slices.Sort(want)
		slices.Sort(got)
		if !slices.Equal(got, want) || walk.Complete {
			t.Errorf("reverse closure of %s: complete=%t nodes %v, want %v", leaf, walk.Complete, got, want)
		}
	}
	if leaves < 10 {
		t.Errorf("walked %d leaves", leaves)
	}
}
