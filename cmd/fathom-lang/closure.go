package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

const closureUsage = `usage:
  fathom-lang closure [-root DIR] [-reverse] [-depth N] [-kinds deps,links,order] [-deps-kinds LIST]
                      [-trust-unmeasured ID] [-format json|dot] [-rows] [-max-memory SIZE]
                      [-go-config GOOS/GOARCH/cgo0|cgo1] [-any-build] PATH[#KEY]...
  fathom-lang closure -root NAME=DIR [-root NAME=DIR]... [flags] NAME:PATH[#KEY]...
  fathom-lang closure -reverse -go-packages [-root DIR] FILE.go...

Walk the dependency graph of the tree from each PATH (or PATH#KEY, a symbol) and
print the reached set as JSON, or as Graphviz DOT with -format dot. The set is a
lower bound unless "complete" is true: every stopper lists a node whose arcs the
reader could not see. -reverse walks to what depends on the seeds, and then only
an inward stop counts (see class). -depth N stops at N arcs (0 is unbounded).
-rows (provisional) prints the JSON answer as JSON Lines instead: a header with
the walk's flags, then node, arc, stopper (one row per stop) and coverage rows
(schema closure-rows). The one coverage row covers the walk. A node with no node
row is shown unreached, over the followed kinds, only when its state is vouched.
A complete walk can still have partial coverage. The default walk includes
unmeasured build-input and embed readers. Use -deps-kinds import for a claim
limited to imports.
-rows leaves out provenance, files_read and skipped, and refuses -format dot.
-kinds picks the arc sources (default deps): deps, links, order, and the opt-in
experimental build-context and image-name. build-context adds arcs from a Compose
service or a Skaffold artifact to its Dockerfile, ignore file and local inputs.
image-name adds arcs from a consumer to the service or artifact that builds the
name. A Skaffold artifact is named by its position. An image-name arc is marked
"candidate", because an equal name does not prove which build made the image.
An unresolved source or name is a stopper. -deps-kinds picks the deps edge
kinds followed (import, embed, config-ref, build-input, include, exec; default
import, embed, build-input, the load arcs; config-ref, include and exec are
opt-in; refused without deps in -kinds). "deps_kinds" in the answer names them.
A closure claims the followed arcs from its seeds. Go package siblings are
reached for their membership through build-input. External and toolchain packages are terminal.
An external node lists "package_urls" from the followed edges that name it,
and "package_withheld", the reasons of the edges that carry no URL. Two pins
give two URLs. The id keeps the written target.
The claim excludes tree files reached through an external module that imports
back into the tree or through a local replace supplying an external module,
workspaces above the tree root or selected by GOWORK, and the standard library
when the tree is GOROOT.
Forward, "complete" is judged over the files those kinds reach. Reverse, any
tree file outside the set with an inward stop (an unknown that may name a tree
file, or outside-tree) still stops the answer. When complete_kinds covers
every followed dependency kind, the file's unknowns add no stoppers.
With -kinds deps and -deps-kinds import or import,embed, closure expands
proven Go package directories. Each package-member arc names a direct
non-test Go file. In one root, -reverse follows the same arcs back to
importers. A file reaches its package in one hop and the importer in two.
Incomplete reads elsewhere can still hide importers. Conditional and refused
directories carry directory-dependency unless the build mode settles them.
Every other walk leaves directory imports at the directory node. This scope assumes
build flags preserve the files and module graph, including no -overlay or
-modfile, and the toolchain uses recognized Go target names.
-any-build (provisional) reads every Go build at once: a file with a build
constraint, a platform name suffix or import "C" is a package sibling and an
import target, and each arc from or to one says "build_tagged". A file no build
includes still stops. It is refused with -go-config.
-go-config selects one named Go build for that same forward dependency scope.
Its package-member arcs follow go list or go build with that GOOS, GOARCH and
CGO_ENABLED, the gc compiler, no extra build tags or boringcrypto experiment,
and the recognized target names. Dotted tags are undecided. A Go file seed
outside the selected build retains its stoppers and makes the answer incomplete.
The report echoes go_config when supplied.
Going forward, a stopper at
a seed or at the -depth limit keeps the answer incomplete. In reverse only an
inward stopper counts, so an inside seed or an inside node at the depth limit
counts only through the next rule: a bounded -reverse counts a stopper inside
the set that an unreached node reaches within the bound minus one arc, since a
hidden arc to a seed would bring that node inside the bound. Each node's depth
is the length of a known path, an upper bound on the true distance. When
"complete" is true, membership is exact. Each stopper's "class" is may when one
of its stops may name a tree file, cannot otherwise, save for a dependency read
that is incomplete with no unknown classed may and a followed kind
complete_kinds misses (K401): may when the read is not explained (measured or
trusted, with unknowns and no complete_kinds, in a dialect whose complete covers
every kind), and its unmeasured-reader stop does not count when it is.
"tree_complete" is true when no stopper is may, so the tree files in the set are
exact. The class does not move "complete": an outside-tree stop is classed
cannot and still stops a reverse walk. A symbol id writes % and # in the path
and in the key as %25 and %23. A symbol id ends ~DISAMBIGUATOR when the symbol
has a signature fingerprint or shares its key in one file, and PATH#KEY~DISAMBIGUATOR names one. A PATH#KEY
spelling that names a file and a symbol, or two symbols, is refused (exit 2).

-root NAME=DIR (provisional, repeatable) walks several trees as one graph. NAME
matches [a-z0-9][a-z0-9._-]* and keys every id, seed and skipped path as
NAME:..., and each node carries "root". An external import gains an arc into
another root only when a go.mod or package.json there declares the package name
the import writes, byte for byte and in the same ecosystem. A Go import takes
the longest declared module path at a slash boundary. An npm import needs the
importing package.json to declare the name, and a package.json below a root's
top one provides a name only as its workspace member (identity-not-member
otherwise). No package URL is compared. The arc
carries "pin", empty when unpinned, and "version_match": "unknown". It ends at
the package directory, which carries directory-dependency, so the walk does not
read into that package. A name two places declare, a longer required Go module
that covers the import, a manifest nobody could read, a missing Go package
directory and a Cargo name another root declares (ecosystem-unmeasured) are
unresolved-alias stops, never arcs. -go-config does not apply.

-go-packages (provisional, with -reverse) prints which Go package folders a
change to each FILE.go can reach (schema closure-go-packages). Arcs come from
the written imports of every Go file, tests and build-tagged files included, so
the answer covers every build. "build_tagged" marks an arc whose file a build
can leave out, and "test" one that a test file writes. A package with
"test_only" is reached only in its tests, and the walk ends there. A README or a
file of another language stops nothing. "complete" is false while a Go file is
unread or its imports do not parse, or while a replace, a workspace or a vendor
folder may move an import to a reached folder. Each stopper says which. The
claim is module mode over written imports. It leaves out external modules that
import back into the tree, a go.work or a replace above the tree root, and Go
files read or embedded as data. An import that another module of the tree takes
at a required version is no arc. Only -root applies beside it.
`

type closureReport struct {
	SchemaVersion int                  `json:"schema_version"`
	Seeds         []string             `json:"seeds"`
	Reverse       bool                 `json:"reverse"`
	Depth         int                  `json:"depth"`
	Kinds         []string             `json:"kinds"`
	DepsKinds     []string             `json:"deps_kinds"`
	GoConfig      deps.GoBuildConfig   `json:"go_config,omitempty"`
	Nodes         []compose.NodeOut    `json:"nodes"`
	Arcs          []compose.ArcOut     `json:"arcs"`
	Complete      bool                 `json:"complete"`
	TreeComplete  bool                 `json:"tree_complete"`
	DepthCut      bool                 `json:"depth_cut"`
	Stoppers      []compose.StopperOut `json:"stoppers"`
	Trusted       []string             `json:"trusted"`
	FilesRead     int                  `json:"files_read"`
	Skipped       []linkSkip           `json:"skipped"`
	Provenance    *provenance          `json:"provenance,omitempty"`
}

// graphVerbFlags declares the flags every graph verb shares.
type graphVerbFlags struct {
	roots                              *rootList
	kinds, depsKinds, trust, maxMemory *string
	flags                              *flag.FlagSet
	bounds                             treeSettings
}

func newGraphFlags(name string) (*flag.FlagSet, graphVerbFlags) {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	roots := &rootList{}
	flags.Var(roots, "root", "repository root; closure takes a repeatable NAME=DIR")
	return flags, graphVerbFlags{
		roots:     roots,
		bounds:    treeBoundFlags(flags),
		kinds:     flags.String("kinds", "deps", "arc sources: deps, links, order, build-context, image-name (comma separated)"),
		depsKinds: flags.String("deps-kinds", "", "deps edge kinds to follow, comma separated (choose from "+strings.Join(compose.DepsKindNames(), ", ")+"; default import, embed, build-input)"),
		flags:     flags,
		trust:     flags.String("trust-unmeasured", "", "unmeasured dependency dialect ID to trust"),
		maxMemory: flags.String("max-memory", defaultMaxMemory, "memory ceiling of the reader process"),
	}
}

// parseGraphFlags parses args and reports -h as help. It returns whether help
// was printed.
func parseGraphFlags(flags *flag.FlagSet, args []string, usageText string, out io.Writer) (bool, error) {
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			if _, err := fmt.Fprint(out, usageText); err != nil {
				return true, errors.New("cannot write usage")
			}
			return true, nil
		}
		return false, usageError{fmt.Errorf("invalid %s flags; see fathom-lang %s -h", flags.Name(), flags.Name())}
	}
	return false, nil
}

func (f graphVerbFlags) run() (graphRun, error) {
	kinds, err := parseGraphKinds(*f.kinds)
	if err != nil {
		return graphRun{}, usageError{err}
	}
	if f.depsKindsSet() {
		if !kinds.Deps {
			return graphRun{}, usageError{errors.New("-deps-kinds needs -kinds to include deps")}
		}
		list, err := parseDepsKinds(*f.depsKinds)
		if err != nil {
			return graphRun{}, usageError{err}
		}
		kinds.DepsKinds = list
	}
	return graphRun{root: f.roots.last(), trust: *f.trust, maxMemory: *f.maxMemory, kinds: kinds}, nil
}

func (f graphVerbFlags) depsKindsSet() bool {
	set := false
	f.flags.Visit(func(fl *flag.Flag) { set = set || fl.Name == "deps-kinds" })
	return set
}

func graphSeeds(b *compose.Graph, args []string) ([]string, error) {
	var ids []string
	for _, a := range args {
		id, err := b.Seed(a)
		if err != nil {
			return nil, inputUsage(err)
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

func cmdClosure(ctx context.Context, args []string, out io.Writer) error {
	flags, common := newGraphFlags("closure")
	reverse := flags.Bool("reverse", false, "walk to what depends on the seeds")
	depth := flags.Int("depth", 0, "stop at this many arcs from a seed (0 is unbounded)")
	format := flags.String("format", "json", "json or dot")
	goConfig := flags.String("go-config", "", "Go build configuration: GOOS/GOARCH/cgo0 or cgo1")
	rows := flags.Bool("rows", false, "print JSON Lines graph rows (provisional)")
	anyBuild := flags.Bool("any-build", false, "read every Go build at once and mark the arcs only some builds have (provisional)")
	goPackages := flags.Bool("go-packages", false, "with -reverse, print the Go packages a Go file can reach (provisional)")
	brief := flags.Bool("brief", false, "print the answer without the bulk (provisional)")
	if help, err := parseGraphFlags(flags, args, closureUsage, out); help || err != nil {
		return err
	}
	ctx, cacheErr := common.bounds(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	switch {
	case flags.NArg() == 0:
		return usageError{errors.New("closure needs at least one PATH")}
	case *depth < 0:
		return usageError{errors.New("-depth must not be negative")}
	case *format != "json" && *format != "dot":
		return usageError{fmt.Errorf("-format %q: want json or dot", *format)}
	case *rows && *format == "dot":
		return usageError{errors.New("-rows does not apply to -format dot")}
	case *brief && (*rows || *format == "dot"):
		return usageError{errors.New("-brief does not apply to -rows or -format dot")}
	case *goPackages:
		return cmdClosureGoPackages(ctx, flags, *reverse, *common.roots, out)
	}
	run, err := common.run()
	if err != nil {
		return err
	}
	named, err := common.roots.named()
	if err != nil {
		return usageError{err}
	}
	run.anyBuild = *anyBuild
	run.expandGoPackages = goPackageClosure(run.kinds, *reverse) && (!*reverse || named == nil)
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "go-config" {
			config := deps.GoBuildConfig(*goConfig)
			run.goConfig = &config
		}
	})
	if run.goConfig != nil && run.anyBuild {
		return usageError{errors.New("-go-config names one build and -any-build reads every build: give one")}
	}
	if run.goConfig != nil && (*reverse || !run.expandGoPackages) {
		return usageError{errors.New("-go-config requires forward closure with -kinds deps and -deps-kinds import or import,embed")}
	}
	if run.goConfig != nil && named != nil {
		return usageError{errors.New("-go-config does not apply to named roots")}
	}
	var reading provenanceRead
	if !*rows && *format != "dot" {
		sources := []provenanceSource{{dir: run.root}}
		if named != nil {
			sources = sources[:0]
			for _, n := range named {
				sources = append(sources, provenanceSource{name: n.name, dir: n.dir})
			}
		}
		reading = beginProvenance(ctx, sources...)
	}
	var loaded graphLoaded
	if named != nil {
		loaded, err = loadStitched(ctx, run, named)
	} else {
		loaded, err = loadGraph(ctx, run)
	}
	if err != nil {
		return err
	}
	b, tree := loaded.build, loaded.tree
	seeds, err := graphSeeds(b, flags.Args())
	if err != nil {
		return err
	}
	tree.StopSeeds(b, seeds)
	opts := depgraph.WalkOptions{Reverse: *reverse, Depth: *depth}
	reach, err := b.OrderClosure(seeds, opts)
	if err != nil {
		return err
	}
	if *format == "dot" {
		labels := make(map[string]string, len(reach.Nodes))
		for _, n := range reach.Nodes {
			labels[n.ID] = graphLabel(b, n.ID)
		}
		if _, err := fmt.Fprintf(out, "// deps_kinds=%s\n// tree_complete=%t\n", strings.Join(run.kinds.FollowedDepsKinds(), ","), b.TreeComplete(reach.Stoppers)); err != nil {
			return err
		}
		if run.kinds.ImageName {
			if _, err := fmt.Fprintf(out, "// image-name arcs are candidates\n"); err != nil {
				return err
			}
		}
		if run.goConfig != nil {
			if _, err := fmt.Fprintf(out, "// go_config=%s\n", *run.goConfig); err != nil {
				return err
			}
		}
		if err := depgraph.WriteDOTLabeled(out, reach, labels); err != nil {
			return err
		}
	} else if *rows {
		report := newClosureReport(b, tree, run.kinds, seeds, *reverse, *depth, reach)
		answer := compose.GraphAnswer{
			SchemaVersion: report.SchemaVersion, Reverse: report.Reverse, Depth: report.Depth,
			Kinds: report.Kinds, DepsKinds: report.DepsKinds, Trusted: report.Trusted,
			Nodes: report.Nodes, Arcs: report.Arcs, Stoppers: report.Stoppers,
			Complete: report.Complete, TreeComplete: report.TreeComplete, DepthCut: report.DepthCut,
		}
		if run.goConfig != nil {
			answer.GoConfig = string(*run.goConfig)
		}
		if err := compose.WriteGraphRows(out, answer); err != nil {
			return err
		}
	} else {
		report := newClosureReport(b, tree, run.kinds, seeds, *reverse, *depth, reach)
		if run.goConfig != nil {
			report.GoConfig = *run.goConfig
		}
		// The options digest names the kinds followed, so the default and the same list written out agree.
		if err := flags.Set("deps-kinds", strings.Join(run.kinds.FollowedDepsKinds(), ",")); err != nil {
			return err
		}
		if report.Provenance, err = reading.finish(ctx, flags); err != nil {
			return err
		}
		var rootNames []string
		for _, n := range named {
			rootNames = append(rootNames, n.name)
		}
		write := func() error { return writeDocument(out, "closure", report) }
		if *brief {
			write = func() error { return writeBriefGraph(out, report, rootNames) }
		}
		if err := write(); err != nil {
			return err
		}
	}
	return graphExit(ctx, b, tree.Skipped, seeds...)
}

// newClosureReport is the JSON answer of a closure over a read tree.
func newClosureReport(b *compose.Graph, tree compose.Tree, kinds compose.Kinds, seeds []string, reverse bool, depth int, reach depgraph.Reach) closureReport {
	report := closureReport{
		SchemaVersion: schemaVersion, Seeds: seeds, Reverse: reverse, Depth: depth, Kinds: kinds.Names(), DepsKinds: kinds.FollowedDepsKinds(),
		Nodes: make([]compose.NodeOut, 0, len(reach.Nodes)), Arcs: b.ArcsOut(reach.Arcs),
		Complete: reach.Complete, TreeComplete: b.TreeComplete(reach.Stoppers), DepthCut: reach.DepthCut, Stoppers: b.StoppersOut(reach.Stoppers),
		Trusted: b.Trusted(), FilesRead: tree.FilesRead, Skipped: tree.Skipped,
	}
	if report.Trusted == nil {
		report.Trusted = []string{}
	}
	for _, n := range reach.Nodes {
		report.Nodes = append(report.Nodes, b.Node(n.ID, n.Depth))
	}
	return report
}

// label is the text a DOT picture draws for a node.
func graphLabel(b *compose.Graph, id string) string {
	info := b.Node(id, 0)
	at := ""
	if info.Root != "" {
		at = info.Root + ":"
	}
	switch info.Kind {
	case "directory":
		return at + info.Path + "/"
	case "symbol":
		return at + info.Path + "#" + info.Key
	case "external":
		return at + info.Name
	}
	return at + info.Path
}
