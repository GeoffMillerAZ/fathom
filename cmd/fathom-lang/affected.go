package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const affectedUsage = `usage:
  fathom-lang affected [-root DIR] [-kinds deps,links,order] [-deps-kinds LIST]
                       [-go-config GOOS/GOARCH/cgo0|cgo1] [-trust-unmeasured ID]
                       [-max-memory SIZE] PATH...

Print the files that a change to the PATHs may reach. "core" is the PATHs and
what reaches them through files read whole: no file on the way has a stop that
may hide an arc. "widened" is every other file that reaches a PATH or a stopper.
The superset is core and widened together. "stoppers" names each file or
directory that may hide an arc to a changed file, with its stop codes. A symbol
counts under its file. An unknown code counts as one that may hide an arc. An
image-name arc rests on an equal name, so it widens and never enters the core.

Each file has its "role" (see roles), test for a test file. A generated,
vendored or fixture file has that role even when it is a test. An empty role has
its reason in "role_unknown".

The superset covers the followed arcs. "unvouched_kinds" names the followed
kinds for which a file outside the superset has no vouched coverage record, so
an arc of that kind could be missing with no stopper. Only import is ever
vouched. "unfollowed_kinds" names the deps kinds that were not followed and by
which a file outside the superset names a superset file or a directory above
one, such as config-ref for go.mod. Add them with -deps-kinds (default import,
embed, build-input). It names every deps kind when -kinds has no deps.
"unread_feeders" names the arc sources that -kinds did not select. No arc of
theirs was read, so the answer says nothing about them.

When every PATH is a .go file the go command builds (no name starts with _ or .,
no testdata folder) or a file that a go:embed pattern matches, and neither -kinds
nor -deps-kinds is given, written Go imports and embed patterns answer. A
matched file seeds the folder of the file that embeds it, only its tests when
that is a test file. "core" is then the Go files of the reached folders, only the
test files of a folder whose tests alone are reached, and the matched files.
"go_packages" lists each folder of core and widened, with its "depth" (null when
only a stop lists it) and "test_only". A stop in a Go file widens to its folder
and what reaches it, or to the tests of its folder for a test file. Any other
stop widens to every folder. A deleted .go file seeds its folder, and a deleted
file still matches its pattern. Both are listed in "not_in_tree".

The Go answer covers every build. -go-config limits it to the files of one build
and the answer names it in "go_config". "outside_build" lists the PATHs that
reach nothing in that build. -go-config is refused when the PATHs do not get the
Go answer.

Read the tree after the change. For other PATHs, one that is not in it, such as
a deleted file, is a stopper, the superset is then every file, and the exit code
is 1. For a deleted file, also run the verb on the tree before the change. With
-kinds deps, arcs go through a proven Go package to its files.
`

type affectedReport struct {
	SchemaVersion int      `json:"schema_version"`
	Kinds         []string `json:"kinds"`
	DepsKinds     []string `json:"deps_kinds"`
	compose.Affected
	// The two Go lists are absent when the PATHs were not answered as Go files.
	GoPackages []compose.AffectedGoPackage `json:"go_packages,omitzero"`
	NotInTree  []string                    `json:"not_in_tree,omitzero"`
	// The two build fields are absent without -go-config.
	GoConfig     string     `json:"go_config,omitzero"`
	OutsideBuild []string   `json:"outside_build,omitzero"`
	Trusted      []string   `json:"trusted"`
	FilesRead    int        `json:"files_read"`
	Skipped      []linkSkip `json:"skipped"`
}

var _ = registerVerb(verbRecord{
	Name: "affected",
	Usage: `  fathom-lang affected [-root DIR] [-kinds deps,links,order] [-deps-kinds LIST]
                       [-go-config GOOS/GOARCH/cgo0|cgo1] [-trust-unmeasured ID]
                       [-max-memory SIZE] PATH...`,
	Run:         cmdAffected,
	Schemas:     []string{"affected"},
	Provisional: true,
})

func cmdAffected(ctx context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags, common := newGraphFlags("affected")
	goConfig := flags.String("go-config", "", "Go build configuration: GOOS/GOARCH/cgo0 or cgo1")
	if help, err := parseGraphFlags(flags, args, affectedUsage, out); help || err != nil {
		return err
	}
	ctx = common.bounds(ctx)
	if flags.NArg() == 0 {
		return usageError{errors.New("affected needs at least one PATH")}
	}
	run, err := common.run()
	if err != nil {
		return err
	}
	named, err := common.roots.named()
	if err != nil {
		return usageError{err}
	}
	if named == nil && affectedGoPaths(ctx, flags, run.root) {
		return affectedGo(ctx, run.root, *goConfig, flags.Args(), out)
	}
	if *goConfig != "" {
		return usageError{errors.New("-go-config needs PATHs that Go imports and embed patterns answer, one root and no -kinds or -deps-kinds")}
	}
	run.expandGoPackages = run.kinds.Deps && !run.kinds.Links && !run.kinds.Order && slices.Contains(run.kinds.FollowedDepsKinds(), "import")
	loaded, err := loadGraph(ctx, run)
	if err != nil {
		return err
	}
	repo, err := openTreeRoot(run.root)
	if err != nil {
		return err
	}
	defer repo.Close()
	roles := affectedRoles(ctx, repo)
	b, tree := loaded.build, loaded.tree
	answer, err := compose.ComputeAffected(b, flags.Args(), roles)
	if err != nil {
		return inputUsage(err)
	}
	report := affectedReport{
		SchemaVersion: schemaVersion, Kinds: run.kinds.Names(), DepsKinds: run.kinds.FollowedDepsKinds(),
		Affected: answer, Trusted: b.Trusted(), FilesRead: tree.FilesRead, Skipped: tree.Skipped,
	}
	if report.Trusted == nil {
		report.Trusted = []string{}
	}
	if err := writeJSON(out, report); err != nil {
		return err
	}
	return graphExit(ctx, b, tree.Skipped, answer.Changed...)
}

func affectedRoles(ctx context.Context, repo *os.Root) []view.FileRole {
	limits := treeLimits(ctx)
	return view.ClassifyFiles(ctx, repo.FS(), view.TreeOptions{
		MaxEntries: limits.entries, MaxFiles: limits.files, MaxBytes: limits.bytes,
		MaxFileBytes: limits.fileBytes, Timeout: limits.timeout(),
	}).Files
}

// affectedGoPaths says written imports and embed patterns answer the PATHs:
// each is a Go file the go command builds or a file a go:embed pattern matches,
// and no flag asks for other arcs. A testdata file can be read at run time, so
// by its name alone it is neither.
func affectedGoPaths(ctx context.Context, flags *flag.FlagSet, root string) bool {
	chosen := false
	flags.Visit(func(f *flag.Flag) { chosen = chosen || f.Name == "kinds" || f.Name == "deps-kinds" })
	if chosen {
		return false
	}
	var others []string
	for _, p := range flags.Args() {
		// A colon or a hash can make the PATH a node id.
		if !fs.ValidPath(p) || strings.ContainsAny(p, ":#") {
			return false
		}
		if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(p))); err == nil && info.IsDir() {
			return false
		}
		built := strings.HasSuffix(p, ".go")
		for _, name := range strings.Split(p, "/") {
			built = built && name != "testdata" && !strings.HasPrefix(name, "_") && !strings.HasPrefix(name, ".")
		}
		if !built {
			others = append(others, p)
		}
	}
	if len(others) == 0 {
		return true
	}
	repo, err := os.OpenRoot(root)
	if err != nil {
		return false
	}
	defer repo.Close()
	ctx, cancel := context.WithTimeout(ctx, treeLimits(ctx).timeout())
	defer cancel()
	// What cannot be matched keeps the graph answer, which reports its own gaps.
	matched, err := compose.GoEmbeddedPaths(ctx, repo, others, compose.Limits{Bytes: treeLimits(ctx).bytes})
	return err == nil && !slices.ContainsFunc(others, func(p string) bool { return !slices.Contains(matched, p) })
}

func affectedGo(ctx context.Context, root, goConfig string, paths []string, out io.Writer) error {
	repo, err := os.OpenRoot(root)
	if err != nil {
		return errors.New("cannot open the graph root")
	}
	defer repo.Close()
	ctx, cancel := context.WithTimeout(ctx, treeLimits(ctx).timeout())
	defer cancel()
	limits := treeLimits(ctx)
	answer, err := compose.AffectedGoBuild(ctx, repo, goConfig, paths, affectedRoles(ctx, repo), compose.Limits{Entries: limits.entries, Files: limits.files, Bytes: limits.bytes})
	if err != nil {
		return inputUsage(err)
	}
	if err := writeJSON(out, affectedReport{
		SchemaVersion: schemaVersion, Kinds: []string{"deps"}, DepsKinds: []string{"import"},
		Affected: answer.Affected, GoPackages: answer.GoPackages, NotInTree: answer.NotInTree,
		GoConfig: answer.GoConfig, OutsideBuild: answer.OutsideBuild,
		Trusted: []string{}, FilesRead: answer.FilesRead, Skipped: answer.Skipped,
	}); err != nil {
		return err
	}
	if len(answer.Unread) > 0 {
		return fmt.Errorf("%s was not read; see skipped paths%s", answer.Unread[0], stoppedBy(ctx, answer.Skipped))
	}
	return treeReadExit(ctx, answer.Skipped, "graph tree read incomplete; see skipped paths")
}
