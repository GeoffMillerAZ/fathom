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
	Unread    []string
	FilesRead int
	Skipped   []view.TreeSkip
}

// AffectedGoPackages answers what changing Go files reaches, over the written
// imports that ReverseGoPackages reads. Provisional. Each changed entry is the
// path of a .go file that the go command builds. A path that is not in the tree
// is taken as deleted and seeds its folder.
//
// Core is the Go files of the reached folders, and only the test files of a
// folder whose tests alone are reached. A stop written in a Go file widens to
// its folder and what reaches it, or to the tests of its folder when the file
// is a test. Any other stop widens to every folder. Only Entries, Files and
// Bytes of limits apply, and a zero Files is no file limit.
func AffectedGoPackages(ctx context.Context, repo *os.Root, changed []string, roles []view.FileRole, limits Limits) (AffectedGo, error) {
	changed = slices.Compact(slices.Sorted(slices.Values(changed)))
	for _, p := range changed {
		if !validTreePath(p) || !strings.HasSuffix(p, ".go") || goIgnoredName(p) {
			return AffectedGo{}, InputError{fmt.Errorf("%q: want the path of a .go file that the go command builds", p)}
		}
	}
	paths, skipped := Inventory(ctx, repo.FS(), limits.Entries)
	out := AffectedGo{GoPackages: []AffectedGoPackage{}, NotInTree: []string{}, Skipped: skipped}

	lib, tests := map[string]bool{}, map[string]bool{}
	gone, unread := []string{}, map[string]bool{}
	for _, p := range changed {
		out.Changed = append(out.Changed, "f:"+p)
		dir := path.Dir(p)
		if strings.HasSuffix(p, "_test.go") {
			tests[dir] = true
		} else {
			lib[dir] = true
		}
		if _, found := slices.BinarySearch(paths, p); found {
			continue
		}
		if _, err := repo.Lstat(filepath.FromSlash(p)); errors.Is(err, fs.ErrNotExist) {
			out.NotInTree = append(out.NotInTree, p)
			gone = append(gone, dir)
		} else {
			unread[p] = true
		}
	}

	t, err := readGoTree(ctx, repo, paths, skipped, len(lib) > 0, gone, limits)
	if err != nil {
		return AffectedGo{}, err
	}
	out.FilesRead, out.Skipped = t.filesRead, t.skipped
	core := t.query(lib, tests)

	// A stop widens the seeds, and an import that another build setup could
	// give a widened folder is then a stop too.
	wide, every := core, false
	for grew := true; grew; {
		grew = false
		for _, s := range wide.stops {
			switch s.Code {
			case goStopParse, goStopFile, goStopReplace, goStopWorkspace, goStopVendor, goStopRelative:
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
			wide = t.query(lib, tests)
		}
	}
	stops := wide.stops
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
