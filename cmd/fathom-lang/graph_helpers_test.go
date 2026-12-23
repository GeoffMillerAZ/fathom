package main

import (
	"context"
	"os"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// readGraphTree reads a tree as the graph verbs do, without their deadline.
func readGraphTree(ctx context.Context, repo *os.Root, kinds compose.Kinds, limits linkLimits, memory uint64, reader *deps.Reader) (compose.Tree, error) {
	return compose.ReadTree(ctx, repo, graphReadOptions(repo, kinds, limits, memory, reader))
}

func nodeByID(g depgraph.Digraph, id string) (depgraph.Node, bool) {
	for _, n := range g.Nodes {
		if n.ID == id {
			return n, true
		}
	}
	return depgraph.Node{}, false
}
