package compose

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/mod/modfile"

	"github.com/geoffmilleraz/fathom/internal/analysis/testinputs"
	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// UnitKeyOptions is what a unit key rests on beside the tree. Provisional.
type UnitKeyOptions struct {
	Inputs TestInputs
	// GoConfig names the one build, such as linux/amd64/cgo0, or is empty.
	GoConfig string
	// Toolchain names the Go toolchain, and Reader is the identity digest of
	// the build that reads. An empty one is an unknown part.
	Toolchain string
	Reader    string
	// LookupEnv gives the current value of a variable. Nil is os.LookupEnv.
	LookupEnv func(string) (string, bool)
}

// UnitKeyUnknown is one part of a unit that no key byte stands for. Part is the
// kind, Name a position or a name, and Code a stop code. Provisional.
type UnitKeyUnknown struct {
	Part string `json:"part"`
	Name string `json:"name"`
	Code string `json:"code"`
}

// UnitKey is the input key of the tests of one package folder. Partial says
// Unknown is not empty, and the key then never equals a whole one. Provisional.
type UnitKey struct {
	Path    string           `json:"path"`
	Key     string           `json:"key"`
	Partial bool             `json:"partial"`
	Unknown []UnitKeyUnknown `json:"unknown"`
}

// UnitKeys is one key for each folder with a _test.go file. Provisional.
type UnitKeys struct {
	Units []UnitKey
	// UnitsUnknown says why the folders are not all known, and is empty when
	// they are.
	UnitsUnknown string
	FilesRead    int
	Skipped      []view.TreeSkip
}

// The key families. A partial key is in its own, so it equals no whole key.
const (
	unitDomain        = "fathom-lang/test-unit"
	unitPartialDomain = unitDomain + "/partial"
)

// unitReader holds what the units of one tree share.
type unitReader struct {
	ctx     context.Context
	r       *GoReading
	reader  *deps.Reader
	byDir   map[string][]string // folder to its files
	refs    map[string]unitRef  // by the name of the input
	sources map[string]*unitSource
}

type unitRef struct {
	refs    []depgraph.SourceRef
	unknown []UnitKeyUnknown
}

// unitSource is what one Go file gives the units that hold it.
type unitSource struct {
	imports []string
	embeds  []string
	unknown []UnitKeyUnknown
}

// ComputeUnitKeys gives each test package folder a depgraph.InputKey over the
// Go files of the folder, the non-test files of the packages it imports, the
// files they embed, their other build files, the module and work files, the
// observed and declared reads, the reader, the toolchain, the program pins and
// hashed environment values. A key is evidence that nothing it covers changed.
// It proves no test result. Nothing is stored or run. Provisional.
func ComputeUnitKeys(ctx context.Context, repo *os.Root, opts UnitKeyOptions, limits Limits) (UnitKeys, error) {
	out := UnitKeys{Units: []UnitKey{}, Skipped: []view.TreeSkip{}}
	reading, err := ReadGoReading(ctx, repo, opts.GoConfig, limits)
	if err != nil {
		return out, err
	}
	reader, err := deps.New()
	if err != nil {
		return out, err
	}
	u := &unitReader{ctx: ctx, r: reading, reader: reader, byDir: map[string][]string{}, refs: map[string]unitRef{}, sources: map[string]*unitSource{}}
	out.FilesRead, out.Skipped = reading.tree.filesRead, reading.tree.skipped
	for _, s := range out.Skipped {
		switch s.Reason {
		case "inventory-limit", "time-limit", "canceled", "unreadable":
			if s.Subtree {
				out.UnitsUnknown = s.Reason
			}
		}
	}

	folders, tested := map[string]bool{}, map[string]bool{}
	for _, p := range reading.paths {
		dir := path.Dir(p)
		u.byDir[dir] = append(u.byDir[dir], p)
		for at := dir; !folders[at]; at = path.Dir(at) {
			folders[at] = true
		}
		if strings.HasSuffix(p, "_test.go") && !goIgnoredName(p) && !slices.ContainsFunc(strings.Split(dir, "/"), func(s string) bool {
			return s == "testdata" || s == "vendor" || s != "." && (strings.HasPrefix(s, "_") || strings.HasPrefix(s, "."))
		}) {
			tested[dir] = true
		}
	}
	var observed testinputs.Map
	if opts.Inputs.ObservedDir != "" {
		root, err := filepath.Abs(repo.Name())
		if err != nil {
			return out, errors.New("cannot place the tree root")
		}
		if observed, err = testinputs.Load(opts.Inputs.ObservedDir, root); err != nil {
			return out, InputError{errors.New("observed test inputs: meta.json was not read")}
		}
	}
	var declared declaredInputs
	if opts.Inputs.Declared != nil {
		if declared, err = parseDeclared(opts.Inputs.Declared, folders); err != nil {
			return out, err
		}
	}
	lookup := opts.LookupEnv
	if lookup == nil {
		lookup = os.LookupEnv
	}
	platform := cmp.Or(opts.GoConfig, "any")
	starts := programStarts(repo, reading.tree, reading.paths, limits.Bytes)

	for _, dir := range slices.Sorted(maps.Keys(tested)) {
		sources := map[string]depgraph.SourceRef{}
		unknown := map[UnitKeyUnknown]bool{}
		miss := func(part, name, code string) { unknown[UnitKeyUnknown{part, name, code}] = true }
		add := func(ref unitRef) {
			for _, s := range ref.refs {
				sources[s.Path] = s
			}
			for _, m := range ref.unknown {
				unknown[m] = true
			}
		}
		u.closure(dir, add, miss)

		record, seen := observed.Packages[dir]
		entry := declared.Packages[dir]
		names := slices.Clone(entry.Env)
		if !seen {
			miss("observed", dir, "")
		} else {
			if record.Partial {
				miss("observed-partial", dir, "")
			}
			read := map[string]bool{}
			for _, o := range append(slices.Collect(maps.Values(record.Tests)), record.Observed) {
				for _, f := range o.Files {
					read[f] = true
				}
				for _, n := range o.Env {
					if !slices.Contains(entry.Env, n) && !slices.Contains(declared.EnvIgnored, n) {
						miss("env", n, "")
					}
				}
				if o.Unknown > 0 {
					miss("observed-partial", dir, "")
				}
			}
			for f := range read {
				// A folder counts by its names alone.
				add(u.file(f))
			}
		}
		for _, r := range entry.Reads {
			add(u.declaredRead(r))
		}

		tools := map[string]string{}
		if opts.Toolchain == "" {
			miss("toolchain", "go", "")
		} else {
			tools["go"] = opts.Toolchain
		}
		if opts.Reader == "" {
			miss("reader", "reader", "")
		} else {
			tools["reader"] = opts.Reader
		}
		if starts[dir] && entry.Programs == nil {
			miss("program", dir, stopProgramStart)
		}
		for name, pin := range entry.Programs {
			if pin == "" {
				miss("program", name, "")
			} else {
				tools["program:"+name] = pin
			}
		}
		env := map[string]string{}
		for _, n := range names {
			env[n] = "unset"
			if value, ok := lookup(n); ok {
				sum := sha256.Sum256([]byte(value))
				env[n] = "set:" + hex.EncodeToString(sum[:])
			}
		}

		unit := UnitKey{Path: dir, Partial: len(unknown) > 0, Unknown: []UnitKeyUnknown{}}
		unit.Unknown = append(unit.Unknown, slices.SortedFunc(maps.Keys(unknown), func(a, b UnitKeyUnknown) int {
			return cmp.Or(cmp.Compare(a.Part, b.Part), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Code, b.Code))
		})...)
		domain := unitDomain
		if unit.Partial {
			domain = unitPartialDomain
		}
		unit.Key = string(depgraph.InputKey(depgraph.KeyInputs{
			Domain: domain, Epoch: 1, Task: dir, Platform: platform,
			Sources: slices.Collect(maps.Values(sources)), ToolchainPackages: tools, Env: env,
		}))
		out.Units = append(out.Units, unit)
	}
	return out, nil
}

// closure adds the build inputs of the tests of dir: its Go files, the non-test
// files of every package they import, and what the module and work files say.
func (u *unitReader) closure(dir string, add func(unitRef), miss func(part, name, code string)) {
	tree, repo := u.r.tree, u.r.repo
	g := tree.g
	visited := map[string]bool{dir: true}
	queue := []string{dir}
	modules := map[string]bool{}
	imported := map[string]bool{} // folders an import may name and no Go file was listed in
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		if m := g.moduleOf(at); m == nil {
			miss("stop", at, goStopNoModule)
		} else {
			modules[m.dir] = true
		}
		for _, p := range u.byDir[at] {
			if ext := path.Ext(p); ext != ".go" {
				// The module and work files are added below.
				if buildFile(p) && ext != ".mod" && ext != ".sum" && ext != ".work" {
					add(u.file(p))
				}
				continue
			}
			test := strings.HasSuffix(p, "_test.go")
			if test && at != dir {
				continue
			}
			add(u.file(p))
			if goIgnoredName(p) {
				continue
			}
			src := u.source(p)
			for _, m := range src.unknown {
				miss(m.Part, m.Name, m.Code)
			}
			for _, e := range src.embeds {
				add(u.file(e))
			}
			for _, name := range src.imports {
				own, others := g.resolve(at, name)
				targets := []string{own}
				for _, c := range others {
					miss("stop", p, c.code)
					targets = append(targets, c.to)
				}
				for _, to := range targets {
					if to != "" && !visited[to] {
						visited[to] = true
						queue = append(queue, to)
					}
				}
				if m := g.moduleOf(at); own == "" && m != nil && m.path != "" {
					if rest, ok := strings.CutPrefix(name, m.path+"/"); ok {
						imported[path.Join(m.dir, rest)] = true
					}
				}
			}
		}
	}

	for _, s := range tree.stops {
		switch s.Code {
		case goStopPath: // Judged below, by what the closure imports.
		case goStopFile, goStopParse, goStopBuild:
			if visited[path.Dir(s.Path)] {
				miss("stop", s.Path, s.Code)
			}
		default:
			miss("stop", s.Path, s.Code)
		}
	}
	// A skipped path hides an input when it is a folder of the closure, is under
	// an imported one, or is a build file of one.
	for _, s := range tree.skipped {
		if s.Reason == "vcs-metadata" {
			continue
		}
		hides := visited[path.Dir(s.Path)] && (buildFile(s.Path) || strings.HasSuffix(s.Path, ".go"))
		for folder := range imported {
			hides = hides || s.Path == "." || folder == s.Path || strings.HasPrefix(folder, s.Path+"/")
		}
		if hides || visited[s.Path] {
			miss("unread", s.Path, "")
		}
	}

	// The requirements of a module that go.work uses, or that a replace names,
	// change the versions the build selects, imported or not.
	var more []string
	for _, p := range u.r.paths {
		if path.Base(p) == "go.work" {
			more = append(more, u.localModules(repo, p, miss)...)
		}
	}
	more = append(more, slices.Sorted(maps.Keys(modules))...)
	read := map[string]bool{}
	for len(more) > 0 {
		at := more[0]
		more = more[1:]
		if !read[at] {
			read[at], modules[at] = true, true
			more = append(more, u.localModules(repo, path.Join(at, "go.mod"), miss)...)
		}
	}

	for _, p := range u.r.paths {
		switch path.Base(p) {
		case "go.work", "go.work.sum":
		case "go.mod", "go.sum":
			if !modules[path.Dir(p)] {
				continue
			}
		case "modules.txt":
			if at := path.Dir(p); path.Base(at) != "vendor" || !modules[path.Dir(at)] {
				continue
			}
		default:
			continue
		}
		add(u.file(p))
	}
}

// localModules gives the tree folders that a go.mod or go.work builds with. It
// names the file when one is outside the tree or written as an absolute path.
func (u *unitReader) localModules(repo *os.Root, p string, miss func(part, name, code string)) []string {
	root, err := filepath.Abs(repo.Name())
	data, readErr := goReadFile(repo, p, u.r.limits.Bytes)
	if err != nil || readErr != nil {
		return nil // A file that is there and not read is already an unknown part.
	}
	var written []string
	var replaces []*modfile.Replace
	if path.Base(p) == "go.mod" {
		if mod, err := modfile.Parse(p, data, nil); err == nil {
			replaces = mod.Replace
		}
	} else if work, err := modfile.ParseWork(p, data, nil); err == nil {
		replaces = work.Replace
		for _, use := range work.Use {
			written = append(written, use.Path)
		}
	}
	for _, r := range replaces {
		if r.New.Version == "" {
			written = append(written, r.New.Path)
		}
	}
	var inside []string
	for _, w := range written {
		if to, outside := goPlace(root, path.Dir(p), w); outside || to == "" {
			miss("replace", p, "")
		} else {
			inside = append(inside, to)
		}
	}
	return inside
}

// source reads the imports and embed patterns of one Go file once.
func (u *unitReader) source(p string) *unitSource {
	if s := u.sources[p]; s != nil {
		return s
	}
	s := &unitSource{}
	u.sources[p] = s
	miss := func(part, code string) { s.unknown = append(s.unknown, UnitKeyUnknown{part, p, code}) }
	src, err := goReadFile(u.r.repo, p, u.r.limits.Bytes)
	if err != nil {
		miss("unread", "")
		return s
	}
	// A file that the build does not have adds no import and no pattern.
	if in, _ := u.r.build.has(p, src); !in {
		return s
	}
	file, err := parser.ParseFile(token.NewFileSet(), "", src, parser.ImportsOnly)
	if err != nil {
		miss("stop", goStopParse)
		return s
	}
	for _, spec := range file.Imports {
		switch name, err := strconv.Unquote(spec.Path.Value); {
		case err != nil:
			miss("stop", goStopParse)
		case name == "C":
			// The C compiler can include any file.
			miss("cgo", "")
		default:
			s.imports = append(s.imports, name)
		}
	}
	directives, code := goEmbedDirectives(src)
	if code != "" {
		miss("stop", code)
	}
	if len(directives) == 0 {
		return s
	}
	synthetic := "package p\nimport _ \"embed\"\n"
	for _, d := range directives {
		synthetic += d + "\nvar _ string\n"
	}
	read, err := u.reader.ReadFile(u.ctx, u.r.repo.FS(), deps.Input{Path: p, Dialect: "go"}, []byte(synthetic))
	if err != nil || u.ctx.Err() != nil {
		miss("stop", goStopEmbed)
		return s
	}
	if slices.ContainsFunc(read.Unknowns, func(un deps.Unknown) bool { return un.Line >= 3 }) {
		miss("stop", goStopEmbed)
	}
	for _, e := range read.Edges {
		if e.Kind == deps.KindEmbed {
			s.embeds = append(s.embeds, e.To)
		}
	}
	return s
}

// file is the ref of one path: its content, the target of a link, or that
// nothing is there.
func (u *unitReader) file(p string) unitRef {
	if ref, ok := u.refs[p]; ok {
		return ref
	}
	var ref unitRef
	unknown := func(part string) { ref.unknown = []UnitKeyUnknown{{part, p, ""}} }
	info, err := u.r.repo.Lstat(filepath.FromSlash(p))
	switch {
	case u.ctx.Err() != nil:
		unknown("unread")
	case errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR):
		ref.refs = []depgraph.SourceRef{{Path: "absent\x00" + p}}
	case err != nil:
		unknown("unread")
	case info.IsDir():
		ref = u.listing(p)
	case info.Mode()&fs.ModeSymlink == 0 && (!info.Mode().IsRegular() || info.Size() > u.r.limits.Bytes):
		unknown("unread")
	default:
		refs, err := depgraph.Materialize(u.r.repo.FS(), []string{p})
		if err != nil {
			unknown("unread")
			break
		}
		ref.refs = refs
		// The bytes behind a link are another file's.
		if info.Mode()&fs.ModeSymlink != 0 {
			unknown("link")
		}
	}
	u.refs[p] = ref
	return ref
}

// listing is the ref of the sorted names and types of the children of a folder.
func (u *unitReader) listing(p string) unitRef {
	entries, err := fs.ReadDir(u.r.repo.FS(), p)
	if err != nil {
		return unitRef{unknown: []UnitKeyUnknown{{"unread", p, ""}}}
	}
	h := sha256.New()
	for _, e := range entries {
		h.Write([]byte(e.Type().String() + "\x00" + e.Name() + "\x00"))
	}
	return unitRef{refs: []depgraph.SourceRef{{Path: "dir\x00" + p, Digest: h.Sum(nil)}}}
}

// declaredRead is the refs of a declared read. A name that ends in / covers all
// below it, and a folder without the slash covers its direct files.
func (u *unitReader) declaredRead(read string) unitRef {
	folder, recursive := strings.CutSuffix(read, "/")
	info, err := u.r.repo.Lstat(filepath.FromSlash(folder))
	if err != nil || !info.IsDir() {
		return u.file(folder)
	}
	out := unitRef{}
	add := func(ref unitRef) {
		out.refs = append(out.refs, ref.refs...)
		out.unknown = append(out.unknown, ref.unknown...)
	}
	add(u.listing(folder))
	if !recursive {
		entries, err := fs.ReadDir(u.r.repo.FS(), folder)
		if err != nil {
			return out
		}
		for _, e := range entries {
			if !e.IsDir() {
				add(u.file(path.Join(folder, e.Name())))
			}
		}
		return out
	}
	under := func(p, dir string) bool { return dir == "." || p == dir || strings.HasPrefix(p, dir+"/") }
	for _, p := range u.r.paths {
		if under(p, folder) {
			add(u.file(p))
		}
	}
	// What the inventory left out is below the folder, or holds it.
	for _, s := range u.r.tree.skipped {
		if s.Reason == "vcs-metadata" && folder == "." {
			continue
		}
		if under(s.Path, folder) || s.Subtree && under(folder, s.Path) {
			out.unknown = append(out.unknown, UnitKeyUnknown{"unread", s.Path, ""})
		}
	}
	return out
}
