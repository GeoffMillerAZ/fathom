package main

import (
	"context"
	"errors"
	"io"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
)

const stoppersUsage = `usage:
  fathom-lang stoppers [-root DIR] [-reverse] [-kinds deps,links,order] [-deps-kinds LIST]
                       [-trust-unmeasured ID] [-max-memory SIZE] PATH[#KEY]...

Rank the unread or partly read files that keep the closures of the PATHs from
being complete. Each PATH is one verdict: the answer "complete" of closure with
the same flags. "blocks" counts the verdicts a file is a stopper of. "unblocks"
counts the verdicts only that file blocks: clearing its stops completes these
when the read adds no arc and no stop. A symbol counts under its file. "codes"
and "reasons" list distinct stop codes and nonempty explanations. "class" is
"may" if any counted stop may hide an arc to a tree node, "cannot" otherwise.
Rows are sorted by unblocks, blocks and id. -reverse ranks
what blocks the reverse closures. Exit 1 means the tree read was incomplete or a
PATH was never read.
`

type stoppersReport struct {
	SchemaVersion int      `json:"schema_version"`
	Targets       []string `json:"targets"`
	Reverse       bool     `json:"reverse"`
	Kinds         []string `json:"kinds"`
	DepsKinds     []string `json:"deps_kinds"`
	compose.StopperRank
	Trusted   []string   `json:"trusted"`
	FilesRead int        `json:"files_read"`
	Skipped   []linkSkip `json:"skipped"`
}

var _ = registerVerb(verbRecord{
	Name: "stoppers",
	Usage: `  fathom-lang stoppers [-root DIR] [-reverse] [-kinds deps,links,order] [-deps-kinds LIST]
                       [-trust-unmeasured ID] [-max-memory SIZE] PATH[#KEY]...`,
	Run:         cmdStoppers,
	Schemas:     []string{"stoppers"},
	Provisional: true,
})

func cmdStoppers(ctx context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags, common := newGraphFlags("stoppers")
	reverse := flags.Bool("reverse", false, "rank what blocks the reverse closures")
	if help, err := parseGraphFlags(flags, args, stoppersUsage, out); help || err != nil {
		return err
	}
	ctx, cacheErr := common.bounds(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	if flags.NArg() == 0 {
		return usageError{errors.New("stoppers needs at least one PATH")}
	}
	run, err := common.run()
	if err != nil {
		return err
	}
	run.expandGoPackages = goPackageClosure(run.kinds, *reverse)
	loaded, err := loadGraph(ctx, run)
	if err != nil {
		return err
	}
	b, tree := loaded.build, loaded.tree
	targets, err := graphSeeds(b, flags.Args())
	if err != nil {
		return err
	}
	rank, err := compose.RankStoppers(b, targets, depgraph.WalkOptions{Reverse: *reverse})
	if err != nil {
		return err
	}
	report := stoppersReport{
		SchemaVersion: schemaVersion, Targets: targets, Reverse: *reverse, Kinds: run.kinds.Names(), DepsKinds: run.kinds.FollowedDepsKinds(),
		StopperRank: rank, Trusted: b.Trusted(), FilesRead: tree.FilesRead, Skipped: tree.Skipped,
	}
	if report.Trusted == nil {
		report.Trusted = []string{}
	}
	if err := writeDocument(out, "stoppers", report); err != nil {
		return err
	}
	return graphExit(ctx, b, tree.Skipped, targets...)
}
