package compose

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/analysis/testinputs"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// TestInputs says what tests read while they run. Provisional.
type TestInputs struct {
	// ObservedDir is a directory of Go test logs, or empty.
	ObservedDir string
	// Declared is the content of a declaration file, or nil.
	Declared []byte
}

// TestInputArc says that the tests of a package read Read, which a change to
// Changed hits. Source is observed or declared. Provisional.
type TestInputArc struct {
	Package string `json:"package"`
	Read    string `json:"read"`
	Changed string `json:"changed"`
	Source  string `json:"source"`
}

// TestInputEnv names the environment variables the tests of a package read and
// env_ignored does not list. Provisional.
type TestInputEnv struct {
	Package string   `json:"package"`
	Names   []string `json:"names"`
}

// TestInputsUsed is what the test inputs added to an answer. Provisional.
type TestInputsUsed struct {
	// ObservedCommit is empty when no observation was read.
	ObservedCommit string         `json:"observed_commit"`
	Arcs           []TestInputArc `json:"arcs"`
	Env            []TestInputEnv `json:"env"`
	EnvIgnored     []string       `json:"env_ignored"`
	// NotSeen are the reads and starts that no record holds.
	NotSeen []string `json:"not_seen"`
}

// The stop codes of the test inputs.
const (
	stopNoRecord      = "no-test-record"
	stopPartialRecord = "partial-test-record"
	stopProgramStart  = "undeclared-program-start"
	stopBuildFile     = "build-file"
)

var testStopReasons = map[string]string{
	stopNoRecord:      "no record says what the tests of the folder read",
	stopPartialRecord: "the observation of the tests of the folder is not whole",
	stopProgramStart:  "the tests of the folder can start a program and no programs are declared",
	stopBuildFile:     "a changed module, work, C or assembly file can change every package",
}

func newTestStop(code, at string) GoPackageStop {
	return GoPackageStop{Code: code, Path: at, Reason: testStopReasons[code]}
}

// AffectedGoWithTestInputs is AffectedGoBuild where any changed file of the tree
// can be a seed, because the tests may read it while they run. Provisional.
func AffectedGoWithTestInputs(ctx context.Context, repo *os.Root, goConfig string, changed []string, roles []view.FileRole, inputs TestInputs, limits Limits) (AffectedGo, error) {
	build, err := newGoBuild(ctx, goConfig)
	if err != nil {
		return AffectedGo{}, err
	}
	paths, skipped := Inventory(ctx, repo.FS(), limits.Entries)
	return affectedGoAnswer(ctx, repo, paths, skipped, build, changed, roles, &inputs, limits,
		func(propagates bool, gone []string) (*goTree, error) {
			return readGoTree(ctx, repo, paths, skipped, propagates, gone, build, limits)
		})
}

// buildFile says a change to p can change what any package builds.
func buildFile(p string) bool {
	switch path.Base(p) {
	case "go.mod", "go.sum", "go.work", "go.work.sum":
		return true
	}
	switch path.Ext(p) {
	case ".c", ".cc", ".cpp", ".cxx", ".m", ".h", ".hh", ".hpp", ".hxx", ".f", ".F", ".for", ".f90", ".s", ".S", ".sx", ".swig", ".swigcxx", ".syso":
		return true
	}
	return false
}

type declaredInputs struct {
	SchemaVersion int      `json:"schema_version"`
	EnvIgnored    []string `json:"env_ignored"`
	Packages      map[string]struct {
		Reads    []string          `json:"reads"`
		Programs map[string]string `json:"programs"`
		Env      []string          `json:"env"`
	} `json:"packages"`
}

// parseDeclared reads a declaration. Its errors quote no value of the file.
func parseDeclared(data []byte, folders map[string]bool) (declaredInputs, error) {
	var d declaredInputs
	bad := func(what string) (declaredInputs, error) {
		return d, InputError{errors.New("declared test inputs: " + what)}
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&d) != nil {
		return bad("not a JSON object of the declared schema")
	}
	if _, err := dec.Token(); err != io.EOF {
		return bad("text after the object")
	}
	if d.SchemaVersion != 1 || d.Packages == nil {
		return bad("want schema_version 1 and packages")
	}
	envName := func(n string) bool { return n != "" && !strings.ContainsAny(n, "= \t\r\n\x00") }
	if slices.ContainsFunc(d.EnvIgnored, func(n string) bool { return !envName(n) }) {
		return bad("env_ignored holds a text that is not a name")
	}
	for dir, p := range d.Packages {
		if !folders[dir] {
			return bad("a package key is not a folder of the tree")
		}
		for _, r := range p.Reads {
			if r != "./" && !fs.ValidPath(strings.TrimSuffix(r, "/")) {
				return bad("a read is not a path in the tree")
			}
		}
		if slices.ContainsFunc(p.Env, func(n string) bool { return !envName(n) }) {
			return bad("env holds a text that is not a name")
		}
	}
	return d, nil
}

type testInputHits struct {
	used TestInputsUsed
	hit  []string        // test package folders that read a changed path
	stop []GoPackageStop // test package folders that may have
}

// withTestInputs matches the changed paths against what the tests of each
// package folder read, and names the folders whose reads are not known.
func withTestInputs(repo *os.Root, inputs TestInputs, t *goTree, paths, changed []string, limit int64) (testInputHits, error) {
	out := testInputHits{used: TestInputsUsed{Arcs: []TestInputArc{}, Env: []TestInputEnv{}, EnvIgnored: []string{}, NotSeen: []string{
		"programs that outside modules start",
		"reads by a started program",
		"reads outside the tree",
	}}}
	folders, tested := map[string]bool{}, map[string]bool{}
	under := map[string]int{} // folder to the files below it that did not change
	for _, p := range paths {
		for dir := path.Dir(p); ; dir = path.Dir(dir) {
			folders[dir] = true
			if !slices.Contains(changed, p) {
				under[dir]++
			}
			if dir == "." {
				break
			}
		}
		if strings.HasSuffix(p, "_test.go") && !goIgnoredName(p) && !slices.ContainsFunc(strings.Split(path.Dir(p), "/"), func(s string) bool {
			return s == "testdata" || s == "vendor" || s != "." && (strings.HasPrefix(s, "_") || strings.HasPrefix(s, "."))
		}) {
			tested[path.Dir(p)] = true
		}
	}

	var observed testinputs.Map
	if inputs.ObservedDir != "" {
		root, err := filepath.Abs(repo.Name())
		if err != nil {
			return out, errors.New("cannot place the tree root")
		}
		observed, err = testinputs.Load(inputs.ObservedDir, root)
		if err != nil {
			return out, InputError{errors.New("observed test inputs: meta.json was not read")}
		}
		if strings.Trim(observed.Commit, "0123456789abcdef") != "" {
			return out, InputError{errors.New("observed test inputs: the commit of meta.json is not an id")}
		}
		out.used.ObservedCommit = observed.Commit
	}
	var declared declaredInputs
	if inputs.Declared != nil {
		var err error
		if declared, err = parseDeclared(inputs.Declared, folders); err != nil {
			return out, err
		}
		out.used.EnvIgnored = orEmpty(slices.Compact(slices.Sorted(slices.Values(declared.EnvIgnored))))
	}

	// The folders a changed path may sit in as a new or removed entry: its
	// parent, and further up while a folder may be new or is gone.
	listings := map[string][]string{}
	for _, p := range changed {
		dir := path.Dir(p)
		listings[p] = []string{dir}
		for dir != "." && under[dir] == 0 {
			dir = path.Dir(dir)
			listings[p] = append(listings[p], dir)
		}
	}

	starts := programStarts(repo, t, paths, limit)
	for _, dir := range slices.Sorted(maps.Keys(tested)) {
		record, seen := observed.Packages[dir]
		entry, listed := declared.Packages[dir]
		hit := false
		arc := func(read, changed, source string) {
			out.used.Arcs = append(out.used.Arcs, TestInputArc{Package: dir, Read: read, Changed: changed, Source: source})
			hit = true
		}
		env := slices.Clone(entry.Env)
		if seen {
			read, names := map[string]bool{}, []string{}
			for _, o := range append(slices.Collect(maps.Values(record.Tests)), record.Observed) {
				for _, f := range o.Files {
					read[f] = true
				}
				names = append(names, o.Env...)
			}
			env = append(env, names...)
			for _, p := range changed {
				for _, at := range append([]string{p}, listings[p]...) {
					if read[at] {
						arc(at, p, "observed")
						break
					}
				}
			}
		}
		for _, r := range entry.Reads {
			folder, recursive := strings.CutSuffix(r, "/")
			for _, p := range changed {
				// Without the slash, a folder is hit as a listed one is.
				below := recursive && (folder == "." || strings.HasPrefix(p, folder+"/"))
				if p == folder || below || !recursive && slices.Contains(listings[p], folder) {
					arc(r, p, "declared")
				}
			}
		}
		if hit {
			out.hit = append(out.hit, dir)
		}
		switch {
		case seen && record.Partial:
			out.stop = append(out.stop, newTestStop(stopPartialRecord, dir))
		case !seen && !listed:
			out.stop = append(out.stop, newTestStop(stopNoRecord, dir))
		}
		if starts[dir] && entry.Programs == nil {
			out.stop = append(out.stop, newTestStop(stopProgramStart, dir))
		}
		env = slices.DeleteFunc(env, func(n string) bool { return slices.Contains(out.used.EnvIgnored, n) })
		if len(env) > 0 {
			slices.Sort(env)
			out.used.Env = append(out.used.Env, TestInputEnv{Package: dir, Names: slices.Compact(env)})
		}
	}
	slices.SortFunc(out.used.Arcs, func(a, b TestInputArc) int {
		return strings.Compare(a.Package+"\x00"+a.Changed+"\x00"+a.Source+"\x00"+a.Read, b.Package+"\x00"+b.Changed+"\x00"+b.Source+"\x00"+b.Read)
	})
	out.used.Arcs = slices.Compact(out.used.Arcs)
	return out, nil
}

// standardStarters are os/exec and the public standard packages that import it,
// directly or not.
var standardStarters = []string{"go/build", "go/importer", "net/http/cgi", "net/http/fcgi", "os/exec"}

// programStarts is the folders whose test binary can start a program through a
// package of the tree or of the standard library.
func programStarts(repo *os.Root, t *goTree, paths []string, limit int64) map[string]bool {
	lib, tests := map[string]bool{}, map[string]bool{}
	for _, p := range paths {
		if !strings.HasSuffix(p, ".go") || goIgnoredName(p) {
			continue
		}
		// A file that is not read or does not parse stops the answer already.
		src, err := goReadFile(repo, p, limit)
		if err != nil || !startsProgram(src) {
			continue
		}
		if strings.HasSuffix(p, "_test.go") {
			tests[path.Dir(p)] = true
		} else {
			lib[path.Dir(p)] = true
		}
	}
	arcs := map[string][]GoPackageArc{}
	for to, list := range t.imports {
		arcs[to] = slices.Clone(list)
	}
	for _, m := range t.maybes {
		arcs[m.arc.To] = append(arcs[m.arc.To], m.arc)
	}
	queue := slices.Collect(maps.Keys(lib))
	for len(queue) > 0 {
		dir := queue[0]
		queue = queue[1:]
		for _, arc := range arcs[dir] {
			if arc.Test {
				tests[arc.From] = true
			} else if !lib[arc.From] {
				lib[arc.From] = true
				queue = append(queue, arc.From)
			}
		}
	}
	maps.Copy(tests, lib)
	return tests
}

func startsProgram(src []byte) bool {
	file, err := parser.ParseFile(token.NewFileSet(), "", src, parser.SkipObjectResolution)
	if err != nil {
		return false
	}
	starters := map[string][]string{"os": {"StartProcess"}, "syscall": {"Exec", "ForkExec", "StartProcess"}}
	local := map[string][]string{} // the name a file gives a package to its starters
	for _, spec := range file.Imports {
		name, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		if slices.Contains(standardStarters, name) {
			return true
		}
		if selected := starters[name]; selected != nil {
			as := name
			if spec.Name != nil {
				as = spec.Name.Name
			}
			// A dot import hides the selection, so it counts.
			if as == "." {
				return true
			}
			local[as] = selected
		}
	}
	found := false
	ast.Inspect(file, func(n ast.Node) bool {
		if s, ok := n.(*ast.SelectorExpr); ok {
			if x, ok := s.X.(*ast.Ident); ok && slices.Contains(local[x.Name], s.Sel.Name) {
				found = true
			}
		}
		return !found
	})
	return found
}
