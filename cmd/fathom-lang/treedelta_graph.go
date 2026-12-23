package main

import (
	"context"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// graphSection is what changed in the dependency graphs of two trees. When a
// root was not read it has no rows, and Unknown gives the reason.
type graphSection struct {
	*compose.GraphDelta
	Unknown string `json:"unknown,omitempty"`
}

// diffTreeGraphs builds the graph closure walks by default for each root and
// compares the two.
func diffTreeGraphs(ctx context.Context, oldPath, newPath string, delta view.DeltaResult) (*graphSection, error) {
	memory, err := parseSize(defaultMaxMemory)
	if err != nil {
		return nil, err
	}
	reader, err := deps.New()
	if err != nil {
		return nil, err
	}
	load := func(path string) (*compose.Graph, string, error) {
		root, refused := openDeltaRoot(path)
		if refused != "" {
			return nil, refused, nil
		}
		defer root.Close()
		ctx, cancel := context.WithTimeout(ctx, linksDeadline)
		defer cancel()
		kinds := compose.Kinds{Deps: true}
		tree, graph, err := compose.Load(ctx, root, compose.LoadOptions{ReadOptions: graphReadOptions(root, kinds, defaultTreeLimits(), memory, reader)})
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
	var graphs [2]*compose.Graph
	for i, side := range [2]struct{ path, refused string }{{oldPath, delta.Old.Refused}, {newPath, delta.New.Refused}} {
		if side.refused == "" {
			if graphs[i], side.refused, err = load(side.path); err != nil {
				return nil, err
			}
		}
		if side.refused != "" {
			return &graphSection{Unknown: side.refused}, nil
		}
	}
	out, err := compose.DiffGraphs(graphs[0], graphs[1])
	if err != nil {
		return nil, err
	}
	return &graphSection{GraphDelta: &out}, nil
}
