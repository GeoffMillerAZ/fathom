package compose

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// GoPackageReach is the set of Go packages a change to the seed files can
// reach through written imports. Provisional. Every list is sorted.
type GoPackageReach struct {
	Packages  []GoPackageNode `json:"packages"`
	Arcs      []GoPackageArc  `json:"arcs"`
	Complete  bool            `json:"complete"`
	Stoppers  []GoPackageStop `json:"stoppers"`
	FilesRead int             `json:"files_read"`
	Skipped   []view.TreeSkip `json:"skipped"`
}

// GoPackageNode is one reached package folder. TestOnly says the change reaches
// only the tests of the folder, so nothing that imports the folder is reached
// through it. ImportPath is empty when no go.mod names the folder.
type GoPackageNode struct {
	Path       string `json:"path"`
	ImportPath string `json:"import_path"`
	Depth      int    `json:"depth"`
	TestOnly   bool   `json:"test_only"`
}

// GoPackageArc is one written import between two package folders. File and Line
// place it. BuildTagged says a build constraint, a target file name or an
// import of "C" can keep the file out of a build.
type GoPackageArc struct {
	From        string `json:"from"`
	To          string `json:"to"`
	File        string `json:"file"`
	Line        int    `json:"line"`
	Test        bool   `json:"test"`
	BuildTagged bool   `json:"build_tagged"`
}

// GoPackageStop is one reason the set may miss a package. To is the folder an
// import may name, and is empty when the stop has no single target.
type GoPackageStop struct {
	Code   string `json:"code"`
	Path   string `json:"path"`
	Line   int    `json:"line"`
	To     string `json:"to"`
	Reason string `json:"reason"`
}

// The stop codes of ReverseGoPackages.
const (
	goStopSeed         = "unread-seed"
	goStopPath         = "unread-path"
	goStopFile         = "unread-go-file"
	goStopParse        = "unparsed-go-file"
	goStopManifest     = "unread-go-mod"
	goStopWork         = "unread-go-work"
	goStopNoModule     = "no-module"
	goStopStandardName = "standard-name"
	goStopReplace      = "replace"
	goStopWorkspace    = "workspace"
	goStopVendor       = "vendor"
	goStopRelative     = "relative-import"
	goStopEmbed        = "unread-embed"
	goStopBuild        = "undecided-build"
)

var goStopReasons = map[string]string{
	goStopSeed:         "the seed was not read as a file of the tree",
	goStopPath:         "a path that could hold Go files was not read",
	goStopFile:         "a Go file was not read, so its imports are unknown",
	goStopParse:        "the imports of a Go file do not parse",
	goStopManifest:     "a go.mod that governs Go files gives no module path",
	goStopWork:         "a go.work does not parse",
	goStopNoModule:     "no go.mod in the tree names the module",
	goStopStandardName: "the first element of the module path has no dot, so the standard library may own the name",
	goStopReplace:      "a replace directive may move the import",
	goStopWorkspace:    "a workspace may move the import",
	goStopVendor:       "a vendor folder may supply the import",
	goStopRelative:     "a relative import has no meaning in module mode",
	goStopEmbed:        "a go:embed pattern was not read",
	goStopBuild:        "whether the build has a Go file is not known",
}

// Target names of Go's file name rule, including historical ones.
var (
	goFileOS   = strings.Fields("aix android darwin dragonfly freebsd hurd illumos ios js linux nacl netbsd openbsd plan9 solaris wasip1 windows zos")
	goFileArch = strings.Fields("386 amd64 amd64p32 arm armbe arm64 arm64be loong64 mips mipsle mips64 mips64le mips64p32 mips64p32le ppc ppc64 ppc64le riscv riscv64 s390 s390x sparc sparc64 wasm")
)

type goModule struct {
	dir, path string
	// localReplace says the go.mod builds with another folder of the tree.
	localReplace bool
}

// goReplacement is a replace directive that names a folder. dir is empty when
// the folder cannot be placed in or out of the tree.
type goReplacement struct{ old, dir string }

type goReverse struct {
	modules  map[string]*goModule // by folder
	goDirs   map[string]bool      // folders that hold a Go file
	unread   []string             // paths that may be linked folders
	replaces []goReplacement
	used     []*goModule // modules a go.work uses
	badWorks []string    // go.work files that were not read
	badUses  []goUse     // use lines whose folder is not known
}

type goUse struct {
	file string
	line int
}

type goCandidate struct{ code, to string }

// ReverseGoPackages answers which Go packages a change to the seed files can
// reach. Provisional. A seed is the path of a Go file of the tree. An import
// path under a module path names one folder in every build, so the arcs come
// from the written imports of every Go file, tests and build-tagged files
// included, whatever its size. The deps reader is not used.
//
// The claim is module mode over written imports. It leaves out a package
// outside the tree that imports back into it, a go.work or a replace above the
// tree root, and a file that is read or embedded and not imported. A module
// that takes another module of the tree at a required version does not read the
// tree folder, so that import is no arc. Complete is true when no stop is
// left. Only Entries, Files and Bytes of limits apply, and a zero Files is no
// file limit.
func ReverseGoPackages(ctx context.Context, repo *os.Root, seeds []string, limits Limits) (GoPackageReach, error) {
	for _, seed := range seeds {
		if !validTreePath(seed) || !strings.HasSuffix(seed, ".go") {
			return GoPackageReach{}, InputError{fmt.Errorf("%q: a Go package seed is the path of a .go file in the tree", seed)}
		}
	}
	lib, tests := map[string]bool{}, map[string]bool{}
	for _, seed := range seeds {
		// A test file and a file the go command ignores reach no importer.
		switch {
		case goIgnoredName(seed):
		case strings.HasSuffix(seed, "_test.go"):
			tests[path.Dir(seed)] = true
		default:
			lib[path.Dir(seed)] = true
		}
	}
	paths, skipped := Inventory(ctx, repo.FS(), limits.Entries)
	var unread []string
	for _, seed := range slices.Compact(slices.Sorted(slices.Values(seeds))) {
		if _, found := slices.BinarySearch(paths, seed); found {
			continue
		}
		unread = append(unread, seed)
		// An ignored name that was not read still seeds its folder.
		if strings.HasSuffix(seed, "_test.go") {
			tests[path.Dir(seed)] = true
		} else {
			lib[path.Dir(seed)] = true
		}
	}
	t, err := readGoTree(ctx, repo, paths, skipped, len(lib) > 0, nil, nil, limits)
	if err != nil {
		return GoPackageReach{}, err
	}
	q := t.query(lib, tests)
	out := GoPackageReach{Packages: []GoPackageNode{}, Arcs: q.arcs, Stoppers: q.stops, FilesRead: t.filesRead, Skipped: t.skipped}
	for _, seed := range unread {
		out.Stoppers = append(out.Stoppers, newGoStop(goStopSeed, seed, 0, ""))
	}
	for dir := range maps.Keys(q.testDepth) {
		if _, library := q.depth[dir]; !library {
			out.Packages = append(out.Packages, GoPackageNode{Path: dir, ImportPath: t.g.importPath(dir), Depth: q.testDepth[dir], TestOnly: true})
		}
	}
	for dir, d := range q.depth {
		if td, tested := q.testDepth[dir]; tested {
			d = min(d, td)
		}
		out.Packages = append(out.Packages, GoPackageNode{Path: dir, ImportPath: t.g.importPath(dir), Depth: d})
	}
	slices.SortFunc(out.Packages, func(a, b GoPackageNode) int { return cmp.Compare(a.Path, b.Path) })
	slices.SortFunc(out.Arcs, func(a, b GoPackageArc) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.To, b.To))
	})
	out.Arcs = slices.Compact(out.Arcs)
	out.Stoppers = sortGoStops(out.Stoppers)
	out.Complete = len(out.Stoppers) == 0
	return out, nil
}

func newGoStop(code, file string, line int, to string) GoPackageStop {
	return GoPackageStop{Code: code, Path: file, Line: line, To: to, Reason: goStopReasons[code]}
}

func sortGoStops(stops []GoPackageStop) []GoPackageStop {
	slices.SortFunc(stops, func(a, b GoPackageStop) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Code, b.Code), cmp.Compare(a.To, b.To))
	})
	return slices.Compact(stops)
}

// goTree is one reading of a tree, which any number of queries share.
type goTree struct {
	skipped   []view.TreeSkip // the inventory skips and the files not read
	g         *goReverse
	imports   map[string][]GoPackageArc // by target folder
	maybes    []goMaybe
	stops     []GoPackageStop // what the reading itself found
	filesRead int
	// propagates says the Go files were read, so a change can reach importers.
	propagates bool
}

type goMaybe struct {
	arc  GoPackageArc
	code string
}

// readGoTree reads the manifests and, when propagates, every Go file. gone
// names folders that held a Go file before the change. When it is not nil, a
// folder whose Go file was not followed can be imported too. A file that build
// does not have gives no import.
func readGoTree(ctx context.Context, repo *os.Root, paths []string, skipped []view.TreeSkip, propagates bool, gone []string, build *goBuild, limits Limits) (*goTree, error) {
	t := &goTree{g: &goReverse{modules: map[string]*goModule{}, goDirs: map[string]bool{}}, imports: map[string][]GoPackageArc{}, propagates: propagates, stops: []GoPackageStop{}}
	g := t.g
	stop := func(code, file string, line int, to string) {
		t.stops = append(t.stops, newGoStop(code, file, line, to))
	}
	// Each file that is not read is listed as skipped, with the limit that
	// stopped it.
	t.skipped = slices.Clone(skipped)
	budget, reads := limits.Bytes, 0
	read := func(name string) ([]byte, bool) {
		var data []byte
		var reason string
		switch {
		case ctx.Err() != nil:
			reason = treeContextReason(ctx)
		case limits.Files > 0 && reads >= limits.Files:
			reason = "file-limit"
		case !validTreePath(name):
			reason = "unreadable"
		default:
			var err error
			switch data, err = goReadFile(repo, name, budget); {
			case errors.Is(err, errGoByteLimit):
				reason = "byte-limit"
			case err != nil:
				reason = "unreadable"
			}
		}
		if reason != "" {
			t.skipped = append(t.skipped, view.TreeSkip{Path: name, Reason: reason})
			return nil, false
		}
		reads++
		budget -= int64(len(data))
		return data, true
	}
	// A limit that stopped the whole inventory stops any answer.
	if propagates || len(paths) == 0 {
		for _, s := range skipped {
			base := path.Base(s.Path)
			switch {
			case s.Reason == "vcs-metadata":
			case s.Reason != "not-regular":
				stop(goStopPath, s.Path, 0, "")
			case strings.HasSuffix(base, ".go"):
				if !goIgnoredName(base) {
					stop(goStopFile, s.Path, 0, "")
					if gone != nil {
						g.goDirs[path.Dir(s.Path)] = true
					}
				}
			case base == "go.mod":
				stop(goStopManifest, s.Path, 0, "")
			case base == "go.work":
				stop(goStopWork, s.Path, 0, "")
			default:
				g.unread = append(g.unread, s.Path)
			}
		}
	}
	for _, p := range paths {
		if strings.HasSuffix(p, ".go") {
			g.goDirs[path.Dir(p)] = true
		}
	}
	for _, dir := range gone {
		g.goDirs[dir] = true
	}
	tree, err := filepath.Abs(repo.Name())
	if err != nil {
		return nil, errors.New("cannot place the tree root")
	}
	g.readModules(tree, paths, read)
	if propagates {
		for _, p := range g.badWorks {
			stop(goStopWork, p, 0, "")
		}
		for _, u := range g.badUses {
			stop(goStopWorkspace, u.file, u.line, "")
		}
	}

	blamed := map[*goModule]bool{}
	for _, p := range paths {
		if !propagates || !strings.HasSuffix(p, ".go") || goIgnoredName(p) {
			continue
		}
		src, ok := read(p)
		if !ok {
			stop(goStopFile, p, 0, "")
			continue
		}
		t.filesRead++
		in, known := build.has(p, src)
		if !in {
			continue
		}
		if !known {
			stop(goStopBuild, p, 0, "")
		}
		if m := g.moduleOf(path.Dir(p)); m != nil && m.path == "" && !blamed[m] {
			blamed[m] = true
			stop(goStopManifest, path.Join(m.dir, "go.mod"), 0, "")
		}
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, p, src, parser.ImportsOnly|parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			stop(goStopParse, p, 0, "")
			continue
		}
		arc := GoPackageArc{From: path.Dir(p), File: p, Test: strings.HasSuffix(p, "_test.go"), BuildTagged: goBuildTagged(p, file)}
		for _, spec := range file.Imports {
			name, err := strconv.Unquote(spec.Path.Value)
			if err != nil || name == "C" {
				continue
			}
			arc.Line = set.PositionFor(spec.Path.Pos(), false).Line
			own, others := g.resolve(arc.From, name)
			if own != "" && len(others) == 0 {
				arc.To = own
				t.imports[own] = append(t.imports[own], arc)
				continue
			}
			for _, c := range others {
				arc.To = c.to
				t.maybes = append(t.maybes, goMaybe{arc, c.code})
				if own != "" {
					arc.To = own
					t.maybes = append(t.maybes, goMaybe{arc, c.code})
				}
			}
		}
	}

	slices.SortFunc(t.skipped, func(a, b view.TreeSkip) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Reason, b.Reason))
	})
	return t, nil
}

// goQuery is what one set of seed folders reaches.
type goQuery struct {
	depth, testDepth map[string]int // by folder, library and tests only
	arcs             []GoPackageArc
	stops            []GoPackageStop // unsorted
}

// query walks from the folders whose library changed and from those where only
// the tests did.
func (t *goTree) query(lib, tests map[string]bool) goQuery {
	g := t.g
	q := goQuery{depth: map[string]int{}, testDepth: map[string]int{}, arcs: []GoPackageArc{}, stops: slices.Clone(t.stops)}
	depth, testDepth := q.depth, q.testDepth
	stop := func(code, file string, line int, to string) {
		q.stops = append(q.stops, newGoStop(code, file, line, to))
	}
	for dir := range tests {
		testDepth[dir] = 0
	}
	queue := slices.Sorted(maps.Keys(lib))
	for _, dir := range queue {
		depth[dir] = 0
	}

	// Library arcs carry the change on. A test arc ends at the importing tests.
	for len(queue) > 0 {
		dir := queue[0]
		queue = queue[1:]
		for _, arc := range t.imports[dir] {
			q.arcs = append(q.arcs, arc)
			next := depth[dir] + 1
			if arc.Test {
				if d, seen := testDepth[arc.From]; !seen || next < d {
					testDepth[arc.From] = next
				}
			} else if _, seen := depth[arc.From]; !seen {
				depth[arc.From] = next
				queue = append(queue, arc.From)
			}
		}
		switch m := g.moduleOf(dir); {
		case m == nil:
			stop(goStopNoModule, dir, 0, "")
		case m.path == "": // The manifest already stops the answer.
		case !strings.Contains(strings.SplitN(m.path, "/", 2)[0], "."):
			stop(goStopStandardName, dir, 0, "")
		}
	}
	for _, m := range t.maybes {
		_, reached := depth[m.arc.To]
		if reached || (m.arc.To == "" && t.propagates) {
			stop(m.code, m.arc.File, m.arc.Line, m.arc.To)
		}
	}

	return q
}

var errGoByteLimit = errors.New("byte limit")

func goReadFile(repo *os.Root, name string, limit int64) ([]byte, error) {
	f, err := repo.Open(filepath.FromSlash(name))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err == nil && int64(len(data)) > limit {
		return nil, errGoByteLimit
	}
	return data, err
}

// goIgnoredName says the go command never builds the file.
func goIgnoredName(name string) bool {
	base := path.Base(name)
	return strings.HasPrefix(base, "_") || strings.HasPrefix(base, ".")
}

func goBuildTagged(name string, file *ast.File) bool {
	stem, _, _ := strings.Cut(path.Base(name), ".")
	stem = strings.TrimSuffix(stem, "_test")
	if i := strings.LastIndexByte(stem, '_'); i >= 0 && (slices.Contains(goFileOS, stem[i+1:]) || slices.Contains(goFileArch, stem[i+1:])) {
		return true
	}
	for _, group := range file.Comments {
		for _, c := range group.List {
			if c.Pos() < file.Package && (constraint.IsGoBuild(c.Text) || constraint.IsPlusBuild(c.Text)) {
				return true
			}
		}
	}
	return slices.ContainsFunc(file.Imports, func(s *ast.ImportSpec) bool { return s.Path.Value == `"C"` || s.Path.Value == "`C`" })
}

// readModules reads every go.mod and go.work. A manifest it cannot read keeps
// an empty module path.
func (g *goReverse) readModules(root string, paths []string, read func(string) ([]byte, bool)) {
	replace := func(dir string, list []*modfile.Replace) (local bool) {
		for _, r := range list {
			if r.New.Version != "" {
				continue
			}
			if to, outside := goPlace(root, dir, r.New.Path); !outside {
				g.replaces = append(g.replaces, goReplacement{r.Old.Path, to})
				local = true
			}
		}
		return local
	}
	var works []string
	for _, p := range paths {
		dir := path.Dir(p)
		switch path.Base(p) {
		case "go.work":
			works = append(works, p)
		case "go.mod":
			m := &goModule{dir: dir}
			g.modules[dir] = m
			data, ok := read(p)
			if !ok {
				continue
			}
			if mod, err := modfile.Parse(p, data, nil); err == nil && mod.Module != nil {
				m.path = mod.Module.Mod.Path
				m.localReplace = replace(dir, mod.Replace)
			}
		}
	}
	for _, p := range works {
		data, ok := read(p)
		work, err := modfile.ParseWork(p, data, nil)
		if !ok || err != nil {
			g.badWorks = append(g.badWorks, p)
			continue
		}
		replace(path.Dir(p), work.Replace)
		for _, use := range work.Use {
			dir, outside := goPlace(root, path.Dir(p), use.Path)
			if outside {
				continue
			}
			if m := g.modules[dir]; m != nil {
				g.used = append(g.used, m)
			} else if dir == "" || g.linked(dir) {
				g.badUses = append(g.badUses, goUse{p, use.Syntax.Start.Line})
			}
		}
	}
}

// goPlace gives the tree folder that a path written in a manifest of dir names.
// It is empty for an absolute path, which may name any folder. root is the
// absolute path of the tree, because ../NAME can lead back into it.
func goPlace(root, dir, written string) (to string, outside bool) {
	target := strings.ReplaceAll(written, `\`, "/")
	if path.IsAbs(target) || (len(target) > 1 && target[1] == ':') {
		return "", false
	}
	to = path.Join(dir, target)
	if to != ".." && !strings.HasPrefix(to, "../") {
		return to, false
	}
	rel, err := filepath.Rel(root, filepath.Join(root, filepath.FromSlash(to)))
	if err != nil || !filepath.IsLocal(rel) {
		return "", true
	}
	return filepath.ToSlash(rel), false
}

// linked says a link that was not followed stands at dir or above it.
func (g *goReverse) linked(dir string) bool {
	for ; dir != "." && dir != "/"; dir = path.Dir(dir) {
		if slices.Contains(g.unread, dir) {
			return true
		}
	}
	return false
}

func (g *goReverse) moduleOf(dir string) *goModule {
	for ; ; dir = path.Dir(dir) {
		if m := g.modules[dir]; m != nil || dir == "." {
			return m
		}
	}
}

func (g *goReverse) importPath(dir string) string {
	if i := strings.LastIndex("/"+dir, "/vendor/"); i >= 0 {
		return dir[i+len("vendor/"):]
	}
	m := g.moduleOf(dir)
	if m == nil || m.path == "" {
		return ""
	}
	if m.dir == "." {
		return path.Join(m.path, dir)
	}
	return m.path + strings.TrimPrefix(dir, m.dir)
}

// folder places name, an import path under prefix, in the module rooted at
// base. It is empty when the name is not there, and unread when a link that
// was not followed stands on the way.
func (g *goReverse) folder(base, prefix, name string) (dir string, unread bool) {
	rest, ok := strings.CutPrefix(name+"/", prefix+"/")
	if !ok {
		return "", false
	}
	dir = path.Join(base, rest)
	if g.linked(dir) {
		return "", true
	}
	for at := dir; at != base; at = path.Dir(at) {
		if g.modules[at] != nil {
			return "", false
		}
	}
	if !g.goDirs[dir] {
		return "", false
	}
	return dir, false
}

// resolve gives the folder a written import names in the module of its own
// file, and every other folder that another build setup could give the name.
func (g *goReverse) resolve(from, name string) (own string, others []goCandidate) {
	add := func(code, to string, unread bool) {
		if unread {
			code, to = goStopPath, ""
		} else if to == "" || to == own {
			return
		}
		if c := (goCandidate{code, to}); !slices.Contains(others, c) {
			others = append(others, c)
		}
	}
	if name == "." || name == ".." || strings.HasPrefix(name, "./") || strings.HasPrefix(name, "../") {
		dir := path.Join(from, name)
		add(goStopRelative, dir, g.linked(dir))
		return "", others
	}
	if path.Clean(name) != name {
		return "", nil // The go command refuses the path.
	}
	m := g.moduleOf(from)
	if m != nil && m.path != "" {
		dir, unread := g.folder(m.dir, m.path, name)
		if unread {
			add("", "", true)
		}
		own = dir
	}
	for at := from; ; at = path.Dir(at) {
		// A nested module keeps its own vendor folder.
		if dir := path.Join(at, "vendor", name); g.goDirs[dir] || g.linked(dir) {
			add(goStopVendor, dir, g.linked(dir))
		}
		if at == "." {
			break
		}
	}
	for _, r := range g.replaces {
		if _, covered := strings.CutPrefix(name+"/", r.old+"/"); covered && r.dir == "" {
			others = append(others, goCandidate{goStopReplace, ""})
		} else {
			dir, unread := g.folder(r.dir, r.old, name)
			add(goStopReplace, dir, unread)
		}
	}
	for _, u := range g.used {
		dir, unread := g.folder(u.dir, u.path, name)
		add(goStopWorkspace, dir, unread)
	}
	// Another module of the tree may build this file through its replace. A
	// file with no module may stand below a go.mod above the tree root.
	for _, o := range g.modules {
		if o == m || o.path == "" || !(o.localReplace || m == nil) {
			continue
		}
		code := goStopReplace
		if m == nil {
			code = goStopNoModule
		}
		dir, unread := g.folder(o.dir, o.path, name)
		add(code, dir, unread)
	}
	return own, others
}
