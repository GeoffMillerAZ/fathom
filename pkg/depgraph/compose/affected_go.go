package compose

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// AffectedGoPackage is one package folder of the superset. Depth counts written
// imports from the changed folders. It is null when the folder is listed only
// because of a stop. TestOnly says only the tests of the folder are reached.
type AffectedGoPackage struct {
	Path       string `json:"path"`
	ImportPath string `json:"import_path"`
	Depth      *int   `json:"depth"`
	TestOnly   bool   `json:"test_only"`
}

// AffectedGo is the Affected answer for Go files, read from written imports.
// Provisional.
type AffectedGo struct {
	Affected
	GoPackages []AffectedGoPackage
	// NotInTree are the changed paths that are not in the tree.
	NotInTree []string
	// Unread are the changed paths that are in the tree and were not read.
	Unread []string
	// GoConfig is the one build the answer covers, empty for every build.
	GoConfig string
	// OutsideBuild are the changed paths that reach nothing in that build. It is
	// nil without a GoConfig.
	OutsideBuild []string
	FilesRead    int
	Skipped      []view.TreeSkip
	// TestInputs is nil when none were given.
	TestInputs *TestInputsUsed
}

// AffectedGoBuild answers what changing files reaches, over the written
// imports that ReverseGoPackages reads and the go:embed patterns. Provisional.
// Each changed entry is the path of a .go file that the go command builds, or
// of a file that a pattern matches. A path that is not in the tree is taken as
// deleted. A .go file seeds its folder, and a matched file seeds the folder of
// the file that embeds it, only its tests when that is a test file.
//
// Core is the Go files of the reached folders, only the test files of a folder
// whose tests alone are reached, and each matched file that is not a .go file.
// A stop written in a Go file widens to its folder and what reaches it, or to
// the tests of its folder when the file is a test. Any other stop widens to
// every folder. goConfig names the one build whose files are read, such as
// linux/amd64/cgo0, and every build when it is empty. Only Entries, Files and
// Bytes of limits apply, and a zero Files is no file limit.
func AffectedGoBuild(ctx context.Context, repo *os.Root, goConfig string, changed []string, roles []view.FileRole, limits Limits) (AffectedGo, error) {
	build, err := newGoBuild(ctx, goConfig)
	if err != nil {
		return AffectedGo{}, err
	}
	paths, skipped := Inventory(ctx, repo.FS(), limits.Entries)
	return affectedGoAnswer(ctx, repo, paths, skipped, build, changed, roles, nil, limits,
		func(propagates bool, gone []string) (*goTree, error) {
			return readGoTree(ctx, repo, paths, skipped, propagates, gone, build, limits)
		})
}

// GoReading is one reading of a tree that many changed sets are asked of.
// Provisional.
type GoReading struct {
	repo    *os.Root
	paths   []string
	skipped []view.TreeSkip
	build   *goBuild
	tree    *goTree
	limits  Limits
}

// ReadGoReading reads the tree once, as AffectedGoBuild does. Provisional.
func ReadGoReading(ctx context.Context, repo *os.Root, goConfig string, limits Limits) (*GoReading, error) {
	build, err := newGoBuild(ctx, goConfig)
	if err != nil {
		return nil, err
	}
	r := &GoReading{repo: repo, build: build, limits: limits}
	r.paths, r.skipped = Inventory(ctx, repo.FS(), limits.Entries)
	r.tree, err = readGoTree(ctx, repo, r.paths, r.skipped, true, nil, build, limits)
	return r, err
}

// Affected answers as AffectedGoBuild does. A folder that only a deleted file
// named is not known to the reading, so an import of it by another build setup
// is not seen. Provisional.
func (r *GoReading) Affected(ctx context.Context, changed []string, roles []view.FileRole) (AffectedGo, error) {
	return affectedGoAnswer(ctx, r.repo, r.paths, r.skipped, r.build, changed, roles, nil, r.limits,
		func(propagates bool, _ []string) (*goTree, error) {
			t := *r.tree
			if !propagates && len(r.paths) > 0 {
				t.stops, t.propagates = []GoPackageStop{}, false
			}
			return &t, nil
		})
}

func affectedGoAnswer(ctx context.Context, repo *os.Root, paths []string, skipped []view.TreeSkip, build *goBuild,
	changed []string, roles []view.FileRole, inputs *TestInputs, limits Limits, read func(bool, []string) (*goTree, error),
) (AffectedGo, error) {
	changed = slices.Compact(slices.Sorted(slices.Values(changed)))
	refused := func(p string) error {
		return InputError{fmt.Errorf("%q: want the path of a .go file that the go command builds, or of a file that go:embed matches", p)}
	}
	for _, p := range changed {
		if !validTreePath(p) {
			return AffectedGo{}, refused(p)
		}
	}
	embed, err := goEmbedSeeds(ctx, repo, changed, build, limits.Bytes)
	if err != nil {
		return AffectedGo{}, err
	}
	out := AffectedGo{GoPackages: []AffectedGoPackage{}, NotInTree: []string{}, Skipped: skipped}
	if build != nil {
		out.GoConfig, out.OutsideBuild = string(build.config), []string{}
	}

	lib, tests := maps.Clone(embed.lib), maps.Clone(embed.tests)
	gone, unread := []string{}, map[string]bool{}
	var embedded []string // matched files of the build that are not Go files
	for _, p := range changed {
		isGo := strings.HasSuffix(p, ".go") && !goIgnoredName(p)
		// A scan that ran out of time cannot refuse a path.
		if !isGo && !embed.matched[p] && inputs == nil && ctx.Err() == nil {
			return AffectedGo{}, refused(p)
		}
		out.Changed = append(out.Changed, "f:"+p)
		// An embedded file is not read, so it can be in a folder that is not.
		_, found := slices.BinarySearch(paths, p)
		deleted := false
		if !found {
			if _, err := repo.Lstat(filepath.FromSlash(p)); errors.Is(err, fs.ErrNotExist) {
				out.NotInTree = append(out.NotInTree, p)
				deleted = true
			} else if isGo {
				unread[p] = true
			}
			if info, err := repo.Lstat(filepath.FromSlash(p)); inputs != nil && err == nil && info.IsDir() {
				return AffectedGo{}, InputError{fmt.Errorf("%q is not a file", p)}
			}
		}
		inBuild := false
		if isGo {
			// The content of a deleted file is gone, so only its name can
			// leave it out. A file that cannot be read stays in.
			src, readErr := []byte("package p\n"), error(nil)
			if !deleted {
				src, readErr = goReadFile(repo, p, limits.Bytes)
			}
			inBuild = true
			if readErr == nil {
				inBuild, _ = build.has(p, src)
			}
		}
		if inBuild {
			dir := path.Dir(p)
			if strings.HasSuffix(p, "_test.go") {
				tests[dir] = true
			} else {
				lib[dir] = true
			}
			if deleted {
				gone = append(gone, dir)
			}
		}
		if build != nil && !inBuild && !embed.built[p] {
			out.OutsideBuild = append(out.OutsideBuild, p)
		}
		// With test inputs every changed file is listed, embedded or not.
		if !isGo && (embed.built[p] || inputs != nil) && !deleted {
			embedded = append(embedded, p)
		}
	}

	t, err := read(len(lib) > 0 || inputs != nil, gone)
	if err != nil {
		return AffectedGo{}, err
	}
	out.FilesRead, out.Skipped = t.filesRead, t.skipped
	// The time can end after the last file the tree read asked for.
	timedOut := func(s view.TreeSkip) bool { return s.Reason == treeContextReason(ctx) }
	if ctx.Err() != nil && !slices.ContainsFunc(out.Skipped, timedOut) {
		out.Skipped = append(slices.Clone(out.Skipped), view.TreeSkip{Path: ".", Reason: treeContextReason(ctx), Subtree: true})
	}
	var ran testInputHits
	if inputs != nil {
		if ran, err = withTestInputs(repo, *inputs, t, paths, changed, limits.Bytes); err != nil {
			return AffectedGo{}, err
		}
		out.TestInputs = &ran.used
		for _, dir := range ran.hit {
			tests[dir] = true
		}
	}
	query := func() goQuery {
		q := t.query(lib, tests)
		q.stops = append(q.stops, embed.stops...)
		return q
	}
	core := query()

	// A stop widens the seeds, and an import that another build setup could
	// give a widened folder is then a stop too.
	wide, every := core, false
	for grew := true; grew; {
		grew = false
		for _, s := range wide.stops {
			switch s.Code {
			case goStopParse, goStopFile, goStopReplace, goStopWorkspace, goStopVendor, goStopRelative, goStopEmbed, goStopBuild:
				if strings.HasSuffix(s.Path, ".go") {
					set := lib
					if strings.HasSuffix(s.Path, "_test.go") {
						set = tests
					}
					if dir := path.Dir(s.Path); !set[dir] {
						set[dir], grew = true, true
					}
					continue
				}
			}
			every = true
		}
		if grew {
			wide = query()
		}
	}
	// A folder whose tests may read a changed file widens to its tests alone.
	for _, s := range ran.stop {
		tests[s.Path] = true
	}
	if len(ran.stop) > 0 {
		wide = query()
	}
	stops := append(wide.stops, ran.stop...)
	for _, p := range changed {
		if inputs != nil && buildFile(p) {
			stops = append(stops, newTestStop(stopBuildFile, p))
			every = true
		}
	}
	for p := range unread {
		stops = append(stops, newGoStop(goStopSeed, p, 0, ""))
		every = true
	}
	// A changed file that is in the tree can still fail to open.
	for _, s := range stops {
		if s.Code == goStopFile && slices.Contains(changed, s.Path) {
			unread[s.Path] = true
		}
	}
	out.Unread = slices.Sorted(maps.Keys(unread))
	out.Stoppers = goStoppers(sortGoStops(stops))

	byPath := make(map[string]view.FileRole, len(roles))
	for _, r := range roles {
		byPath[r.Path] = r
	}
	out.Core, out.Widened = []AffectedFile{}, []AffectedFile{}
	listed := map[string]bool{} // folder to whether only its tests are reached
	list := func(dir string, testOnly bool) {
		if only, ok := listed[dir]; !ok || only {
			listed[dir] = testOnly
		}
	}
	for dir := range core.testDepth {
		list(dir, true)
	}
	for dir := range wide.testDepth {
		list(dir, true)
	}
	for dir := range core.depth {
		list(dir, false)
	}
	for dir := range wide.depth {
		list(dir, false)
	}
	reached := func(q goQuery, dir string, test bool) bool {
		_, whole := q.depth[dir]
		_, tested := q.testDepth[dir]
		return whole || test && tested
	}
	for _, p := range paths {
		if !strings.HasSuffix(p, ".go") || goIgnoredName(p) {
			continue
		}
		dir, test := path.Dir(p), strings.HasSuffix(p, "_test.go")
		if every {
			list(dir, false)
		}
		inCore := reached(core, dir, test)
		if !inCore && !every && !reached(wide, dir, test) {
			continue
		}
		if build != nil {
			// A file that cannot be read stays in.
			if src, err := goReadFile(repo, p, limits.Bytes); err == nil {
				if in, _ := build.has(p, src); !in {
					continue
				}
			}
		}
		role, ok := byPath[p]
		file := AffectedFile{Path: p, Role: role.Role, RoleUnknown: role.Unknown}
		if !ok {
			file.RoleUnknown = "the file was not classified"
		}
		if inCore {
			out.Core = append(out.Core, file)
		} else {
			out.Widened = append(out.Widened, file)
		}
	}
	for _, p := range embedded {
		role, ok := byPath[p]
		file := AffectedFile{Path: p, Role: role.Role, RoleUnknown: role.Unknown}
		if !ok {
			file.RoleUnknown = "the file was not classified"
		}
		out.Core = append(out.Core, file)
	}
	slices.SortFunc(out.Core, func(a, b AffectedFile) int { return cmp.Compare(a.Path, b.Path) })
	for _, dir := range slices.Sorted(maps.Keys(listed)) {
		node := AffectedGoPackage{Path: dir, ImportPath: t.g.importPath(dir), TestOnly: listed[dir]}
		d, whole := core.depth[dir]
		if td, tested := core.testDepth[dir]; tested && (!whole || td < d) {
			d, whole = td, true
		}
		if whole {
			node.Depth = &d
		}
		out.GoPackages = append(out.GoPackages, node)
	}

	// Only written imports were followed, and no other arc source was read.
	out.UnvouchedKinds = []string{}
	out.UnfollowedKinds = slices.DeleteFunc(slices.Sorted(slices.Values(depsKindNames)), func(k string) bool { return k == "import" })
	feeders := Kinds{Links: true, Order: true, BuildContext: true, ImageName: true}
	out.UnreadFeeders = slices.SortedFunc(slices.Values(feeders.Names()), cmp.Compare[string])
	return out, nil
}

// goStoppers gives each stopped path one stopper. The stops are sorted.
func goStoppers(stops []GoPackageStop) []StopperOut {
	out := []StopperOut{}
	for _, s := range stops {
		id := "f:" + s.Path
		if len(out) == 0 || out[len(out)-1].ID != id {
			out = append(out, StopperOut{ID: id, Class: classMay})
		}
		last := &out[len(out)-1]
		stop := StopOut{Code: s.Code, Line: s.Line, Reason: s.Reason, Inward: true}
		if !slices.Contains(last.Stops, stop) {
			last.Stops = append(last.Stops, stop)
		}
	}
	return out
}
