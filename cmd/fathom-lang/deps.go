package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const depsUsage = `usage:
  fathom-lang deps [-root DIR] [-dialect ID] [-trust-unmeasured ID]
                   [-export | -rows] PATH...

Read direct dependencies from repository-relative slash paths. Output is a
JSON document with per-file edges and unknowns. -export prints only the
array of declared unit pairs. A pair no statement wrote, such as a Python
package initializer, carries "implied": true; leave those out with jq
'map(select(.implied | not))'. The default root is the working directory.
-rows (provisional: the row shape may change in a minor release) prints JSON
Lines in place of the document, from the same reads, with the same flags and
exit codes: a header row, then per file a file row (every field of the
nested file except its two arrays) followed by its edge rows and its unknown rows, each with
path and i. A file that is not complete has an edge list that is a floor, so
no edge row is not "no dependency" unless its file row says complete.
-rows has no meaning with -export, which prints no rows: that is exit 2.
`

func cmdDeps(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("deps", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	root := flags.String("root", ".", "repository root")
	dialect := flags.String("dialect", "", "dependency dialect ID")
	trust := flags.String("trust-unmeasured", "", "unmeasured dialect ID to trust")
	export := flags.Bool("export", false, "write a declared-edge list")
	rows := flags.Bool("rows", false, "print JSON Lines rows (provisional) in place of the nested document")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			if _, err := fmt.Fprint(out, depsUsage); err != nil {
				return errors.New("cannot write dependency usage")
			}
			return nil
		}
		return usageError{errors.New("invalid deps flags; see fathom-lang deps -h")}
	}
	if flags.NArg() == 0 {
		return usageError{errors.New("deps needs at least one PATH")}
	}
	if *rows && *export {
		return usageError{errors.New("deps -rows and -export cannot be combined: -export prints no rows")}
	}
	var opts []deps.Option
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
	var document any = struct {
		SchemaVersion int             `json:"schema_version"`
		Files         []deps.FileDeps `json:"files"`
	}{schemaVersion, files}
	if *export {
		document = declaredPairs(files)
	}
	if writeJSON(out, document) != nil {
		return errors.New("cannot write dependency JSON")
	}
	return err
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
// document lists them. It is the one place the binary shapes dependency rows, so a Go consumer of deps.Rows gets
// the same lines. view.WriteLines is the writer extract -rows uses.
func writeDepsRows(out io.Writer, files []deps.FileDeps) error {
	rows := []deps.Row{deps.Header(schemaVersion)}
	for _, f := range files {
		rows = append(rows, deps.Rows(f)...)
	}
	return view.WriteLines(out, rows)
}
