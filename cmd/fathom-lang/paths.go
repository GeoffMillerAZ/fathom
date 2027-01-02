package main

import (
	"context"
	"errors"
	"io"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const pathsUsage = `usage:
  fathom-lang paths [-root DIR] [-kinds deps,links,order] [-deps-kinds LIST] [-trust-unmeasured ID] [-max-memory SIZE]
                    A B

Each endpoint is PATH, PATH#KEY, or a graph node id: f:PATH, s:ADDRESS, d:DIR/
or x:TARGET. A file or symbol id needs a read file. An external id must exist
in the graph. In a symbol address write "%" as %25 and "#" as %23. A key
shared in one file needs ~DISAMBIGUATOR. Ambiguous inputs exit 2.
Print the shortest path from A to B through the tree's dependency graph:
among the shortest, the one whose node IDs sort first, and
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

"reach" (provisional) answers whether A reaches B. "yes" has the shortest
"witness" in the arcs read. "no" needs every file with no known path to B to be
vouched for each followed kind (see "coverage" in deps). "unknown" lists the
other files in its own "stoppers". Only import is ever vouched, so "no" needs
-deps-kinds import. A file no reader reads, such as a README, keeps the answer
unknown. With -kinds deps, "reach" goes through a proven Go package to its files
("package-member" arcs). The fields above do not, so "found" can be false where
the answer is yes. A or B can be a Go package, written d:DIR/. A file does not
reach its own package unless an import leads back to it.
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
	Reach         compose.ReachWitness `json:"reach"`
	Trusted       []string             `json:"trusted"`
	FilesRead     int                  `json:"files_read"`
	Skipped       []linkSkip           `json:"skipped"`
}

func cmdPaths(ctx context.Context, args []string, out io.Writer) error {
	flags, common := newGraphFlags("paths")
	if help, err := parseGraphFlags(flags, args, pathsUsage, out); help || err != nil {
		return err
	}
	ctx, cacheErr := common.bounds(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	if flags.NArg() != 2 {
		return usageError{errors.New("paths takes exactly two PATH arguments: A B")}
	}
	run, err := common.run()
	if err != nil {
		return err
	}
	run.expandGoPackages = run.kinds.Deps && !run.kinds.Links && !run.kinds.Order && slices.Contains(run.kinds.FollowedDepsKinds(), "import")
	run.goPackages = compose.PackageTargets(flags.Args())
	loaded, err := loadGraph(ctx, run)
	if err != nil {
		return err
	}
	b, tree := loaded.build, loaded.tree
	expanded := b
	if run.expandGoPackages {
		// Only reach goes through packages. The matrix serves links and order.
		tree.GoPackageMembers = nil
		b = compose.BuildGraph(tree, run.kinds, lang.CapabilityMatrix{})
	}
	from, err := b.SeedTarget(flags.Arg(0))
	if err != nil {
		return inputUsage(err)
	}
	to, err := b.SeedTarget(flags.Arg(1))
	if err != nil {
		return inputUsage(err)
	}
	p, err := depgraph.ShortestPath(b.Digraph(), from, to, nil)
	if err != nil {
		return err
	}
	reach, err := compose.FindReachWitness(expanded, from, to)
	if err != nil {
		return err
	}
	report := pathsReport{
		SchemaVersion: schemaVersion, From: from, To: to, Kinds: run.kinds.Names(), DepsKinds: run.kinds.FollowedDepsKinds(), Found: p.Found, Complete: p.Complete, TreeComplete: b.TreeComplete(p.Stoppers),
		Arcs: b.ArcsOut(p.Arcs), Stoppers: b.StoppersOut(p.Stoppers), Reach: reach, Trusted: b.Trusted(),
		FilesRead: tree.FilesRead, Skipped: tree.Skipped,
	}
	if report.Trusted == nil {
		report.Trusted = []string{}
	}
	if err := writeDocument(out, "paths", report); err != nil {
		return err
	}
	return graphExit(ctx, b, tree.Skipped, from, to)
}
