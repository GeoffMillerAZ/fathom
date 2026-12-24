package main

import (
	"context"
	"errors"
	"io"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const affectedUsage = `usage:
  fathom-lang affected [-root DIR] [-kinds deps,links,order] [-deps-kinds LIST]
                       [-trust-unmeasured ID] [-max-memory SIZE] PATH...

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

Read the tree after the change. A PATH that is not in it, such as a deleted
file, is a stopper, the superset is then every file, and the exit code is 1. For
a deleted file, also run the verb on the tree before the change. With -kinds
deps, arcs go through a proven Go package to its files.
`

type affectedReport struct {
	SchemaVersion int      `json:"schema_version"`
	Kinds         []string `json:"kinds"`
	DepsKinds     []string `json:"deps_kinds"`
	compose.Affected
	Trusted   []string   `json:"trusted"`
	FilesRead int        `json:"files_read"`
	Skipped   []linkSkip `json:"skipped"`
}

var _ = registerVerb(verbRecord{
	Name: "affected",
	Usage: `  fathom-lang affected [-root DIR] [-kinds deps,links,order] [-deps-kinds LIST]
                       [-trust-unmeasured ID] [-max-memory SIZE] PATH...`,
	Run:         cmdAffected,
	Schemas:     []string{"affected"},
	Provisional: true,
})

func cmdAffected(ctx context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags, common := newGraphFlags("affected")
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
	limits := treeLimits(ctx)
	roles := view.ClassifyFiles(ctx, repo.FS(), view.TreeOptions{
		MaxEntries: limits.entries, MaxFiles: limits.files, MaxBytes: limits.bytes,
		MaxFileBytes: limits.fileBytes, Timeout: limits.timeout(),
	})
	b, tree := loaded.build, loaded.tree
	answer, err := compose.ComputeAffected(b, flags.Args(), roles.Files)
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
