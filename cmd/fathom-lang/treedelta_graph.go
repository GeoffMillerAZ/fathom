package main

import (
	"context"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// diffTreeGraphs compares the dependency graphs of the two roots.
func diffTreeGraphs(ctx context.Context, oldPath, newPath string, delta view.DeltaResult) (*change.Graph, error) {
	graphs, unknown, err := loadTreeGraphs(ctx, oldPath, newPath, delta)
	if err != nil {
		return nil, err
	}
	if unknown != "" {
		return &change.Graph{Unknown: unknown}, nil
	}
	out, err := compose.DiffGraphs(graphs[0], graphs[1])
	if err != nil {
		return nil, err
	}
	return &change.Graph{GraphDelta: &out}, nil
}

// loadTreeGraphs builds the graph closure walks by default for each root. When
// a root was not read it gives the reason in place of the graphs.
func loadTreeGraphs(ctx context.Context, oldPath, newPath string, delta view.DeltaResult) (graphs [2]*compose.Graph, unknown string, err error) {
	memory, err := parseSize(defaultMaxMemory)
	if err != nil {
		return graphs, "", err
	}
	reader, err := deps.New()
	if err != nil {
		return graphs, "", err
	}
	load := func(path string) (*compose.Graph, string, error) {
		root, refused := openDeltaRoot(path)
		if refused != "" {
			return nil, refused, nil
		}
		defer root.Close()
		ctx, cancel := context.WithTimeout(ctx, treeLimits(ctx).timeout())
		defer cancel()
		kinds := compose.Kinds{Deps: true}
		tree, graph, err := compose.Load(ctx, root, compose.LoadOptions{ReadOptions: graphReadOptions(root, kinds, treeLimits(ctx), memory, reader)})
		if err != nil {
			return nil, "", inputUsage(err)
		}
		for _, skip := range tree.Skipped {
			if skip.Path == "." {
				return nil, skip.Reason, nil
			}
		}
		return graph, "", nil
	}
	for i, side := range [2]struct{ path, refused string }{{oldPath, delta.Old.Refused}, {newPath, delta.New.Refused}} {
		if side.refused == "" {
			if graphs[i], side.refused, err = load(side.path); err != nil {
				return graphs, "", err
			}
		}
		if side.refused != "" {
			return [2]*compose.Graph{}, side.refused, nil
		}
	}
	return graphs, "", nil
}
