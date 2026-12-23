package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// This file is the flag side of the graph verbs. The composition is
// pkg/depgraph/compose.

// parseDepsKinds reads the -deps-kinds list into a sorted, distinct set.
func parseDepsKinds(s string) ([]string, error) {
	var out []string
	for _, name := range strings.Split(s, ",") {
		name = strings.TrimSpace(name)
		if names := compose.DepsKindNames(); !slices.Contains(names, name) {
			return nil, fmt.Errorf("-deps-kinds %q: choose from %s", name, strings.Join(names, ", "))
		}
		out = append(out, name)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

func parseGraphKinds(s string) (compose.Kinds, error) {
	var k compose.Kinds
	for _, name := range strings.Split(s, ",") {
		switch name {
		case "deps":
			k.Deps = true
		case "links":
			k.Links = true
		case "order":
			k.Order = true
		default:
			return k, fmt.Errorf("-kinds %q: choose from deps, links, order", name)
		}
	}
	return k, nil
}

// goPackageClosure is the forward closure scope whose logical imports may
// expand to direct regular Go members. The default also follows build inputs.
func goPackageClosure(kinds compose.Kinds, reverse bool) bool {
	return !reverse && kinds.Deps && !kinds.Links && !kinds.Order &&
		(slices.Equal(kinds.DepsKinds, []string{"import"}) || slices.Equal(kinds.DepsKinds, []string{"embed", "import"}))
}

type graphRun struct {
	root, trust, maxMemory string
	kinds                  compose.Kinds
	expandGoPackages       bool
	goConfig               *deps.GoBuildConfig
}

type graphLoaded struct {
	tree  compose.Tree
	build *compose.Graph
}

func graphReadOptions(repo *os.Root, kinds compose.Kinds, limits linkLimits, memory uint64, reader *deps.Reader) compose.ReadOptions {
	return compose.ReadOptions{
		Kinds: kinds, Reader: reader,
		Limits: compose.Limits{Entries: limits.entries, Files: limits.files, Bytes: limits.bytes, FileBytes: limits.fileBytes},
		Sources: func(ctx context.Context, paths []string, skipped []view.TreeSkip) ([]view.FileResult, []view.TreeSkip, int) {
			return readTreeFilesFrom(ctx, repo, paths, skipped, limits, memory)
		},
	}
}

// inputUsage makes the library's refusal of an input a usage error.
func inputUsage(err error) error {
	var input compose.InputError
	if errors.As(err, &input) {
		return usageError{input.Err}
	}
	return err
}

func loadGraph(ctx context.Context, run graphRun) (graphLoaded, error) {
	memory, err := parseSize(run.maxMemory)
	if err != nil {
		return graphLoaded{}, usageError{err}
	}
	var opts []deps.Option
	if run.trust != "" {
		opts = append(opts, deps.TrustUnmeasured(run.trust))
	}
	reader, err := deps.New(opts...)
	if err != nil {
		return graphLoaded{}, usageError{err}
	}
	repo, err := os.OpenRoot(run.root)
	if err != nil {
		var pathErr *fs.PathError
		if errors.As(err, &pathErr) {
			err = pathErr.Err
		}
		return graphLoaded{}, fmt.Errorf("opening graph root: %w", err)
	}
	defer repo.Close()
	ctx, cancel := context.WithTimeout(ctx, linksDeadline)
	defer cancel()
	tree, build, err := compose.Load(ctx, repo, compose.LoadOptions{
		ReadOptions:      graphReadOptions(repo, run.kinds, defaultTreeLimits(), memory, reader),
		ExpandGoPackages: run.expandGoPackages,
		GoConfig:         run.goConfig,
	})
	if err != nil {
		return graphLoaded{}, inputUsage(err)
	}
	return graphLoaded{tree: tree, build: build}, nil
}

// graphExit is the exit decision of a graph verb after its JSON is written: 1
// when a non-benign skip left the tree incompletely read or a seed was never
// read.
func graphExit(b *compose.Graph, skipped []linkSkip, endpoints ...string) error {
	for _, id := range endpoints {
		if b.Unread(id) {
			return fmt.Errorf("%s was not read; see skipped paths", b.Node(id, 0).Path)
		}
	}
	return treeReadExit(skipped, "graph tree read incomplete; see skipped paths")
}
