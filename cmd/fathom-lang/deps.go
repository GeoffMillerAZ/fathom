package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const depsUsage = `usage:
  fathom-lang deps [-root DIR] [-dialect ID] [-trust-unmeasured ID]
                   [-any-build] [-export | -rows] PATH...
  fathom-lang deps -tree [-root DIR] [-trust-unmeasured ID] [-any-build] [-rows]
                   -companion FILE [-commit ID]
  fathom-lang deps -build-context DIR [-root DIR]
                   DOCKERFILE

Read direct dependencies from repository-relative slash paths. Output is a
JSON document with per-file edges, unknowns and coverage (provisional): one
record per edge kind, vouched, partial or unvouched, with its grounds. Only
import can read vouched. -export prints only the
array of declared unit pairs. A pair no statement wrote, such as a Python
package initializer, carries "implied": true; leave those out with jq
'map(select(.implied | not))'. The default root is the working directory.
An external edge carries package_url (provisional), read from its pinned
version in the Go, npm or Cargo namespace, or package_withheld with why not:
unpinned, ecosystem-unmeasured or target-shape. The URL names no registry.
-any-build (provisional) reads every Go build at once: a file with a build
constraint, a platform name suffix or import "C" is a package sibling and an
import target, and each edge from or to one says "build_tagged". A file no
build includes still stops. It refuses -export and -build-context.
-rows (provisional: the row shape may change in a minor release) prints JSON
Lines in place of the document, from the same reads, with the same flags and
exit codes: a header row, then per file a file row (every field of the
nested file except its two arrays) followed by its edge rows, its unknown rows and its coverage
rows, each with path and i. A file that is not complete has an edge list that is a floor, so
no edge row is not "no dependency" unless its file row says complete and the
coverage row for that edge kind is vouched.
-rows has no meaning with -export, which prints no rows: that is exit 2.
-tree reads the plain repository dependency tree once. It refuses PATH,
-dialect and -export. Its companion records the caller-spelled root, caller
commit assertion when supplied, exact transport digest, skips, inventory,
and the dependency reader's dialect/kind table. In rows mode, skip rows
follow all file rows.
-build-context (provisional) reads one Dockerfile against the build context
directory you name, a path under the root. The Dockerfile may sit outside it.
The document adds context and ignore_file (empty when no ignore file applied),
and its one file lists each local COPY, ADD and bind-mount source as tree
files or directories. The Dockerfile's own ignore file wins over the
context's. A source that cannot be read is an unknown, not left out. It takes
one DOCKERFILE and refuses -tree, -export, -rows and a -dialect other than
dockerfile. The dockerfile reader is not admitted, so the file is never
complete: the edge list is a floor.
A .tscn or .tres file reads as dialect godot (provisional, measured): each ext_resource
line names the tree file its res:// path gives, counted from the nearest
project.godot. A missing target, a uid with no path, a uid the tree gives to
another file, a path outside the project and a file with no project are
unknowns. .scn and .res files are not read, and neither is loading by script.
A .cue file reads as dialect cue (provisional, measured): the other files of its
package here and in the directories above it, its imports inside the module or
under cue.mod, and cue.mod/module.cue. A registry module outside the tree, @embed,
a missing module file and a parse error are unknowns.
`

func cmdDeps(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("deps", flag.ContinueOnError)
	bounds := treeBoundFlags(flags)
	flags.SetOutput(io.Discard)
	root := flags.String("root", ".", "repository root")
	dialect := flags.String("dialect", "", "dependency dialect ID")
	trust := flags.String("trust-unmeasured", "", "unmeasured dialect ID to trust")
	export := flags.Bool("export", false, "write a declared-edge list")
	rows := flags.Bool("rows", false, "print JSON Lines rows (provisional) in place of the nested document")
	anyBuild := flags.Bool("any-build", false, "read every Go build at once and mark the edges only some builds have (provisional)")
	tree := flags.Bool("tree", false, "read the repository dependency tree")
	companion := flags.String("companion", "", "write the tree companion JSON")
	commit := flags.String("commit", "", "caller-asserted tree commit")
	buildContext := flags.String("build-context", "", "build context directory of one Dockerfile (provisional)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			if _, err := fmt.Fprint(out, depsUsage); err != nil {
				return errors.New("cannot write dependency usage")
			}
			return nil
		}
		return usageError{errors.New("invalid deps flags; see fathom-lang deps -h")}
	}
	ctx, cacheErr := bounds(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	seen := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { seen[f.Name] = true })
	if !*tree && slices.ContainsFunc(treeBounds, func(b treeBound) bool { return seen[b.flag] }) {
		return usageError{errors.New("deps takes tree limit flags only with -tree")}
	}
	if seen["build-context"] {
		if flags.NArg() != 1 || *tree || seen["export"] || seen["rows"] || seen["companion"] || seen["commit"] ||
			seen["dialect"] && *dialect != "dockerfile" || seen["any-build"] {
			return usageError{errors.New("deps -build-context takes one DOCKERFILE, and refuses -tree, -export, -rows, -any-build and other dialects")}
		}
		return cmdDepsBuildContext(ctx, *root, *trust, *buildContext, flags.Arg(0), out)
	}
	if *tree {
		if seen["commit"] && *commit == "" {
			return usageError{errors.New("deps -tree -commit cannot be empty")}
		}
		if flags.NArg() != 0 || seen["dialect"] || seen["export"] || *companion == "" {
			return usageError{errors.New("deps -tree requires -companion, takes no PATH, and refuses -dialect and -export")}
		}
		var extra []deps.Option
		if *anyBuild {
			extra = append(extra, deps.WithAnyGoBuild())
		}
		return cmdDepsTree(ctx, *root, *trust, *rows, *companion, *commit, seen["commit"], out, extra...)
	}
	if seen["companion"] || seen["commit"] {
		return usageError{errors.New("-companion and -commit require -tree")}
	}
	if flags.NArg() == 0 {
		return usageError{errors.New("deps needs at least one PATH")}
	}
	if *rows && *export {
		return usageError{errors.New("deps -rows and -export cannot be combined: -export prints no rows")}
	}
	if *anyBuild && *export {
		return usageError{errors.New("deps -any-build and -export cannot be combined: -export has no build_tagged")}
	}
	var opts []deps.Option
	if *anyBuild {
		opts = append(opts, deps.WithAnyGoBuild())
	}
	if *trust != "" {
		opts = append(opts, deps.TrustUnmeasured(*trust))
	}
	reader, err := deps.New(opts...)
	if err != nil {
		return usageError{err}
	}
	repo, err := os.OpenRoot(*root)
	if err != nil {
		return errors.New("cannot open dependency root")
	}
	defer repo.Close()
	inputs := make([]deps.Input, 0, flags.NArg())
	for _, name := range flags.Args() {
		inputs = append(inputs, deps.Input{Path: name, Dialect: *dialect})
	}
	files, err := reader.ReadFiles(ctx, repo.FS(), inputs)
	if errors.Is(err, deps.ErrInput) {
		return usageError{err}
	}
	if *export && err != nil {
		return err
	}
	if *rows {
		if writeDepsRows(out, files) != nil {
			return errors.New("cannot write dependency rows")
		}
		return err
	}
	document := struct {
		SchemaVersion int        `json:"schema_version"`
		Files         []depsFile `json:"files"`
	}{schemaVersion, depsFiles(files)}
	if *export {
		// -export supplies the flat array consumed by the dependency graph.
		if err := writeJSON(out, declaredPairs(files)); err != nil {
			return errors.New("cannot write dependency pairs")
		}
		return nil
	}
	if writeDocument(out, "deps", document) != nil {
		return errors.New("cannot write dependency JSON")
	}
	return err
}

// depsFile is one file of the nested document: its dependencies and their coverage.
type depsFile struct {
	deps.FileDeps
	Coverage []coverage.Record `json:"coverage"`
}

func depsFiles(files []deps.FileDeps) []depsFile {
	out := make([]depsFile, len(files))
	for i, f := range files {
		out[i] = depsFile{f, deps.ProjectFileCoverage(f)}
	}
	return out
}

func cmdDepsBuildContext(ctx context.Context, root, trust, dir, dockerfile string, out io.Writer) error {
	var opts []deps.Option
	if trust != "" {
		opts = append(opts, deps.TrustUnmeasured(trust))
	}
	reader, err := deps.New(opts...)
	if err != nil {
		return usageError{err}
	}
	repo, err := os.OpenRoot(root)
	if err != nil {
		return errors.New("cannot open dependency root")
	}
	defer repo.Close()
	read, err := reader.ReadBuildContext(ctx, repo.FS(), dir, dockerfile)
	if errors.Is(err, deps.ErrInput) && read.File.Path == "" {
		return usageError{err}
	}
	if read.File.Path == "" {
		return err
	}
	if writeDocument(out, "deps", struct {
		SchemaVersion int        `json:"schema_version"`
		Context       string     `json:"context"`
		IgnoreFile    string     `json:"ignore_file"`
		Files         []depsFile `json:"files"`
	}{schemaVersion, read.Context, read.IgnoreFile, depsFiles([]deps.FileDeps{read.File})}) != nil {
		return errors.New("cannot write dependency JSON")
	}
	return err
}

type depsTreeCommit struct {
	State  string `json:"state"`
	Value  string `json:"value,omitempty"`
	Source string `json:"source,omitempty"`
}

type depsTreeReader struct {
	ID       string      `json:"id"`
	Measured bool        `json:"measured"`
	Kinds    []deps.Kind `json:"kinds"`
}

type depsTreeCompanion struct {
	SchemaVersion   int              `json:"schema_version"`
	Root            string           `json:"root"`
	Commit          depsTreeCommit   `json:"commit"`
	TransportKind   string           `json:"transport_kind"`
	TransportSHA256 string           `json:"transport_sha256"`
	Files           []string         `json:"files"`
	Skipped         []linkSkip       `json:"skips"`
	Readers         []depsTreeReader `json:"readers"`
}

func cmdDepsTree(ctx context.Context, root, trust string, rows bool, companionPath, commit string, commitSet bool, out io.Writer, extra ...deps.Option) error {
	return cmdDepsTreeWithLimits(ctx, root, trust, rows, companionPath, commit, commitSet, treeLimits(ctx), nil, out, extra...)
}

func cmdDepsTreeWithLimits(ctx context.Context, root, trust string, rows bool, companionPath, commit string, commitSet bool, limits linkLimits, afterInventory func(), out io.Writer, extra ...deps.Option) error {
	opts := slices.Clone(extra)
	if trust != "" {
		opts = append(opts, deps.TrustUnmeasured(trust))
	}
	reader, err := deps.New(opts...)
	if err != nil {
		return usageError{err}
	}
	repo, err := os.OpenRoot(root)
	if err != nil {
		return errors.New("cannot open dependency root")
	}
	defer repo.Close()
	ctx, cancel := context.WithTimeout(ctx, limits.timeout())
	defer cancel()
	ctx, stop := supervisedInterrupt(ctx)
	defer stop()
	read := graphReadOptions(repo, compose.Kinds{Deps: true}, limits, 0, reader)
	read.AfterInventory, read.CanceledRoot = afterInventory, true
	tree, err := compose.ReadTree(ctx, repo, read)
	if err != nil {
		return inputUsage(err)
	}
	files := tree.Deps
	if files == nil {
		files = []deps.FileDeps{}
	}
	var transport bytes.Buffer
	if rows {
		if err := writeDepsTreeRows(&transport, files, tree.Skipped); err != nil {
			return errors.New("cannot write dependency rows")
		}
	} else {
		if err := writeDocument(&transport, "deps", struct {
			SchemaVersion int        `json:"schema_version"`
			Files         []depsFile `json:"files"`
		}{schemaVersion, depsFiles(files)}); err != nil {
			return errors.New("cannot write dependency JSON")
		}
	}
	// The digest is of the bytes as they are printed.
	printed := redactSecrets(transport.Bytes())
	digest := sha256.Sum256(printed)
	commitFact := depsTreeCommit{State: "unknown"}
	if commitSet {
		commitFact = depsTreeCommit{State: "asserted", Value: commit, Source: "caller"}
	}
	readerRows := make([]depsTreeReader, 0, len(reader.Dialects()))
	for _, d := range reader.Dialects() {
		readerRows = append(readerRows, depsTreeReader{d.ID, d.Measured, d.Kinds})
	}
	companion := depsTreeCompanion{
		SchemaVersion: schemaVersion, Root: root, Commit: commitFact,
		TransportKind: "deps", TransportSHA256: hex.EncodeToString(digest[:]),
		Files: nonNilClone(tree.Inventory), Skipped: slices.Clone(tree.Skipped), Readers: readerRows,
	}
	if rows {
		companion.TransportKind = "deps-rows"
	}
	var companionBytes bytes.Buffer
	if err := writeDocument(&companionBytes, "deps-tree", companion); err != nil {
		return errors.New("cannot encode dependency tree companion")
	}
	if err := os.WriteFile(companionPath, redactSecrets(companionBytes.Bytes()), 0o644); err != nil {
		return errors.New("cannot write dependency tree companion")
	}
	if _, err := out.Write(printed); err != nil {
		return errors.New("cannot write dependency tree transport")
	}
	return treeReadExit(ctx, tree.Skipped, "deps -tree read incomplete; see companion skips")
}

func nonNilClone(values []string) []string {
	if values == nil {
		return []string{}
	}
	return slices.Clone(values)
}

type dependencyUnit struct {
	Ecosystem string `json:"ecosystem"`
	Name      string `json:"name"`
}

type dependencyPair struct {
	From dependencyUnit `json:"from"`
	To   dependencyUnit `json:"to"`
	// Implied marks a pair no statement wrote, such as a Python package
	// initializer run by membership. A pair that any written edge supports
	// carries no mark.
	Implied bool `json:"implied,omitempty"`
}

func declaredPairs(files []deps.FileDeps) []dependencyPair {
	pairs := []dependencyPair{}
	for _, f := range files {
		for _, e := range f.Edges {
			to := dependencyUnit{"repo", e.To}
			switch e.Resolution {
			case deps.ResolvedFile, deps.ResolvedDirectory:
			case deps.ResolvedExternal, deps.ResolvedRuntime:
				to.Ecosystem, to.Name, _ = strings.Cut(e.To, ":")
			default:
				continue
			}
			pairs = append(pairs, dependencyPair{dependencyUnit{"repo", e.From}, to, e.Implied})
		}
	}
	slices.SortFunc(pairs, func(a, b dependencyPair) int {
		return cmp.Or(cmp.Compare(a.From.Ecosystem, b.From.Ecosystem), cmp.Compare(a.From.Name, b.From.Name),
			cmp.Compare(a.To.Ecosystem, b.To.Ecosystem), cmp.Compare(a.To.Name, b.To.Name),
			cmp.Compare(boolInt(a.Implied), boolInt(b.Implied)))
	})
	// Written pairs sort before implied ones, so the first of a run decides.
	return slices.CompactFunc(pairs, func(a, b dependencyPair) bool { a.Implied, b.Implied = false, false; return a == b })
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// writeDepsRows prints deps' files as JSON Lines: the header, then deps.Rows of each file in the order the nested
// document lists them, then its deps.CoverageRows. It is the one place the binary shapes dependency rows, so a Go
// consumer of those two calls gets the same lines. view.WriteLines is the writer extract -rows uses.
func writeDepsRows(out io.Writer, files []deps.FileDeps) error {
	return writeDepsTreeRows(out, files, nil)
}

func writeDepsTreeRows(out io.Writer, files []deps.FileDeps, skips []linkSkip) error {
	rows := []deps.Row{deps.Header(schemaVersion)}
	for _, f := range files {
		rows = append(append(rows, deps.Rows(f)...), deps.CoverageRows(f)...)
	}
	for _, skip := range skips {
		rows = append(rows, deps.Row{Kind: deps.RowSkip, Path: skip.Path, Skip: skip})
	}
	return view.WriteLines(out, rows)
}
