package compose

import (
	"context"
	"errors"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

const (
	rollupGoPackage = "go-package"
	rollupGoTest    = "go-test"
	rollupGoModule  = "go-module"
	rollupFile      = "file"
	rollupExternal  = "ext"
)

// Rollup reasons. A file unit carries one; an incomplete unit lists causes.
const (
	rollupNoGoModule       = "no-go-module"
	rollupUnreadGoModule   = "unreadable-go-module"
	rollupNoModulePath     = "no-module-path"
	rollupExcludedDir      = "excluded-directory"
	rollupExcludedName     = "excluded-name"
	rollupNotGoSource      = "not-go-source"
	rollupDocumentation    = "documentation-package"
	rollupMemberIncomplete = "member-incomplete"
	rollupBuildConstraint  = "build-constraint"
	rollupTargetSuffix     = "target-suffix"
	rollupCgoImport        = "cgo-import"
	rollupPackageClause    = "package-clause"
	rollupHeaderUnread     = "header-unread"
	rollupSkippedMember    = "skipped-member"
	rollupSkippedManifest  = "skipped-manifest"
	rollupNoMembers        = "no-members"
	rollupNotRead          = "not-read"
	rollupDuplicateModule  = "duplicate-module"
	rollupDuplicateImport  = "duplicate-import-path"
	rollupUnresolvedEdge   = "unresolved-edge"
)

// RollupCause is why a unit reads incomplete.
type RollupCause struct {
	Code string `json:"code"`
	Path string `json:"path,omitempty"`
}

// RollupUnit is one unit.
type RollupUnit struct {
	ID         string        `json:"id"`
	Kind       string        `json:"kind"`
	Key        string        `json:"key"`
	Dir        string        `json:"dir,omitempty"`
	Module     string        `json:"module,omitempty"`
	Reason     string        `json:"reason,omitempty"`
	Resolution string        `json:"resolution,omitempty"`
	Pins       []string      `json:"pins,omitempty"`
	Members    []string      `json:"members"`
	Packages   []string      `json:"packages,omitempty"`
	Complete   bool          `json:"complete"`
	Incomplete []RollupCause `json:"incomplete"`
	// Drift is set on npm-package units.
	Drift *RollupDrift `json:"drift,omitempty"`
}

// RollupEdge counts the file edges between two units. An edge of kind
// declared comes from a manifest and counts no file.
type RollupEdge struct {
	From      string `json:"from"`
	To        string `json:"to"`
	Kind      string `json:"kind"`
	FileEdges int    `json:"file_edges,omitempty"`
	Files     int    `json:"member_files,omitempty"`
}

// RollupCount counts edges held by one unit.
type RollupCount struct {
	Unit      string `json:"unit"`
	Kind      string `json:"kind"`
	FileEdges int    `json:"file_edges"`
	Files     int    `json:"member_files"`
}

// RollupSkip is one path the walk did not read.
type RollupSkip struct {
	Path    string `json:"path"`
	Reason  string `json:"reason"`
	Subtree bool   `json:"subtree,omitempty"`
}

// RollupReport is the rollup of a tree.
type RollupReport struct {
	SchemaVersion int           `json:"schema_version"`
	ScriptEdges   bool          `json:"script_edges,omitempty"`
	Units         []RollupUnit  `json:"units"`
	Edges         []RollupEdge  `json:"edges"`
	WithinUnit    []RollupCount `json:"internal"`
	Unresolved    []RollupCount `json:"unresolved"`
	Skipped       []RollupSkip  `json:"skipped"`
	Dependents    *RollupDeps   `json:"dependents,omitempty"`
}

// RollupDeps is the -dependents answer. Complete is true only when every Go
// unit reads complete and no edge is unresolved, a condition wider than the
// exact reverse rule and sound: an incomplete unit anywhere may hide an edge
// into the closure, and an unresolved edge may be one. A unit with an
// unresolved edge reads incomplete (unresolved-edge), so IncompleteUnits, the
// count of units that stop the answer, counts it.
// External units and non-Go targets cannot be dependents in the Go graph.
// Python projects and unassigned Python files count their own incomplete units.
// Workspace declarations alone give an incomplete answer. With ScriptEdges,
// all possible script importers must be complete. Helm chart answers
// count only chart units and remain incomplete without load edges.
type RollupDeps struct {
	Of              string   `json:"of"`
	Units           []string `json:"units"`
	Complete        bool     `json:"complete"`
	IncompleteUnits int      `json:"incomplete_units,omitempty"`
	// Incomplete says why the kind of unit asked about cannot be decided.
	Incomplete []RollupCause `json:"incomplete,omitempty"`
}

// goHeader is what rule 6 needs from one Go file: its package clause and
// whether it carries a build line or a cgo import. Unread means the header
// could not be parsed, which rule 6 treats as a condition.
type goHeader struct {
	Package string
	Build   bool
	Cgo     bool
	Unread  bool
}

// rollupInventory is the listed tree: regular files, the module path each
// go.mod declares ("" when it has none, with the reason in NoModule), the Go
// file headers and every skipped path.
type rollupInventory struct {
	Files    []string
	Python   map[string]pythonProject
	Modules  map[string]string
	NoModule map[string]string
	Headers  map[string]goHeader
	Skipped  []RollupSkip
	// Manifests holds package.json and pnpm-workspace.yaml files outside
	// node_modules, by path.
	Manifests map[string]rollupManifest
}

// rollupTree is the partition (rules 1 to 8) before any edge is counted.
type rollupTree struct {
	scripts *RollupReport
	inv     rollupInventory
	units   map[string]*RollupUnit
	unitOf  map[string]string
	// keyDir is the first directory to derive each import path; dups lists
	// the causes for every later directory that derives it again.
	keyDir map[string]string
	dups   map[string][]RollupCause
}

// Rollup reads Go and Python files under repo, at most maxFiles, and rolls
// their dependency edges up to unit edges. The member packages of an npm,
// yarn or pnpm workspace at the root are units too, with declared edges and
// their dependency drift. Helm charts record location membership only.
func Rollup(ctx context.Context, repo *os.Root, reader *deps.Reader, maxFiles int) (RollupReport, error) {
	return rollup(ctx, repo, reader, maxFiles, false)
}

// RollupWithScriptEdges adds JavaScript and TypeScript dependency edges
// alongside the declarations in Rollup. Workspace scripts share their read
// with drift. Other scripts consume the remaining file budget last.
func RollupWithScriptEdges(ctx context.Context, repo *os.Root, reader *deps.Reader, maxFiles int) (RollupReport, error) {
	return rollup(ctx, repo, reader, maxFiles, true)
}

func rollup(ctx context.Context, repo *os.Root, reader *deps.Reader, maxFiles int, scriptEdges bool) (RollupReport, error) {
	fsys := checkoutFS{repo}
	inv, err := listRollupTree(ctx, repo, fsys)
	if err != nil {
		return RollupReport{}, err
	}
	var inputs []deps.Input
	for _, source := range []struct{ suffix, dialect string }{{".go", "go"}, {".py", "python"}} {
		for _, name := range inv.Files {
			if !strings.HasSuffix(name, source.suffix) {
				continue
			}
			if len(inputs) == maxFiles {
				inv.Skipped = append(inv.Skipped, RollupSkip{Path: name, Reason: rollupFileLimit})
				continue
			}
			inputs = append(inputs, deps.Input{Path: name, Dialect: source.dialect})
		}
	}
	var files []deps.FileDeps
	if len(inputs) != 0 {
		files, err = reader.ReadFiles(ctx, fsys, inputs)
		if errors.Is(err, deps.ErrInput) || ctx.Err() != nil {
			return RollupReport{}, errors.Join(errors.New("cannot read rollup dependencies"), err)
		}
		// An unreadable file is incomplete with a typed unknown; keep going.
	}
	tree := planRollup(inv)
	var report RollupReport
	if scriptEdges {
		report = scriptRollup(inv)
	} else {
		report = tree.roll(files)
	}
	drift := rollupDriftTree{inv: inv, members: map[string]string{}, names: map[string]string{},
		read: func(name string) ([]byte, error) { return readFile(repo, name, lang.DefaultMaxFileBytes) },
		isDir: func(name string) bool {
			info, err := repo.Stat(name)
			return err != nil || info.IsDir()
		}}
	drift.peers = rollupLockPeers(repo, inv)
	scripts, err := rollupDependencyDrift(ctx, drift, fsys, reader, maxFiles-len(inputs), &report)
	if err != nil {
		return RollupReport{}, err
	}
	if scriptEdges {
		tree.addScripts(&report)
		return tree.roll(append(files, scripts...)), nil
	}
	slices.SortFunc(report.Skipped, func(a, b RollupSkip) int { return cmpJoin(a.Path, a.Reason, b.Path, b.Reason) })
	return report, nil
}

// listRollupTree walks the root without following symlinks. Each skipped
// path is listed with its reason. Go headers and go.mod module paths are read
// with the per-file bound.
func listRollupTree(ctx context.Context, repo *os.Root, fsys fs.FS) (rollupInventory, error) {
	inv := rollupInventory{Python: map[string]pythonProject{}, Modules: map[string]string{}, NoModule: map[string]string{}, Headers: map[string]goHeader{}, Manifests: map[string]rollupManifest{}}
	visited := 0
	err := fs.WalkDir(fsys, ".", func(name string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		visited++
		if visited > maxWalk {
			inv.Skipped = append(inv.Skipped, RollupSkip{Path: ".", Reason: "entry-limit", Subtree: true})
			return fs.SkipAll
		}
		if err != nil {
			inv.Skipped = append(inv.Skipped, RollupSkip{Path: name, Reason: "unreadable", Subtree: entry == nil || entry.IsDir()})
			if entry != nil && entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if name == "." {
			return nil
		}
		if !validInventoryPath(name) {
			inv.Skipped = append(inv.Skipped, RollupSkip{Path: name, Reason: "invalid-path", Subtree: entry.IsDir()})
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		switch {
		case entry.IsDir():
			return nil
		case entry.Type()&fs.ModeSymlink != 0:
			inv.Skipped = append(inv.Skipped, RollupSkip{Path: name, Reason: "symlink"})
			return nil
		case !entry.Type().IsRegular():
			inv.Skipped = append(inv.Skipped, RollupSkip{Path: name, Reason: "not-regular"})
			return nil
		}
		inv.Files = append(inv.Files, name)
		switch {
		case (path.Base(name) == rollupNPMManifest || name == rollupPnpmFile) && !slices.Contains(strings.Split(name, "/"), "node_modules"):
			src, err := readFile(repo, name, lang.DefaultMaxFileBytes)
			inv.Manifests[name] = rollupManifest{Src: src, Unread: err != nil}
		case path.Base(name) == rollupPyManifest:
			inv.Python[path.Dir(name)] = readPythonProject(repo, name)
		case path.Base(name) == "go.mod":
			// A read error or the size limit is unreadable; a go.mod read
			// whole that declares no module path says exactly that.
			dir := path.Dir(name)
			src, err := readFile(repo, name, lang.DefaultMaxFileBytes)
			switch {
			case err != nil:
				inv.Modules[dir], inv.NoModule[dir] = "", rollupUnreadGoModule
			case modfile.ModulePath(src) == "":
				inv.Modules[dir], inv.NoModule[dir] = "", rollupNoModulePath
			default:
				inv.Modules[dir] = modfile.ModulePath(src)
			}
		case strings.HasSuffix(name, ".go"):
			src, err := readFile(repo, name, lang.DefaultMaxFileBytes)
			if err != nil {
				inv.Headers[name] = goHeader{Unread: true}
			} else {
				inv.Headers[name] = parseGoHeader(name, src)
			}
		}
		return nil
	})
	if err != nil && ctx.Err() != nil {
		return inv, ctx.Err()
	}
	slices.Sort(inv.Files)
	return inv, nil
}

func parseGoHeader(name string, src []byte) goHeader {
	f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.ImportsOnly|parser.ParseComments|parser.SkipObjectResolution)
	if err != nil || f.Name == nil {
		return goHeader{Unread: true}
	}
	h := goHeader{Package: f.Name.Name}
	for _, group := range f.Comments {
		for _, c := range group.List {
			if constraint.IsGoBuild(c.Text) || constraint.IsPlusBuild(c.Text) {
				h.Build = true
			}
		}
	}
	for _, spec := range f.Imports {
		if raw, _ := strconv.Unquote(spec.Path.Value); raw == "C" {
			h.Cgo = true
		}
	}
	return h
}

// rollupTargets are go/build's filename GOOS and GOARCH suffixes, historical
// ones included.
var rollupTargets = strings.Fields("aix android darwin dragonfly freebsd hurd illumos ios js linux nacl netbsd openbsd plan9 solaris wasip1 windows zos " +
	"386 amd64 amd64p32 arm armbe arm64 arm64be loong64 mips mipsle mips64 mips64le mips64p32 mips64p32le ppc ppc64 ppc64le riscv riscv64 s390 s390x sparc sparc64 wasm")

func rollupTargetName(name string) bool {
	stem, _, _ := strings.Cut(path.Base(name), ".")
	stem = strings.TrimSuffix(stem, "_test")
	i := strings.LastIndexByte(stem, '_')
	return i >= 0 && slices.Contains(rollupTargets, stem[i+1:])
}

// rollupExcluded applies rule 2's exclusions, the Go tool's own for ./...
func rollupExcluded(name string) string {
	dir := path.Dir(name)
	if dir != "." {
		for part := range strings.SplitSeq(dir, "/") {
			if part == "testdata" || part == "vendor" || strings.HasPrefix(part, ".") || strings.HasPrefix(part, "_") {
				return rollupExcludedDir
			}
		}
	}
	if base := path.Base(name); strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_") {
		return rollupExcludedName
	}
	return ""
}

// moduleOf returns the directory of the nearest go.mod at or above dir.
func (inv rollupInventory) moduleOf(dir string) (string, bool) {
	for {
		if _, ok := inv.Modules[dir]; ok {
			return dir, true
		}
		if dir == "." {
			return "", false
		}
		dir = path.Dir(dir)
	}
}

func rollupImportPath(module, moduleDir, dir string) string {
	if dir == moduleDir {
		return module
	}
	rel := dir
	if moduleDir != "." {
		rel = strings.TrimPrefix(dir, moduleDir+"/")
	}
	return module + "/" + rel
}

// goUnitOf places a .go path in its partition unit (rules 1 to 5). The second
// result is the go-module id, empty for a file unit.
func (inv rollupInventory) goUnitOf(name string) (RollupUnit, string) {
	if reason := rollupExcluded(name); reason != "" {
		return RollupUnit{ID: rollupFile + ":" + name, Kind: rollupFile, Key: name, Reason: reason}, ""
	}
	// The Go tool lists a file in package documentation as ignored.
	if inv.Headers[name].Package == "documentation" {
		return RollupUnit{ID: rollupFile + ":" + name, Kind: rollupFile, Key: name, Reason: rollupDocumentation}, ""
	}
	dir := path.Dir(name)
	modDir, ok := inv.moduleOf(dir)
	if !ok {
		return RollupUnit{ID: rollupFile + ":" + name, Kind: rollupFile, Key: name, Reason: rollupNoGoModule}, ""
	}
	module := inv.Modules[modDir]
	if module == "" {
		reason := inv.NoModule[modDir]
		if reason == "" {
			reason = rollupUnreadGoModule
		}
		return RollupUnit{ID: rollupFile + ":" + name, Kind: rollupFile, Key: name, Reason: reason}, ""
	}
	key := rollupImportPath(module, modDir, dir)
	modID := rollupGoModule + ":" + module
	if strings.HasSuffix(name, "_test.go") {
		return RollupUnit{ID: rollupGoTest + ":" + key + "[test]", Kind: rollupGoTest, Key: key + "[test]", Dir: dir, Module: modID}, modID
	}
	return RollupUnit{ID: rollupGoPackage + ":" + key, Kind: rollupGoPackage, Key: key, Dir: dir, Module: modID}, modID
}

func planRollup(inv rollupInventory) *rollupTree {
	t := &rollupTree{inv: inv, units: map[string]*RollupUnit{}, unitOf: map[string]string{}, keyDir: map[string]string{}, dups: map[string][]RollupCause{}}
	dirs := make([]string, 0, len(inv.Modules))
	for dir := range inv.Modules {
		dirs = append(dirs, dir)
	}
	slices.Sort(dirs)
	for _, dir := range dirs {
		module := inv.Modules[dir]
		if module == "" {
			continue
		}
		id := rollupGoModule + ":" + module
		if t.units[id] == nil {
			t.units[id] = &RollupUnit{ID: id, Kind: rollupGoModule, Key: module, Dir: dir}
		} else {
			// Two go.mod files name one module (R3): ids come from paths, so
			// the identity cannot be decided.
			t.cause(id, RollupCause{Code: rollupDuplicateModule, Path: path.Join(dir, "go.mod")})
		}
	}
	for _, name := range inv.Files {
		if !strings.HasSuffix(name, ".go") {
			continue
		}
		u := t.add(name)
		u.Members = append(u.Members, name)
		t.unitOf[name] = u.ID
	}
	t.ruleSix()
	t.ruleEight()
	t.pythonProjects()
	return t
}

func (t *rollupTree) add(name string) *RollupUnit {
	return t.place(t.inv.goUnitOf(name))
}

// place records u under its id, or returns the unit already there. Two
// directories that derive one import path share an id (R3): the import path
// is then recorded as duplicated, naming the later directory, and the module
// holding the later directory lists the shared unit too.
func (t *rollupTree) place(u RollupUnit, modID string) *RollupUnit {
	got := t.units[u.ID]
	if got == nil {
		got = &u
		t.units[u.ID] = got
		if modID != "" {
			m := t.units[modID]
			m.Packages = append(m.Packages, u.ID)
		}
	} else if modID != "" && got.Dir != u.Dir {
		if m := t.units[modID]; !slices.Contains(m.Packages, u.ID) {
			m.Packages = append(m.Packages, u.ID)
		}
	}
	if u.Dir == "" {
		return got
	}
	key := strings.TrimSuffix(u.Key, "[test]")
	if first, ok := t.keyDir[key]; !ok {
		t.keyDir[key] = u.Dir
	} else if first != u.Dir {
		c := RollupCause{Code: rollupDuplicateImport, Path: u.Dir}
		if !slices.Contains(t.dups[key], c) {
			t.dups[key] = append(t.dups[key], c)
		}
	}
	return got
}

func (t *rollupTree) cause(id string, c RollupCause) {
	if u := t.units[id]; u != nil && !slices.Contains(u.Incomplete, c) {
		u.Incomplete = append(u.Incomplete, c)
	}
}

// ruleSix marks a go-package and its go-test incomplete when their directory
// holds a constrained file, a target suffix, a cgo import or a second package
// clause. Members stay members.
func (t *rollupTree) ruleSix() {
	type dirState struct {
		causes   []RollupCause
		pkg      map[string]bool
		testPkgs map[string]bool
	}
	dirs := map[string]*dirState{}
	for _, name := range t.inv.Files {
		u := t.units[t.unitOf[name]]
		if u == nil || (u.Kind != rollupGoPackage && u.Kind != rollupGoTest) {
			continue
		}
		d := dirs[u.Dir]
		if d == nil {
			d = &dirState{pkg: map[string]bool{}, testPkgs: map[string]bool{}}
			dirs[u.Dir] = d
		}
		h := t.inv.Headers[name]
		switch {
		case h.Unread:
			d.causes = append(d.causes, RollupCause{Code: rollupHeaderUnread, Path: name})
			continue
		case h.Build:
			d.causes = append(d.causes, RollupCause{Code: rollupBuildConstraint, Path: name})
		}
		if rollupTargetName(name) {
			d.causes = append(d.causes, RollupCause{Code: rollupTargetSuffix, Path: name})
		}
		if h.Cgo {
			d.causes = append(d.causes, RollupCause{Code: rollupCgoImport, Path: name})
		}
		if u.Kind == rollupGoPackage {
			d.pkg[h.Package] = true
		} else {
			d.testPkgs[h.Package] = true
		}
	}
	for dir, d := range dirs {
		if len(d.pkg) > 1 {
			d.causes = append(d.causes, RollupCause{Code: rollupPackageClause, Path: dir})
		} else {
			// A test file may name the package or its external test package.
			names := map[string]bool{}
			for name := range d.pkg {
				names[name] = true
			}
			for name := range d.testPkgs {
				names[strings.TrimSuffix(name, "_test")] = true
			}
			if len(names) > 1 {
				d.causes = append(d.causes, RollupCause{Code: rollupPackageClause, Path: dir})
			}
		}
		for _, u := range t.units {
			if (u.Kind == rollupGoPackage || u.Kind == rollupGoTest) && u.Dir == dir {
				for _, c := range d.causes {
					t.cause(u.ID, c)
				}
			}
		}
	}
}

func rollupUnder(name, dir string) bool {
	return dir == "." || name == dir || strings.HasPrefix(name, dir+"/")
}

// ruleEight marks a unit incomplete when a skipped path would have been its
// member, or when a skipped go.mod or go.work sits in its module's subtree.
func (t *rollupTree) ruleEight() {
	for _, skip := range t.inv.Skipped {
		base := path.Base(skip.Path)
		if !skip.Subtree && strings.HasSuffix(skip.Path, ".go") {
			u := t.add(skip.Path)
			t.cause(u.ID, RollupCause{Code: rollupSkippedMember, Path: skip.Path})
		}
		for _, u := range t.units {
			switch {
			case skip.Subtree && u.Kind != rollupExternal && u.Dir != "" && rollupUnder(u.Dir, skip.Path):
				t.cause(u.ID, RollupCause{Code: rollupSkippedMember, Path: skip.Path})
			case skip.Subtree && u.Kind == rollupFile && rollupUnder(u.Key, skip.Path):
				t.cause(u.ID, RollupCause{Code: rollupSkippedMember, Path: skip.Path})
			case !skip.Subtree && (base == "go.mod" || base == "go.work") && u.Module != "":
				if m := t.units[u.Module]; m != nil && rollupUnder(path.Dir(skip.Path), m.Dir) {
					t.cause(u.ID, RollupCause{Code: rollupSkippedManifest, Path: skip.Path})
				}
			}
		}
		if !skip.Subtree && (base == "go.mod" || base == "go.work") {
			for _, u := range t.units {
				if u.Kind == rollupGoModule && rollupUnder(path.Dir(skip.Path), u.Dir) {
					t.cause(u.ID, RollupCause{Code: rollupSkippedManifest, Path: skip.Path})
				}
			}
		}
		// A skipped subtree above a module root may hide its packages.
		if skip.Subtree {
			for _, u := range t.units {
				if u.Kind == rollupGoModule && (rollupUnder(u.Dir, skip.Path) || rollupUnder(skip.Path, u.Dir)) {
					t.cause(u.ID, RollupCause{Code: rollupSkippedMember, Path: skip.Path})
				}
			}
		}
	}
}

// target maps one file edge to its unit (rule 7). ok is false for an edge
// the rollup cannot place.
func (t *rollupTree) target(e deps.Edge, script bool) (string, bool) {
	switch e.Resolution {
	case deps.ResolvedDirectory:
		if script {
			return "", false
		}
		dir := e.To
		if rollupExcluded(path.Join(dir, "x.go")) != "" {
			return "", false
		}
		modDir, ok := t.inv.moduleOf(dir)
		if !ok || t.inv.Modules[modDir] == "" {
			return "", false
		}
		key := rollupImportPath(t.inv.Modules[modDir], modDir, dir)
		modID := rollupGoModule + ":" + t.inv.Modules[modDir]
		u := t.place(RollupUnit{ID: rollupGoPackage + ":" + key, Kind: rollupGoPackage, Key: key, Dir: dir, Module: modID}, modID)
		return u.ID, true
	case deps.ResolvedFile:
		if script {
			return t.scriptFileTarget(e), true
		}
		if id, ok := t.unitOf[e.To]; ok {
			// Go embeds a file, never the source project that owns it.
			if e.Kind == deps.KindEmbed && (t.units[id].Kind == rollupPythonProject || t.units[id].Kind == rollupNPMPackage) {
				target := rollupFile + ":" + e.To
				if t.units[target] == nil {
					t.units[target] = &RollupUnit{ID: target, Kind: rollupFile, Key: e.To, Reason: rollupNotGoSource}
				}
				return target, true
			}
			return id, true
		}
		if strings.HasSuffix(e.To, ".go") {
			return t.add(e.To).ID, true
		}
		id := rollupFile + ":" + e.To
		if t.units[id] == nil {
			t.units[id] = &RollupUnit{ID: id, Kind: rollupFile, Key: e.To, Reason: rollupNotGoSource, Members: []string{e.To}}
		}
		return id, true
	case deps.ResolvedExternal, deps.ResolvedRuntime:
		id := rollupExternal + ":" + e.To
		u := t.units[id]
		if u == nil {
			u = &RollupUnit{ID: id, Kind: rollupExternal, Key: e.To, Resolution: string(e.Resolution)}
			t.units[id] = u
		}
		// A pin is the version as written, never a resolved one (rule 12).
		if e.Version != "" && !slices.Contains(u.Pins, e.Version) {
			u.Pins = append(u.Pins, e.Version)
		}
		return id, true
	}
	return "", false
}

type rollupKey struct{ from, to, kind string }

// roll counts file edges per (from unit, to unit, kind) and decides each
// unit's completeness (rules 9 and 10).
func (t *rollupTree) roll(files []deps.FileDeps) RollupReport {
	read := map[string]deps.FileDeps{}
	edges := map[rollupKey]int{}
	members := map[rollupKey]map[string]bool{}
	count := func(k rollupKey, file string) {
		edges[k]++
		if members[k] == nil {
			members[k] = map[string]bool{}
		}
		members[k][file] = true
	}
	for _, f := range files {
		read[f.Path] = f
		from, ok := t.unitOf[f.Path]
		if !ok {
			from = t.add(f.Path).ID
		}
		script := t.scripts != nil && isScriptUnit(*t.units[from])
		for _, e := range f.Edges {
			to, ok := t.target(e, script)
			switch {
			case !ok:
				// A dependency of from is unknown, so from cannot be complete.
				count(rollupKey{from, "", string(e.Kind)}, f.Path)
				t.cause(from, RollupCause{Code: rollupUnresolvedEdge, Path: e.To})
			case to == from:
				count(rollupKey{from, from, string(e.Kind)}, f.Path)
			default:
				count(rollupKey{from, to, string(e.Kind)}, f.Path)
			}
		}
	}
	report := RollupReport{SchemaVersion: 1, Units: []RollupUnit{}, Edges: []RollupEdge{}, WithinUnit: []RollupCount{}, Unresolved: []RollupCount{}, Skipped: slices.Clone(t.inv.Skipped)}
	if report.Skipped == nil {
		report.Skipped = []RollupSkip{}
	}
	for k, n := range edges {
		switch k.to {
		case "":
			report.Unresolved = append(report.Unresolved, RollupCount{Unit: k.from, Kind: k.kind, FileEdges: n, Files: len(members[k])})
		case k.from:
			report.WithinUnit = append(report.WithinUnit, RollupCount{Unit: k.from, Kind: k.kind, FileEdges: n, Files: len(members[k])})
		default:
			report.Edges = append(report.Edges, RollupEdge{From: k.from, To: k.to, Kind: k.kind, FileEdges: n, Files: len(members[k])})
		}
	}
	// Each directory deriving a shared import path marks the package and the
	// test unit of that path.
	for key, causes := range t.dups {
		for _, c := range causes {
			t.cause(rollupGoPackage+":"+key, c)
			t.cause(rollupGoTest+":"+key+"[test]", c)
		}
	}
	for _, u := range t.units {
		if u.Kind == rollupGoModule {
			continue
		}
		if len(u.Members) == 0 {
			t.cause(u.ID, RollupCause{Code: rollupNoMembers})
		}
		// Each member occurs once. Avoid scanning the growing cause list
		// for every unread path in a large, budget-limited project.
		for _, m := range u.Members {
			f, ok := read[m]
			switch {
			case !ok:
				u.Incomplete = append(u.Incomplete, RollupCause{Code: rollupNotRead, Path: m})
			case !f.Complete:
				u.Incomplete = append(u.Incomplete, RollupCause{Code: rollupMemberIncomplete, Path: m})
			}
		}
	}
	for _, u := range t.units {
		if u.Kind == rollupGoModule {
			// A module whose directory rule 2 excludes holds no unit here,
			// though the Go tool lists its packages from inside it; one with
			// no package or test unit has nothing to be complete about.
			if rollupExcluded(path.Join(u.Dir, "x.go")) == rollupExcludedDir {
				t.cause(u.ID, RollupCause{Code: rollupExcludedDir, Path: u.Dir})
			}
			if len(u.Packages) == 0 {
				t.cause(u.ID, RollupCause{Code: rollupNoMembers})
			}
			for _, id := range u.Packages {
				if p := t.units[id]; len(p.Incomplete) != 0 {
					t.cause(u.ID, RollupCause{Code: rollupMemberIncomplete, Path: id})
				}
			}
		}
	}
	for _, u := range t.units {
		r := *u
		r.Members = slices.Clone(r.Members)
		if r.Members == nil {
			r.Members = []string{}
		}
		slices.Sort(r.Members)
		r.Packages = slices.Clone(r.Packages)
		slices.Sort(r.Packages)
		slices.Sort(r.Pins)
		r.Incomplete = slices.Clone(r.Incomplete)
		slices.SortFunc(r.Incomplete, func(a, b RollupCause) int {
			return cmpJoin(a.Code, a.Path, b.Code, b.Path)
		})
		if r.Incomplete == nil {
			r.Incomplete = []RollupCause{}
		}
		r.Complete = len(r.Incomplete) == 0
		report.Units = append(report.Units, r)
	}
	if t.scripts != nil {
		report.ScriptEdges = true
		report.Edges = append(report.Edges, t.scripts.Edges...)
		report.Skipped = append(report.Skipped[:0], t.scripts.Skipped...)
	} else {
		units, declared, skipped := rollupNPMUnits(t.inv)
		report.Units = append(report.Units, units...)
		report.Edges = append(report.Edges, declared...)
		report.Skipped = append(report.Skipped, skipped...)
		rollupScriptMembers(t.inv, &report)
	}
	report.Units = append(report.Units, rollupCharts(t.inv)...)
	slices.SortFunc(report.Units, func(a, b RollupUnit) int { return strings.Compare(a.ID, b.ID) })
	slices.SortFunc(report.Edges, func(a, b RollupEdge) int {
		if n := cmpJoin(a.From, a.To, b.From, b.To); n != 0 {
			return n
		}
		return strings.Compare(a.Kind, b.Kind)
	})
	sortCounts := func(c []RollupCount) {
		slices.SortFunc(c, func(a, b RollupCount) int { return cmpJoin(a.Unit, a.Kind, b.Unit, b.Kind) })
	}
	sortCounts(report.WithinUnit)
	sortCounts(report.Unresolved)
	slices.SortFunc(report.Skipped, func(a, b RollupSkip) int { return cmpJoin(a.Path, a.Reason, b.Path, b.Reason) })
	return report
}

func cmpJoin(a1, a2, b1, b2 string) int {
	if n := strings.Compare(a1, b1); n != 0 {
		return n
	}
	return strings.Compare(a2, b2)
}

// RollupDependents is the unit closure: every unit that reaches id through
// unit edges, by pkg/depgraph's walk. A directory is never expanded into its
// files (rule 11), and no unit depends on a go-test unit, so a test edge never
// enters a production closure (rule 3). A module stands for the units it
// lists, which are not their own dependents. An id the report does not list
// reads incomplete.
func RollupDependents(report RollupReport, id string) *RollupDeps {
	units := make([]depgraph.Unit, 0, len(report.Units))
	index := map[string]int{}
	for _, u := range report.Units {
		index[u.ID] = len(units)
		units = append(units, depgraph.Unit{Ecosystem: "unit", Name: u.ID})
	}
	seeds, listed := []string{id}, false
	for _, u := range report.Units {
		if u.ID == id {
			listed = true
			seeds = append(seeds, u.Packages...)
		}
	}
	for _, e := range report.Edges {
		u := &units[index[e.From]]
		if !slices.Contains(u.Deps, e.To) {
			u.Deps = append(u.Deps, e.To)
		}
	}
	out := &RollupDeps{Of: id, Units: depgraph.Dependents(units, seeds)}
	if out.Units == nil {
		out.Units = []string{}
	}
	if strings.HasPrefix(id, rollupHelmChart+":") {
		out.Incomplete = []RollupCause{{Code: rollupChartLoadsUnread}}
		for _, u := range report.Units {
			if u.Kind == rollupHelmChart && !u.Complete {
				out.IncompleteUnits++
			}
		}
		return out
	}
	npm := strings.HasPrefix(id, rollupNPMPackage+":")
	python := strings.HasPrefix(id, rollupPythonProject+":")
	var target RollupUnit
	if listed {
		target = report.Units[index[id]]
		npm = npm || isScriptUnit(target)
		python = python || isPythonUnit(target)
		if report.ScriptEdges && isScriptTarget(target) {
			npm = true
		}
	}
	includeGo := !npm && !python
	if report.ScriptEdges {
		// Go may embed a script or its config. A missing read can hide
		// the only consumer from either graph, even with no known edge.
		includeGo = includeGo || npm && target.Kind == rollupFile
		for _, dep := range out.Units {
			u := report.Units[index[dep]]
			if isScriptUnit(u) {
				npm = true
				includeGo = includeGo || u.Kind == rollupFile
			} else if !isPythonUnit(u) {
				includeGo = true
			}
		}
	}
	for _, u := range report.Units {
		if u.Complete || u.Kind == rollupExternal || u.Kind == rollupHelmChart {
			continue
		}
		var relevant bool
		switch {
		case isScriptUnit(u):
			relevant = npm
		case isPythonUnit(u):
			relevant = python
		case u.Reason != rollupNotScriptSource && u.Reason != rollupNotGoSource:
			relevant = includeGo
		}
		if relevant {
			out.IncompleteUnits++
		}
	}
	out.Complete = listed && out.IncompleteUnits == 0
	if python {
		// A missing importer can sit outside any known project. File-limit
		// skips already have a listed unit with a not-read cause.
		for _, skip := range report.Skipped {
			if skip.Reason != rollupFileLimit && (skip.Subtree || strings.HasSuffix(skip.Path, ".py")) {
				out.Complete = false
				out.Incomplete = append(out.Incomplete, RollupCause{Code: rollupSkippedMember, Path: skip.Path})
			}
		}
	}
	if npm && report.ScriptEdges {
		scriptReverseGaps(out, target, report.Skipped)
	} else if npm {
		out.Complete, out.Incomplete = false, []RollupCause{{Code: rollupImportsUnread}}
	}
	return out
}
