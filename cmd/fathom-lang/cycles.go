package main

import (
	"context"
	"errors"
	"io"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
)

const cyclesUsage = `usage:
  fathom-lang cycles [-root DIR] [-kinds deps,links,order] [-deps-kinds LIST] [-trust-unmeasured ID] [-max-memory SIZE]

Find every cycle in the tree's dependency graph: each strongly connected set of
more than one node, and each node that depends on itself. "complete" is false
when a node the reader could not fully see might hide an arc that closes a cycle
(order-unmodelled does not count; outside-tree does). "tree_complete" is true
when every stopper is classed cannot (the class: see closure). A directory import ends at its
unexpanded directory node, which may hide arcs, so every run in a tree where an
edge names a directory reads incomplete (directory-dependency). -deps-kinds sets the deps edge kinds
followed (default import, embed, build-input; see closure); "deps_kinds" in the
answer names them.
When complete_kinds covers every followed dependency kind, the file's
unknowns add no stoppers. The followed arcs have the scope described by closure.
`

type cycleOut struct {
	Nodes []string         `json:"nodes"`
	Arcs  []compose.ArcOut `json:"arcs"`
}

type cyclesReport struct {
	SchemaVersion int                  `json:"schema_version"`
	Kinds         []string             `json:"kinds"`
	DepsKinds     []string             `json:"deps_kinds"`
	Components    []cycleOut           `json:"components"`
	Complete      bool                 `json:"complete"`
	TreeComplete  bool                 `json:"tree_complete"`
	Stoppers      []compose.StopperOut `json:"stoppers"`
	Trusted       []string             `json:"trusted"`
	FilesRead     int                  `json:"files_read"`
	Skipped       []linkSkip           `json:"skipped"`
}

func cmdCycles(ctx context.Context, args []string, out io.Writer) error {
	flags, common := newGraphFlags("cycles")
	if help, err := parseGraphFlags(flags, args, cyclesUsage, out); help || err != nil {
		return err
	}
	ctx, cacheErr := common.bounds(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	if flags.NArg() != 0 {
		return usageError{errors.New("cycles takes no PATH")}
	}
	run, err := common.run()
	if err != nil {
		return err
	}
	loaded, err := loadGraph(ctx, run)
	if err != nil {
		return err
	}
	b, tree := loaded.build, loaded.tree
	scc, err := depgraph.StronglyConnected(b.Digraph(), nil)
	if err != nil {
		return err
	}
	report := cyclesReport{
		SchemaVersion: schemaVersion, Kinds: run.kinds.Names(), DepsKinds: run.kinds.FollowedDepsKinds(), Components: make([]cycleOut, 0, len(scc.Components)),
		Complete: scc.Complete, TreeComplete: b.TreeComplete(scc.Stoppers), Stoppers: b.StoppersOut(scc.Stoppers), Trusted: b.Trusted(),
		FilesRead: tree.FilesRead, Skipped: tree.Skipped,
	}
	if report.Trusted == nil {
		report.Trusted = []string{}
	}
	for _, c := range scc.Components {
		report.Components = append(report.Components, cycleOut{Nodes: c.Nodes, Arcs: b.ArcsOut(c.Arcs)})
	}
	if err := writeDocument(out, "cycles", report); err != nil {
		return err
	}
	return graphExit(ctx, b, tree.Skipped)
}
