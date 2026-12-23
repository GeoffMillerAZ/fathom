package main

import (
	"context"
	"errors"
	"io"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
)

const pathsUsage = `usage:
  fathom-lang paths [-root DIR] [-kinds deps,links,order] [-deps-kinds LIST] [-trust-unmeasured ID] [-max-memory SIZE]
                    A B

Print the shortest path from A to B (each PATH or PATH#KEY, or the node id f:PATH or s:ADDRESS of a file the graph read; a "%" or "#" in a symbol node id is written %25 or %23, a key shared in one file needs ~DISAMBIGUATOR, and a spelling that names two nodes is refused, exit 2) through the tree's
dependency graph: among the shortest, the one whose node IDs sort first, and
between parallel arcs the smallest (kind, line). "found" says a path exists. "complete" says nothing
the reader could not see can change the answer. Found: a stopper on the target or
on a node nearer the start than the path's length keeps the answer incomplete,
since a hidden arc there could give a shorter path. Not found: a stopper on any
node reachable from the start keeps the answer incomplete, since a hidden arc
could give a path. "tree_complete" is true when no stopper's "class" is may,
so no hidden arc can change the answer for a tree node. A directory import ends at its
unexpanded directory node: a search that reaches one reads incomplete
(directory-dependency). -deps-kinds sets the
deps edge kinds followed (default import, embed, build-input; see closure);
"deps_kinds" in the answer names them.
When complete_kinds covers every followed dependency kind, the file's
unknowns add no stoppers. The followed arcs have the scope described by closure.
`

type pathsReport struct {
	SchemaVersion int                  `json:"schema_version"`
	From          string               `json:"from"`
	To            string               `json:"to"`
	Kinds         []string             `json:"kinds"`
	DepsKinds     []string             `json:"deps_kinds"`
	Found         bool                 `json:"found"`
	Complete      bool                 `json:"complete"`
	TreeComplete  bool                 `json:"tree_complete"`
	Arcs          []compose.ArcOut     `json:"arcs"`
	Stoppers      []compose.StopperOut `json:"stoppers"`
	Trusted       []string             `json:"trusted"`
	FilesRead     int                  `json:"files_read"`
	Skipped       []linkSkip           `json:"skipped"`
}

func cmdPaths(ctx context.Context, args []string, out io.Writer) error {
	flags, common := newGraphFlags("paths")
	if help, err := parseGraphFlags(flags, args, pathsUsage, out); help || err != nil {
		return err
	}
	if flags.NArg() != 2 {
		return usageError{errors.New("paths takes exactly two PATH arguments: A B")}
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
	from, err := b.Seed(flags.Arg(0))
	if err != nil {
		return inputUsage(err)
	}
	to, err := b.Seed(flags.Arg(1))
	if err != nil {
		return inputUsage(err)
	}
	p, err := depgraph.ShortestPath(b.Digraph(), from, to, nil)
	if err != nil {
		return err
	}
	report := pathsReport{
		SchemaVersion: schemaVersion, From: from, To: to, Kinds: run.kinds.Names(), DepsKinds: run.kinds.FollowedDepsKinds(), Found: p.Found, Complete: p.Complete, TreeComplete: b.TreeComplete(p.Stoppers),
		Arcs: b.ArcsOut(p.Arcs), Stoppers: b.StoppersOut(p.Stoppers), Trusted: b.Trusted(),
		FilesRead: tree.FilesRead, Skipped: tree.Skipped,
	}
	if report.Trusted == nil {
		report.Trusted = []string{}
	}
	if err := writeJSON(out, report); err != nil {
		return err
	}
	return graphExit(b, tree.Skipped, from, to)
}
