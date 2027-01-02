package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang"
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
		case "build-context":
			k.BuildContext = true
		case "image-name":
			k.ImageName = true
		default:
			return k, fmt.Errorf("-kinds %q: choose from deps, links, order, build-context, image-name", name)
		}
	}
	return k, nil
}

// goPackageClosure selects walks where a Go directory has explicit member
// arcs. Reverse traversal uses the same arcs and the graph's usual inward
// stops. Preserve the forward scope and leave mixed reverse walks alone.
func goPackageClosure(kinds compose.Kinds, reverse bool) bool {
	return kinds.Deps && !kinds.Links && !kinds.Order &&
		(!reverse || (!kinds.BuildContext && !kinds.ImageName)) &&
		(slices.Equal(kinds.DepsKinds, []string{"import"}) || slices.Equal(kinds.DepsKinds, []string{"embed", "import"}))
}

type graphRun struct {
	root, trust, maxMemory string
	kinds                  compose.Kinds
	expandGoPackages       bool
	goPackages             []string
	goConfig               *deps.GoBuildConfig
	anyBuild               bool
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
	if run.anyBuild {
		opts = append(opts, deps.WithAnyGoBuild())
	}
	reader, err := deps.New(opts...)
	if err != nil {
		return graphLoaded{}, usageError{err}
	}
	repo, err := os.OpenRoot(run.root)
	if err != nil {
		return graphLoaded{}, fmt.Errorf("opening graph root: %w", lang.PublicReadError(run.root, err))
	}
	defer repo.Close()
	ctx, cancel := context.WithTimeout(ctx, treeLimits(ctx).timeout())
	defer cancel()
	tree, build, err := compose.Load(ctx, repo, compose.LoadOptions{
		ReadOptions:      graphReadOptions(repo, run.kinds, treeLimits(ctx), memory, reader),
		ExpandGoPackages: run.expandGoPackages,
		GoPackages:       run.goPackages,
		GoConfig:         run.goConfig,
		AnyGoBuild:       run.anyBuild,
	})
	if err != nil {
		return graphLoaded{}, inputUsage(err)
	}
	return graphLoaded{tree: tree, build: build}, nil
}

// rootList is the -root flag. A verb that reads one tree takes the last value.
type rootList []string

func (r *rootList) String() string { return strings.Join(*r, ",") }

func (r *rootList) Set(v string) error { *r = append(*r, v); return nil }

func (r rootList) last() string {
	if len(r) == 0 {
		return "."
	}
	return r[len(r)-1]
}

type namedRoot struct{ name, dir string }

// named splits NAME=DIR values. It is nil when no value is one, so a plain
// directory reads as before.
func (r rootList) named() ([]namedRoot, error) {
	var out []namedRoot
	for _, v := range r {
		name, dir, ok := strings.Cut(v, "=")
		if !ok || !compose.ValidRootName(name) || dir == "" {
			continue
		}
		if slices.ContainsFunc(out, func(n namedRoot) bool { return n.name == name }) {
			return nil, fmt.Errorf("-root name %q is declared twice", name)
		}
		out = append(out, namedRoot{name, dir})
	}
	if out != nil && len(out) != len(r) {
		return nil, errors.New("-root: name every root as NAME=DIR, or give one directory")
	}
	return out, nil
}

// loadStitched reads each named root and stitches their graphs. Skipped paths
// are keyed NAME:PATH.
func loadStitched(ctx context.Context, run graphRun, named []namedRoot) (graphLoaded, error) {
	slices.SortFunc(named, func(a, b namedRoot) int { return strings.Compare(a.name, b.name) })
	var roots []compose.Root
	all := compose.Tree{Skipped: []view.TreeSkip{}}
	for _, n := range named {
		one := run
		one.root = n.dir
		loaded, err := loadGraph(ctx, one)
		if err != nil {
			return graphLoaded{}, fmt.Errorf("root %s: %w", n.name, err)
		}
		repo, err := os.OpenRoot(n.dir)
		if err != nil {
			return graphLoaded{}, fmt.Errorf("root %s: cannot open", n.name)
		}
		defer repo.Close()
		roots = append(roots, compose.Root{Name: n.name, FS: repo.FS(), Tree: loaded.tree, Graph: loaded.build})
		all.FilesRead += loaded.tree.FilesRead
		for _, s := range loaded.tree.Skipped {
			s.Path = n.name + ":" + s.Path
			all.Skipped = append(all.Skipped, s)
		}
	}
	build, err := compose.StitchRoots(roots)
	if err != nil {
		return graphLoaded{}, inputUsage(err)
	}
	return graphLoaded{tree: all, build: build}, nil
}

// graphExit is the exit decision of a graph verb after its JSON is written: 1
// when a non-benign skip left the tree incompletely read or a seed was never
// read.
func graphExit(ctx context.Context, b *compose.Graph, skipped []linkSkip, endpoints ...string) error {
	for _, id := range endpoints {
		if b.Unread(id) {
			return fmt.Errorf("%s was not read; see skipped paths%s", b.Node(id, 0).Path, stoppedBy(ctx, skipped))
		}
	}
	return treeReadExit(ctx, skipped, "graph tree read incomplete; see skipped paths")
}
