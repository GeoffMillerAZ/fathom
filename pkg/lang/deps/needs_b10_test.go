package deps_test

// LX-67 bar B10 (round 3, item 8): a differential on generated trees. Each
// seed builds one small module tree (packages, test files, testdata and
// underscore directories, nested modules, local and remote replace lines,
// tool lines, build constraints, embeds) whose imports are the standard
// library and in-module packages only. The view reads it, and so does
// go list -deps -test, offline, on three configurations. Whenever the view
// reads complete, its needed directories hold every provider directory the
// toolchain lists. A seed that reads not complete is counted by stopper
// cause, and at least 100 of the 300 must read complete, so a view that never
// reads complete cannot pass by silence.
//
// Round 4 (issue 430, item 4): the view reads complete only inside the
// narrowed set (no -consumer flag, no native file in a needed directory, no
// replace line in the module file, no go.work file or vendor directory at
// the root), so the seeds are posed by family (b10Family): twelve in twenty
// are drawn inside the narrowed set, three in twenty carry a go.work file and a module
// with a dotless path, read by the toolchain with the workspace on, and the
// rest are drawn as in round 3.
//
// LX-68 bar B4 (issue 433): entry seeds, a new range from 301 on, in the
// narrowed family. Each holds a main package inside the provider that
// nothing imports, read with -entry, and the truth is extended by go list
// -deps of that directory. Seeds 1 to 300 are generated as before, byte for
// byte, so the LX-67 reading reproduces. At least 30 entry seeds must read
// complete, and none falsely.
//
// LX-68 round 2 (issue 433, item 6): nested seeds, 381 to 400, in the
// narrowed family. Each puts a nested module under an underscore or a
// testdata directory of the provider, where the view's walk does not look,
// reached by an import (from the consumer or a provider package) in half of
// them and by an entry in the other half. The toolchain builds no such
// directory as part of the main module, so a nested seed never reads
// complete, and no file of the nested module is ever kept with a proven
// reason. Seeds 1 to 380 are generated as before, byte for byte.

import (
	"bytes"
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

const (
	b10Seeds       = 300
	b10MinComplete = 100
	b10Module      = "example.com/m"
	// The entry seeds (LX-68 B4): b10EntrySeeds seeds from b10EntryFirst.
	b10EntryFirst       = 301
	b10EntrySeeds       = 80
	b10EntryMinComplete = 30
	b10EntryDir         = "lib/run"
	// The nested seeds (LX-68 round 2): b10NestedSeeds seeds from
	// b10NestedFirst.
	b10NestedFirst = 381
	b10NestedSeeds = 20
)

// b10Configs are the toolchain configurations the truth is the union of: a
// GOOS/GOARCH pair and a tag list.
var b10Configs = [][3]string{{"linux", "amd64", ""}, {"windows", "arm64", "customtag"}, {"darwin", "amd64", ""}}

type b10Pkg struct {
	dir  string
	main bool
	// nested is the module root holding the package when it is in a nested
	// module, "" for the main module.
	nested string
}

func (p b10Pkg) importPath() string { return b10Module + "/" + p.dir }

func (p b10Pkg) name() string {
	if p.main {
		return "main"
	}
	return strings.TrimLeft(path.Base(p.dir), "_")
}

type b10Tree struct {
	files map[string]string
	opt   deps.NeedsOptions
	tools bool
	// work is true when the tree has a go.work file: the toolchain reads it
	// with the workspace on.
	work bool
	// pkgs are the tree's packages; entry is true for an entry seed.
	pkgs  []b10Pkg
	entry bool
	// nested is the nested module directory of a nested seed, "" otherwise.
	nested string
}

// The seed families of round 4.
const (
	b10General   = "general"
	b10Narrowed  = "narrowed"
	b10Workspace = "workspace"
)

// b10Family poses a seed: three in twenty are workspace seeds, twelve in
// twenty are drawn inside the narrowed set, the rest as in round 3.
func b10Family(seed uint64) string {
	switch k := seed % 20; {
	case k < 3:
		return b10Workspace
	case k < 15:
		return b10Narrowed
	}
	return b10General
}

// b10Generate builds the tree of one seed: an entry seed from
// b10EntryFirst on, the seeds before it as in LX-67.
func b10Generate(seed uint64) b10Tree {
	if seed >= b10NestedFirst {
		return b10GenerateNested(seed)
	}
	if seed >= b10EntryFirst {
		return b10GenerateEntry(seed)
	}
	return b10GenerateFamily(seed, b10Family(seed))
}

// b10GenerateEntry is an entry seed (LX-68 B4): a narrowed tree with a main
// package b10EntryDir inside the provider that nothing imports, importing
// some of the tree's packages under the same header kinds, sometimes with an
// embed and a default.pgo, read with -entry. Its draws use a stream of
// their own, so the tree under it is the narrowed tree of the same seed.
func b10GenerateEntry(seed uint64) b10Tree {
	tree := b10GenerateFamily(seed, b10Narrowed)
	rng := rand.New(rand.NewPCG(seed, 0x4c5836382d423420))
	chance := func(p float64) bool { return rng.Float64() < p }
	var targets []b10Pkg
	for _, p := range tree.pkgs {
		if !p.main {
			targets = append(targets, p)
		}
	}
	files := tree.files
	files[b10EntryDir+"/main.go"] = "package main\n\nfunc main() {}\n"
	for i, k := 0, 1+rng.IntN(3); i < k && len(targets) > 0; i++ {
		q := targets[rng.IntN(len(targets))]
		name, header := fmt.Sprintf("%s/r%d.go", b10EntryDir, i), ""
		switch x := rng.IntN(10); {
		case x < 6:
		case x < 7:
			name = fmt.Sprintf("%s/r%d_test.go", b10EntryDir, i) // a test file: never followed
		case x < 8:
			header = "//go:build linux\n\n"
		case x < 9:
			header = "//go:build customtag\n\n"
		default:
			header = "//go:build ignore\n\n"
		}
		files[name] = header + "package main\n\nimport _ \"" + q.importPath() + "\"\n"
	}
	if chance(0.3) {
		files[b10EntryDir+"/embed.go"] = "package main\n\nimport _ \"embed\"\n\n//go:embed data.txt\nvar data string\n"
		files[b10EntryDir+"/data.txt"] = "data\n"
	}
	if chance(0.3) {
		files[b10EntryDir+"/default.pgo"] = "pgo\n"
	}
	tree.opt.Entries = []string{b10EntryDir}
	tree.entry = true
	tree.pkgs = append(tree.pkgs, b10Pkg{dir: b10EntryDir, main: true})
	return tree
}

// b10GenerateNested is a nested seed (LX-68 round 2): a narrowed tree with
// a nested module under lib/_gen or lib/testdata/gen, the two crossed with
// how it is reached: an odd seed imports a package of it from cmd/app or
// from lib/a (which cmd/app imports), an even seed names it as an entry. Its draws use a stream of their
// own.
func b10GenerateNested(seed uint64) b10Tree {
	tree := b10GenerateFamily(seed, b10Narrowed)
	rng := rand.New(rand.NewPCG(seed, 0x4c5836382d523236))
	under := []string{"lib/_gen", "lib/testdata/gen"}[(seed/2)%2]
	files := tree.files
	tree.nested = under
	if seed%2 == 1 {
		mod := b10Module + "/" + under
		files[under+"/go.mod"] = "module " + mod + "\n\ngo 1.24\n"
		files[under+"/x/x.go"] = "package x\n\nfunc X() {}\n"
		from, pkg := "cmd/app", "main"
		if rng.IntN(2) == 0 {
			// Through lib/a, which cmd/app then imports, so the import is
			// always reached.
			from, pkg = "lib/a", "a"
			files["cmd/app/nest.go"] = "package main\n\nimport _ \"" + b10Module + "/lib/a\"\n"
		}
		files[from+"/nest.go"] = "package " + pkg + "\n\nimport _ \"" + mod + "/x\"\n"
		return tree
	}
	mod := "example.com/gen"
	if rng.IntN(2) == 0 {
		mod = b10Module + "/" + under
	}
	files[under+"/go.mod"] = "module " + mod + "\n\ngo 1.24\n"
	files[under+"/main.go"] = "package main\n\nimport _ \"" + mod + "/sub\"\n\nfunc main() {}\n"
	if rng.IntN(2) == 0 {
		files[under+"/sub/sub.go"] = "package sub\n"
	}
	tree.opt.Entries = []string{under}
	tree.entry = true
	return tree
}

// b10GenerateFamily builds the tree of one seed in one family.
func b10GenerateFamily(seed uint64, family string) b10Tree {
	rng := rand.New(rand.NewPCG(seed, 0x4c5836372d423130))
	chance := func(p float64) bool { return rng.Float64() < p }
	// A narrowed or workspace seed has no replace line in its module file
	// and no -consumer flag; a nested module it holds is never required.
	general := family == b10General
	files := map[string]string{}
	var mod strings.Builder
	mod.WriteString("module " + b10Module + "\n\ngo 1.24\n")
	if chance(0.03) {
		// A module file past the reader's 2 MiB bound (item 3).
		mod.WriteString("\n// " + strings.Repeat("x", 2<<20) + "\n")
	}
	var requires, replaces, tools []string

	// The nested modules, each in one of four states: not required,
	// required and replaced to its local directory, required and replaced
	// to a remote module the offline toolchain cannot load, or a module
	// whose path is outside the main module path replaced to it.
	nestedModule := func(root, modPath string) {
		files[root+"/go.mod"] = "module " + modPath + "\n\ngo 1.24\n"
		state := rng.IntN(4)
		if !general {
			return
		}
		switch state {
		case 1:
			requires = append(requires, modPath+" v0.0.0")
			replaces = append(replaces, modPath+" => ./"+root)
		case 2:
			requires = append(requires, modPath+" v0.0.0")
			replaces = append(replaces, modPath+" => example.org/fork/"+path.Base(root)+" v1.0.0")
		}
	}

	pkgs := []b10Pkg{{dir: "cmd/app", main: true}}
	add := func(p float64, pkg b10Pkg) {
		if chance(p) {
			pkgs = append(pkgs, pkg)
		}
	}
	add(0.5, b10Pkg{dir: "cmd/two", main: true})
	add(0.5, b10Pkg{dir: "tools/x"})
	add(0.6, b10Pkg{dir: "mid"})
	add(0.5, b10Pkg{dir: "mid2"})
	add(0.4, b10Pkg{dir: "testdata/fake"})
	add(0.4, b10Pkg{dir: "_hidden/h"})
	add(0.35, b10Pkg{dir: "sub/x", nested: "sub"})
	pkgs = append(pkgs, b10Pkg{dir: "lib/a"})
	add(0.7, b10Pkg{dir: "lib/b"})
	add(0.7, b10Pkg{dir: "lib/c"})
	add(0.5, b10Pkg{dir: "lib/d/e"})
	add(0.3, b10Pkg{dir: "lib/_u"})
	add(0.3, b10Pkg{dir: "lib/testdata/t"})
	add(0.3, b10Pkg{dir: "lib/nest/n", nested: "lib/nest"})
	for _, p := range pkgs {
		if p.nested != "" {
			nestedModule(p.nested, b10Module+"/"+p.nested)
		}
	}
	work := family == b10Workspace
	if chance(0.4) && !work {
		// A tool line: a main package of the module, or a nested module
		// replaced to its local directory (item 1), or one whose path is
		// outside the main module path.
		kind := rng.IntN(3)
		if !general {
			kind = 0
		}
		switch kind {
		case 0:
			pkgs = append(pkgs, b10Pkg{dir: "lib/gen", main: true})
			tools = append(tools, b10Module+"/lib/gen")
		case 1:
			pkgs = append(pkgs, b10Pkg{dir: "lib/gen", main: true, nested: "lib/gen"})
			files["lib/gen/go.mod"] = "module " + b10Module + "/gen\n\ngo 1.24\n"
			requires = append(requires, b10Module+"/gen v0.0.0")
			replaces = append(replaces, b10Module+"/gen => ./lib/gen")
			tools = append(tools, b10Module+"/gen")
		case 2:
			pkgs = append(pkgs, b10Pkg{dir: "lib/gen", main: true, nested: "lib/gen"})
			files["lib/gen/go.mod"] = "module example.org/gen\n\ngo 1.24\n"
			requires = append(requires, "example.org/gen v0.0.0")
			replaces = append(replaces, "example.org/gen => ./lib/gen")
			tools = append(tools, "example.org/gen")
		}
	}
	if chance(0.3) && general {
		replaces = append(replaces, "example.org/unused => example.org/fork v1.0.0")
	}
	// A workspace seed: a module with a dotless path (or, one time in four,
	// a dotted one) under the provider, reached from the workspace through
	// a use line or a replace line of go.work, imported by a consumer
	// package or a passed-through one most of the time.
	var workImport, workMod string
	if work {
		workMod = "foo"
		if chance(0.25) {
			workMod = "example.net/foo"
		}
		files["lib/foo/go.mod"] = "module " + workMod + "\n\ngo 1.24\n"
		files["lib/foo/x/x.go"] = "package x\n"
		if chance(0.5) {
			files["go.work"] = "go 1.24\n\nuse (\n\t.\n\t./lib/foo\n)\n"
		} else {
			files["go.work"] = "go 1.24\n\nuse .\n\nreplace " + workMod + " => ./lib/foo\n"
			requires = append(requires, workMod+" v0.0.0")
		}
		if chance(0.8) {
			workImport = workMod + "/x"
		}
	}

	// Imports go from earlier to later packages of a seeded order, so the
	// graph has no cycle; a main package is never imported.
	order := slices.Clone(pkgs[1:])
	rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	order = append([]b10Pkg{pkgs[0]}, order...)
	type file struct{ header, imp string }
	body := map[string][]file{}
	for i, p := range order {
		var later []b10Pkg
		for _, q := range order[i+1:] {
			if !q.main {
				later = append(later, q)
			}
		}
		for k := rng.IntN(4); k > 0 && len(later) > 0; k-- {
			q := later[rng.IntN(len(later))]
			var kind string
			switch x := rng.IntN(100); {
			case x < 45:
				kind = ""
			case x < 62:
				kind = "test"
			case x < 70:
				kind = "//go:build linux"
			case x < 76:
				kind = "suffix"
			case x < 82:
				kind = "//go:build customtag"
			case x < 87:
				kind = "//go:build ignore"
			case x < 92:
				kind = "//go:build !linux && !windows"
			default:
				kind = "// +build customtag"
			}
			body[p.dir] = append(body[p.dir], file{kind, q.importPath()})
		}
	}
	if work && chance(0.6) {
		// The review's shape: the dotless import is the only reach, so
		// nothing else in the module is imported (the reader refuses every
		// in-module import under a go.work, which would hide it).
		body = map[string][]file{}
	}
	if workImport != "" {
		// From cmd/app, or from mid when it is there (a pass-through).
		from := "cmd/app"
		for _, p := range pkgs {
			if p.dir == "mid" && chance(0.5) {
				from = "mid"
			}
		}
		body[from] = append(body[from], file{"", workImport})
	}
	for _, p := range pkgs {
		files[p.dir+"/"+p.name()+".go"] = "package " + p.name() + "\n" + map[bool]string{true: "\nfunc main() {}\n"}[p.main]
		for i, f := range body[p.dir] {
			name := fmt.Sprintf("%s/f%d.go", p.dir, i)
			header := f.header
			switch f.header {
			case "test":
				name, header = fmt.Sprintf("%s/f%d_test.go", p.dir, i), ""
			case "suffix":
				name, header = fmt.Sprintf("%s/f%d_windows.go", p.dir, i), ""
			}
			if header != "" {
				header += "\n\n"
			}
			files[name] = header + "package " + p.name() + "\n\nimport _ \"" + f.imp + "\"\n"
		}
		if chance(0.02) {
			// A Go file past the reader's 2 MiB bound (item 5).
			files[p.dir+"/pad.go"] = "package " + p.name() + "\n\n// " + strings.Repeat("x", 2<<20) + "\n"
		}
		if chance(0.2) {
			// An embed line; one in ten names a file that is not there.
			files[p.dir+"/embed.go"] = "package " + p.name() + "\n\nimport _ \"embed\"\n\n//go:embed data.txt\nvar data string\n"
			if !chance(0.1) {
				files[p.dir+"/data.txt"] = "data\n"
			}
		}
	}
	if len(requires) > 0 {
		mod.WriteString("\nrequire (\n\t" + strings.Join(requires, "\n\t") + "\n)\n")
	}
	for _, r := range replaces {
		mod.WriteString("\nreplace " + r + "\n")
	}
	for _, t := range tools {
		mod.WriteString("\ntool " + t + "\n")
	}
	files["go.mod"] = mod.String()

	opt := deps.NeedsOptions{Provider: "lib", NoTests: chance(0.2)}
	switch k := rng.IntN(10); {
	case !general:
	case k < 3:
		opt.Consumer = []string{"cmd/app"}
	case k < 6:
		opt.Consumer = []string{"cmd/..."}
	}
	return b10Tree{files: files, opt: opt, tools: len(tools) > 0, work: work, pkgs: pkgs}
}

type b10Result struct {
	Seed      uint64   `json:"seed"`
	Family    string   `json:"family"`
	Entry     bool     `json:"entry,omitempty"`
	Complete  bool     `json:"complete"`
	Causes    []string `json:"causes,omitempty"`
	Missing   []string `json:"missing,omitempty"`
	WidenMiss []string `json:"widen_missing,omitempty"`
	Err       string   `json:"error,omitempty"`
	// Nested and NestedKept: a nested seed, and the files of its nested
	// module the view kept with a proven reason (must be none).
	Nested     bool     `json:"nested,omitempty"`
	NestedKept []string `json:"nested_kept,omitempty"`
}

func b10Go(ctx context.Context, gobin, root string, work bool, cfg [3]string, args ...string) ([]string, error) {
	cmd := exec.CommandContext(ctx, gobin, args...)
	cmd.Dir = root
	// A workspace seed is read with its go.work on; the workspace refuses
	// -mod=mod.
	env := []string{"GOWORK=off", "GOFLAGS=-mod=mod"}
	if work {
		env = []string{"GOWORK=" + filepath.Join(root, "go.work"), "GOFLAGS="}
	}
	cmd.Env = append(os.Environ(), append(env, "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local",
		"CGO_ENABLED=1", "GOOS="+cfg[0], "GOARCH="+cfg[1])...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go %v: %v: %s", args, err, stderr.Bytes()[:min(600, stderr.Len())])
	}
	return strings.Fields(string(out)), nil
}

// b10Truth is the union over the configurations of the provider directories
// go list -deps [-test] lists for the consumer's packages and the tool lines.
func b10Truth(ctx context.Context, gobin, root string, tree b10Tree) (map[string]bool, error) {
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	rel := func(abs string) (string, bool) {
		r, err := filepath.Rel(real, abs)
		if err != nil || r == ".." || strings.HasPrefix(r, "../") {
			return "", false
		}
		return filepath.ToSlash(r), true
	}
	consumer := func(dir string) bool {
		if len(tree.opt.Consumer) == 0 {
			return !lx67Under(dir, tree.opt.Provider)
		}
		for _, c := range tree.opt.Consumer {
			if d, sub := strings.CutSuffix(c, "/..."); sub && lx67Under(dir, d) || dir == c {
				return true
			}
		}
		return false
	}
	truth := map[string]bool{}
	for _, cfg := range b10Configs {
		lines, err := b10Go(ctx, gobin, root, tree.work, cfg, "list", "-e", "-tags", cfg[2], "-f", "{{.ImportPath}}|{{.Dir}}", "./...")
		if err != nil {
			return nil, err
		}
		var roots []string
		for _, l := range lines {
			imp, dir, _ := strings.Cut(l, "|")
			if r, ok := rel(dir); ok && consumer(r) {
				roots = append(roots, imp)
			}
		}
		// A tool package counts with its dependencies, never its tests (D1),
		// and so does an entry (LX-68 B4).
		var dirs []string
		calls := [][]string{roots, {"tool"}}
		for _, e := range tree.opt.Entries {
			if tree.nested != "" && lx67Under(e, tree.nested) {
				continue // the main module does not hold it
			}
			calls = append(calls, []string{"./" + e})
		}
		for _, call := range calls {
			if len(call) == 0 || call[0] == "tool" && !tree.tools {
				continue
			}
			args := []string{"list", "-e", "-deps", "-tags", cfg[2], "-f", "{{.Dir}}|{{with .Module}}{{with .Replace}}{{.Dir}}{{end}}{{end}}"}
			if !tree.opt.NoTests && call[0] != "tool" && !strings.HasPrefix(call[0], "./") {
				args = append(args, "-test")
			}
			more, err := b10Go(ctx, gobin, root, tree.work, cfg, append(args, call...)...)
			if err != nil {
				return nil, err
			}
			dirs = append(dirs, more...)
		}
		for _, d := range dirs {
			dir, replacement, _ := strings.Cut(d, "|")
			// A separately replaced module is a pass-through even when
			// its directory happens to live under the selected provider.
			if replacement != "" {
				if relative, ok := rel(replacement); ok && relative != tree.opt.Provider {
					continue
				}
			}
			if r, ok := rel(dir); ok && lx67Under(r, tree.opt.Provider) && !consumer(r) {
				truth[r] = true
			}
		}
	}
	return truth, nil
}

func b10Write(root string, files map[string]string) error {
	for name, body := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// b10One reads one seed with the view (refuse, and widen when not complete)
// and with the toolchain.
func b10One(ctx context.Context, gobin, scratch string, seed uint64) b10Result {
	res := b10Result{Seed: seed, Family: b10Family(seed)}
	tree := b10Generate(seed)
	if tree.entry {
		res.Family, res.Entry = b10Narrowed, true
	}
	if tree.nested != "" {
		res.Family, res.Nested = b10Narrowed, true
	}
	root := filepath.Join(scratch, strconv.FormatUint(seed, 10))
	defer os.RemoveAll(root)
	if err := b10Write(root, tree.files); err != nil {
		res.Err = err.Error()
		return res
	}
	r, err := deps.Needs(ctx, os.DirFS(root), tree.opt)
	if err != nil {
		res.Err = err.Error()
		return res
	}
	widenOpt := tree.opt
	widenOpt.OnUnknown = deps.NeedsWiden
	w, err := deps.Needs(ctx, os.DirFS(root), widenOpt)
	if err != nil {
		res.Err = err.Error()
		return res
	}
	truth, err := b10Truth(ctx, gobin, root, tree)
	if err != nil {
		res.Err = err.Error()
		return res
	}
	res.Complete = r.Complete
	if tree.nested != "" {
		for _, k := range r.Kept {
			if lx67Under(k.Path, tree.nested) {
				res.NestedKept = append(res.NestedKept, k.Path)
			}
		}
		slices.Sort(res.NestedKept)
	}
	for _, s := range r.Stoppers {
		res.Causes = append(res.Causes, s.Cause)
	}
	slices.Sort(res.Causes)
	res.Causes = slices.Compact(res.Causes)
	needed := map[string]bool{}
	for _, d := range r.Needed {
		needed[d] = true
	}
	if r.Complete {
		for d := range truth {
			if !needed[d] {
				res.Missing = append(res.Missing, d)
			}
		}
		slices.Sort(res.Missing)
		return res
	}
	// Widen keeps the smallest stated unit holding every possible target: the
	// directories it covers, unless a widened unit could not be listed whole,
	// hold every provider directory the toolchain lists.
	covered := map[string]bool{}
	for _, d := range w.Needed {
		covered[d] = true
	}
	partial := false
	for _, s := range w.Stoppers {
		partial = partial || s.Cause == deps.NeedsWidenIncomplete
	}
	for _, k := range w.KeptWithoutProof {
		covered[path.Dir(k.Path)] = true
	}
	if !partial {
		for d := range truth {
			if !covered[d] {
				res.WidenMiss = append(res.WidenMiss, d)
			}
		}
		slices.Sort(res.WidenMiss)
	}
	return res
}

// TestNeedsB10GeneratedDifferential is bar B10, with the entry seeds of
// LX-68 B4. LX-68 measured it under -race at 28 seconds (C7), under the 180
// seconds that keep it in the ordinary test run, so it runs whenever a go
// toolchain is on PATH, skipped only under -short. Set FATHOM_LX67_B10_SEEDS
// to read more seeds before the entry range, and FATHOM_LX67_OUT to keep the
// per-seed results.
func TestNeedsB10GeneratedDifferential(t *testing.T) {
	if testing.Short() {
		t.Skip("B10 runs the go toolchain on 300 generated trees")
	}
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("B10 needs a go toolchain on PATH")
	}
	seeds := b10Seeds
	if s := os.Getenv("FATHOM_LX67_B10_SEEDS"); s != "" {
		if seeds, err = strconv.Atoi(s); err != nil || seeds < b10Seeds || seeds >= b10EntryFirst {
			t.Fatalf("FATHOM_LX67_B10_SEEDS=%q: want a number of at least %d, before the entry seeds at %d", s, b10Seeds, b10EntryFirst)
		}
	}
	list := make([]uint64, 0, seeds+b10EntrySeeds+b10NestedSeeds)
	for i := range seeds {
		list = append(list, uint64(i+1))
	}
	for i := range b10EntrySeeds {
		list = append(list, uint64(b10EntryFirst+i))
	}
	for i := range b10NestedSeeds {
		list = append(list, uint64(b10NestedFirst+i))
	}
	start := time.Now()
	scratch := t.TempDir()
	results := make([]b10Result, len(list))
	var wg sync.WaitGroup
	next := make(chan int)
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for i := range next {
				results[i] = b10One(t.Context(), gobin, scratch, list[i])
			}
		})
	}
	for i := range list {
		next <- i
	}
	close(next)
	wg.Wait()
	elapsed := time.Since(start)

	complete, entryComplete := 0, 0
	causes := map[string]int{}
	families := map[string][2]int{} // family -> seeds, complete
	var violations, widenMiss, errs []string
	for _, r := range results[:seeds] {
		f := families[r.Family]
		f[0]++
		if r.Complete {
			f[1]++
		}
		families[r.Family] = f
		switch {
		case r.Err != "":
			errs = append(errs, fmt.Sprintf("seed %d: %s", r.Seed, r.Err))
		case r.Complete:
			complete++
			if len(r.Missing) > 0 {
				violations = append(violations, fmt.Sprintf("seed %d complete without %v", r.Seed, r.Missing))
			}
		default:
			for _, c := range r.Causes {
				causes[c]++
			}
			if len(r.WidenMiss) > 0 {
				widenMiss = append(widenMiss, fmt.Sprintf("seed %d widen without %v (causes %v)", r.Seed, r.WidenMiss, r.Causes))
			}
		}
	}
	var byCause []string
	for c, k := range causes {
		byCause = append(byCause, fmt.Sprintf("%s %d", c, k))
	}
	sort.Strings(byCause)
	// The entry seeds (B4): no false complete, at least b10EntryMinComplete
	// complete.
	entryCauses := map[string]int{}
	for _, r := range results[seeds : seeds+b10EntrySeeds] {
		switch {
		case r.Err != "":
			errs = append(errs, fmt.Sprintf("entry seed %d: %s", r.Seed, r.Err))
		case r.Complete:
			entryComplete++
			if len(r.Missing) > 0 {
				violations = append(violations, fmt.Sprintf("entry seed %d complete without %v", r.Seed, r.Missing))
			}
		default:
			for _, c := range r.Causes {
				entryCauses[c]++
			}
			if len(r.WidenMiss) > 0 {
				widenMiss = append(widenMiss, fmt.Sprintf("entry seed %d widen without %v (causes %v)", r.Seed, r.WidenMiss, r.Causes))
			}
		}
	}
	// The nested seeds (round 2): never complete, and nothing of the nested
	// module kept with a proven reason.
	nestedCauses := map[string]int{}
	nestedSeeds := results[seeds+b10EntrySeeds:]
	for _, r := range nestedSeeds {
		switch {
		case r.Err != "":
			errs = append(errs, fmt.Sprintf("nested seed %d: %s", r.Seed, r.Err))
		case r.Complete:
			violations = append(violations, fmt.Sprintf("nested seed %d reads complete over a nested module", r.Seed))
		default:
			for _, c := range r.Causes {
				nestedCauses[c]++
			}
		}
		if len(r.NestedKept) > 0 {
			violations = append(violations, fmt.Sprintf("nested seed %d keeps %v from a nested module", r.Seed, r.NestedKept))
		}
	}
	var byNestedCause []string
	for c, k := range nestedCauses {
		byNestedCause = append(byNestedCause, fmt.Sprintf("%s %d", c, k))
	}
	sort.Strings(byNestedCause)
	var byEntryCause []string
	for c, k := range entryCauses {
		byEntryCause = append(byEntryCause, fmt.Sprintf("%s %d", c, k))
	}
	sort.Strings(byEntryCause)
	t.Logf("B10: %d seeds in %s, %d complete (%.0f%%), %d not complete; seeds by stopper cause: %s",
		seeds, elapsed.Round(time.Second), complete, 100*float64(complete)/float64(seeds), seeds-complete, strings.Join(byCause, ", "))
	t.Logf("B4 entry seeds %d to %d: %d complete, %d not complete; seeds by stopper cause: %s",
		b10EntryFirst, b10EntryFirst+b10EntrySeeds-1, entryComplete, b10EntrySeeds-entryComplete, strings.Join(byEntryCause, ", "))
	t.Logf("nested seeds %d to %d: %d read, seeds by stopper cause: %s",
		b10NestedFirst, b10NestedFirst+b10NestedSeeds-1, len(nestedSeeds), strings.Join(byNestedCause, ", "))
	for _, name := range []string{b10General, b10Narrowed, b10Workspace} {
		t.Logf("B10 family %s: %d seeds, %d complete", name, families[name][0], families[name][1])
	}
	lx67Write(t, "b10.json", results)
	for _, e := range errs {
		t.Error(e)
	}
	for _, v := range violations {
		t.Error(v)
	}
	// Widen keeps the smallest unit holding the targets of each unknown,
	// not what those targets reach in turn, so a widened reading that lacks
	// a toolchain directory is reported, not failed.
	t.Logf("B10 widen: %d of %d not-complete seeds keep every toolchain directory without proof or say the listing is partial",
		len(list)-complete-entryComplete-len(errs)-len(widenMiss), len(list)-complete-entryComplete-len(errs))
	for _, v := range widenMiss {
		t.Log(v)
	}
	if complete < b10MinComplete {
		t.Errorf("%d of %d seeds read complete, want at least %d", complete, seeds, b10MinComplete)
	}
	if entryComplete < b10EntryMinComplete {
		t.Errorf("%d of %d entry seeds read complete, want at least %d", entryComplete, b10EntrySeeds, b10EntryMinComplete)
	}
}
