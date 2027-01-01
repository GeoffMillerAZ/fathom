package main

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps/boundaries"
)

// evaluateReachableRules reads the whole tree, because a chain may pass
// through files no rule governs. It returns the deny_reachable results.
func evaluateReachableRules(ctx context.Context, rules boundaries.Rules, root, trust string, paths []string, errw io.Writer) ([]boundaries.Result, error) {
	loaded, err := loadGraph(ctx, graphRun{
		root: root, trust: trust, maxMemory: defaultMaxMemory, expandGoPackages: true,
		kinds: compose.Kinds{Deps: true, DepsKinds: []string{string(deps.KindImport)}},
	})
	if err != nil {
		return nil, err
	}
	tree := boundaries.ImportTree{Files: boundaryEvidence(loaded.tree.Deps), Members: loaded.tree.GoPackageMembers}
	read := make(map[string]bool, len(tree.Files))
	for _, file := range tree.Files {
		read[file.Path] = true
	}
	// A record with no evidence marks a file unread. An empty path says part
	// of the tree was never listed.
	for _, name := range loaded.tree.Inventory {
		if !read[name] {
			tree.Files = append(tree.Files, deps.FileDeps{Path: name})
		}
	}
	limits := make(map[string]bool)
	for _, skip := range loaded.tree.Skipped {
		limits[skip.Reason] = true
		switch {
		case skip.Reason == "vcs-metadata":
		case skip.Subtree:
			tree.Files = append(tree.Files, deps.FileDeps{})
		default:
			tree.Files = append(tree.Files, deps.FileDeps{Path: skip.Path})
		}
	}
	// Report each limit once, even when the inventory was cut short
	// before it named a single governed file.
	for _, bound := range treeBounds {
		if limits[bound.reason] {
			if _, err := fmt.Fprintf(errw, "boundaries: incomplete import graph (%s)\n", bound.reason); err != nil {
				return nil, err
			}
		}
	}
	if len(paths) != 0 {
		tree.Starts = paths
	}
	return boundaries.EvaluateReachable(rules, tree), nil
}

// chainText writes each step of a chain as FILE:LINE -> TARGET.
func chainText(chain boundaries.Chain) string {
	steps := make([]string, len(chain.Steps))
	for i, step := range chain.Steps {
		steps[i] = fmt.Sprintf("%s:%d -> %s", step.From, step.Line, step.To)
	}
	return strings.Join(steps, ", ")
}
