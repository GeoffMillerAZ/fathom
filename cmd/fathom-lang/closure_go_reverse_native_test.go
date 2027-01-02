package main

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"io"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
)

// The native graph is independent of compose. It maps each active ordinary
// member to the files whose written import names that member's package.
type goReverseNative map[string][]string

func nativeGoDependents(t *testing.T, root, setting string) goReverseNative {
	t.Helper()
	parts := strings.Split(setting, "/")
	cmd := exec.CommandContext(t.Context(), "go", "list", "-e", "-json=Dir,ImportPath,GoFiles,CgoFiles,Imports,Error", "./...")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOOS="+parts[0], "GOARCH="+parts[1], "CGO_ENABLED="+parts[2], "GOWORK=off", "GOTOOLCHAIN=local", "GOFLAGS=-mod=readonly", "GOPROXY=off", "GOSUMDB=off")
	raw, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	members := map[string][]string{}
	importers := map[string][]string{}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	for {
		var pkg struct {
			Dir, ImportPath            string
			GoFiles, CgoFiles, Imports []string
			Error                      *struct{ Err string }
		}
		if err := dec.Decode(&pkg); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		if pkg.Error != nil {
			t.Fatalf("%s: %s", pkg.ImportPath, pkg.Error.Err)
		}
		dir, err := filepath.Rel(real, pkg.Dir)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		for _, name := range slices.Concat(pkg.GoFiles, pkg.CgoFiles) {
			file := path.Join(filepath.ToSlash(dir), name)
			members[pkg.ImportPath] = append(members[pkg.ImportPath], file)
			ast, err := parser.ParseFile(token.NewFileSet(), filepath.Join(pkg.Dir, name), nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, spec := range ast.Imports {
				imp, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					t.Fatal(err)
				}
				if imp == "C" {
					continue
				}
				if !slices.Contains(pkg.Imports, imp) {
					t.Fatalf("%s imports %s absent from native list", file, imp)
				}
				seen[imp] = true
				importers[imp] = append(importers[imp], file)
			}
		}
		for _, imp := range pkg.Imports {
			if imp != "C" && !seen[imp] {
				t.Fatalf("%s: missing written import %s", pkg.ImportPath, imp)
			}
		}
	}
	native := goReverseNative{}
	for pkg, files := range members {
		for _, file := range files {
			native[file] = importers[pkg]
		}
	}
	if len(native) == 0 {
		t.Fatal("no native Go files")
	}
	return native
}

func (g goReverseNative) dependents(seed string) map[string]bool {
	out := map[string]bool{seed: true}
	queue := []string{seed}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, from := range g[current] {
			if !out[from] {
				out[from] = true
				queue = append(queue, from)
			}
		}
	}
	delete(out, seed)
	return out
}

// Limit both sides of the comparison to paths through ordinary files
// selected by this native setting. The union can also contain test files,
// other platforms, custom tags and files outside go list ./... .
func (g goReverseNative) activePaths(arcs []depgraph.Arc, seed string) map[string]bool {
	pred := map[string][]string{}
	active := func(id string) bool {
		if strings.HasPrefix(id, "d:") {
			return true
		}
		_, ok := g[strings.TrimPrefix(id, "f:")]
		return strings.HasPrefix(id, "f:") && ok
	}
	for _, arc := range arcs {
		if active(arc.From) && active(arc.To) {
			pred[arc.To] = append(pred[arc.To], arc.From)
		}
	}
	reached := goReverseNative(pred).dependents("f:" + seed)
	files := map[string]bool{}
	for id := range reached {
		if name, ok := strings.CutPrefix(id, "f:"); ok {
			files[name] = true
		}
	}
	return files
}

// A matching transitive set could hide a spurious shortcut. Check each
// two-arc import through a directory against the native direct relation.
func (g goReverseNative) checkSteps(t *testing.T, answer depgraph.Reach, seed string) {
	t.Helper()
	nodes := make(map[string]bool, len(answer.Nodes))
	for _, node := range answer.Nodes {
		nodes[node.ID] = true
	}
	if !nodes["f:"+seed] {
		t.Fatalf("missing seed %s", seed)
	}
	importers := map[string][]string{}
	for _, arc := range answer.Arcs {
		if !nodes[arc.From] || !nodes[arc.To] {
			t.Fatalf("absent endpoint from %s: %+v", seed, arc)
		}
		if file, ok := strings.CutPrefix(arc.From, "f:"); ok && strings.HasPrefix(arc.To, "d:") {
			if _, active := g[file]; active {
				importers[arc.To] = append(importers[arc.To], file)
			}
		}
	}
	for _, arc := range answer.Arcs {
		file, ok := strings.CutPrefix(arc.To, "f:")
		want, active := g[file]
		if !ok || !active {
			continue
		}
		for _, from := range importers[arc.From] {
			if !slices.Contains(want, from) {
				t.Fatalf("unsupported step %s through %s to %s", from, arc.From, file)
			}
		}
	}
}

func TestReverseGoPackageNativeControl(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go command")
	}
	root := writeTree(t, reverseGoFixture())
	native := nativeGoDependents(t, root, "linux/amd64/0")
	want := native.dependents("lib/a.go")
	if !maps.Equal(want, map[string]bool{"mid/use.go": true, "app.go": true}) {
		t.Fatalf("native dependents %v", want)
	}
	report := reverseGoRead(t, root, "lib/a.go", "-deps-kinds", "import")
	var arcs []depgraph.Arc
	for _, a := range report.Arcs {
		arcs = append(arcs, depgraph.Arc{From: a.From, To: a.To})
	}
	if !maps.Equal(native.activePaths(arcs, "lib/a.go"), want) {
		t.Fatal("reader lost a dependent")
	}
	dropped := slices.DeleteFunc(slices.Clone(arcs), func(a depgraph.Arc) bool { return a.From == "d:mid/" })
	extra := append(slices.Clone(arcs), depgraph.Arc{From: "f:mid/other.go", To: "d:lib/"})
	if maps.Equal(native.activePaths(dropped, "lib/a.go"), want) || maps.Equal(native.activePaths(extra, "lib/a.go"), want) {
		t.Fatal("a missing or invented dependency escaped the comparison")
	}
}

// LX-40e. Use the four public LP2-122 pins. Read the graph once per
// project and walk each native ordinary seed through the full CLI graph.
func TestReverseGoPackageNativeProjects(t *testing.T) {
	corpus := os.Getenv("FATHOM_GO_CONFIG_CORPUS")
	if corpus == "" {
		t.Skip("set FATHOM_GO_CONFIG_CORPUS to the four LP2-122 checkouts")
	}
	total, pairs, recovered := 0, 0, 0
	for _, project := range []string{"chi", "client_golang", "cobra", "gin"} {
		root := filepath.Join(corpus, project)
		kinds := compose.Kinds{Deps: true, DepsKinds: []string{"import"}}
		run := graphRun{root: root, kinds: kinds, trust: "go", maxMemory: defaultMaxMemory, expandGoPackages: goPackageClosure(kinds, true), anyBuild: true}
		graph, err := loadGraph(t.Context(), run)
		if err != nil {
			t.Fatal(err)
		}
		for _, skip := range graph.tree.Skipped {
			if skip.Reason != "vcs-metadata" || skip.Path != ".git" {
				t.Fatalf("%s skipped %v", project, skip)
			}
		}
		var seeds, complete, nativeCount, found, extra, nonempty, allFound int
		for _, setting := range []string{"linux/amd64/0", "darwin/arm64/1", "windows/amd64/0"} {
			native := nativeGoDependents(t, root, setting)
			if project == "client_golang" {
				for _, dir := range []string{"prometheus", "prometheus/collectors"} {
					native.checkPartialDirectory(t, graph.build, dir, setting)
				}
			}
			for _, seed := range slices.Sorted(maps.Keys(native)) {
				answer, err := graph.build.OrderClosure([]string{"f:" + seed}, depgraph.WalkOptions{Reverse: true})
				if err != nil {
					t.Fatal(err)
				}
				native.checkSteps(t, answer, seed)
				seeds++
				want := native.dependents(seed)
				got := native.activePaths(answer.Arcs, seed)
				nativeCount += len(want)
				if len(want) > 0 {
					nonempty++
					if maps.Equal(want, got) {
						allFound++
					}
				}
				for file := range got {
					if want[file] {
						found++
					} else {
						extra++
						t.Errorf("%s %s: unexpected dependent %s of %s", project, setting, file, seed)
					}
				}
				if answer.Complete || graph.build.TreeComplete(answer.Stoppers) {
					complete++
					if !maps.Equal(want, got) {
						t.Errorf("%s %s: wrong complete set for %s", project, setting, seed)
					}
				}
			}
		}
		if project != "cobra" && (nativeCount != found || nonempty != allFound) {
			t.Errorf("%s: only %d of %d native pairs", project, found, nativeCount)
		}
		total += seeds
		pairs += nativeCount
		recovered += found
		t.Logf("%s seeds=%d complete_either=%d nonempty=%d exact_nonempty=%d native=%d found=%d missing=%d extra=%d", project, seeds, complete, nonempty, allFound, nativeCount, found, nativeCount-found, extra)
	}
	// Pin the public reading so a change that returns only unknowns
	// cannot pass by making every completeness check vacuous.
	if total != 529 || pairs != 3552 || recovered < 3357 {
		t.Fatalf("seeds=%d native=%d found=%d", total, pairs, recovered)
	}
}

// Check the forward direction independently in the two directories
// that also contain excluded generators. An active native file must have
// an arc, a generator must not, and a conditional arc can be inactive.
func (g goReverseNative) checkPartialDirectory(t *testing.T, b *compose.Graph, dir, setting string) {
	t.Helper()
	id := "d:" + dir + "/"
	r, err := b.OrderClosure([]string{id}, depgraph.WalkOptions{Depth: 1})
	if err != nil {
		t.Fatal(err)
	}
	if r.Complete || b.TreeComplete(r.Stoppers) || !slices.ContainsFunc(r.Stoppers, func(s depgraph.Stopper) bool {
		return s.ID == id && slices.ContainsFunc(s.Stops, func(st depgraph.Stop) bool { return st.Code == "directory-dependency" })
	}) {
		t.Fatalf("%s: lost directory stop", dir)
	}
	members := map[string]bool{}
	for _, arc := range b.ArcsOut(r.Arcs) {
		if arc.From != id || arc.Detail != "package-member" {
			continue
		}
		name := strings.TrimPrefix(arc.To, "f:")
		if _, ok := g[name]; !ok && !arc.BuildTagged {
			t.Errorf("%s: unconditional member %s absent from native list", setting, name)
		}
		if strings.HasPrefix(path.Base(name), "gen_go_collector_") {
			t.Errorf("generator admitted: %s", name)
		}
		members[name] = true
	}
	active := 0
	for name := range g {
		if path.Dir(name) == dir {
			active++
			if !members[name] {
				t.Errorf("%s: no member arc for %s", setting, name)
			}
		}
	}
	if active == 0 {
		t.Fatalf("%s: native directory %s absent", setting, dir)
	}
	t.Logf("%s %s active=%d union=%d", dir, setting, active, len(members))
}
