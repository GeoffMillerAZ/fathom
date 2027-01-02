package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

const rollupUsage = `usage:
  fathom-lang rollup [-root DIR] [-trust-unmeasured ID] [-max-files N] [-script-edges] [-dependents UNIT]

Roll dependency edges up to units. The shared -max-files budget reads Go
files first, then Python, then workspace scripts, in path order within each.
A go-package holds a directory's non-test .go files, a
go-test its _test.go files, and a file outside a go.mod, or in a testdata,
vendor, dot or underscore directory, or in package documentation (which the
Go tool ignores), is its own file unit with a reason. Ids are KIND:KEY. A
unit is complete only when every member reads complete, no edge out of it is
unresolved (unresolved-edge), and no build constraint, target suffix, cgo
import, second package clause or skipped path could change it. A go-module
is complete only when it holds a package or test unit and every one of them
is complete; a module in an excluded directory never is. Two directories
that derive one import path share its id, so that package, its test unit and
every module holding either directory read incomplete
(duplicate-import-path). Edges count file edges and distinct member files
per (from, to, kind); edges inside one unit are internal. Symlinks are
listed as skipped and never followed. -dependents prints the transitive
dependents of one unit with complete and, when false, incomplete_units: it
is complete only when every Go unit reads complete and no edge is unresolved
(external units and non-Go file targets have no edge out and are not
counted), which is wider than the exact reverse rule and sound. Output is
JSON sorted by id.

A python-project groups .py files by the nearest pyproject.toml with a
static [project] name. Runs of dots, dashes and underscores become one dash
in the lowercase key. An unreadable, invalid or unnamed manifest, duplicate
name, or pyvenv.cfg stops the search. Unassigned files have individual file
units with reasons. Import edges come from the Python dependency reader.
A skipped Python source or subtree can hide an importer. It stops a
complete Python reverse answer even outside any known project.
Project membership says nothing about which files ship in a wheel.

Each regular Chart.yaml starts a helm-chart unit keyed by its directory
(. for the root). It lists regular files under that directory up to a nested
chart, including ignored files. Go and script membership are independent.
A chart stays visible even if Helm would refuse it. No chart is loaded or
rendered. Chart units and their dependents read incomplete
(chart-loads-not-read). At the tree entry limit only chart markers remain.

The member packages of an npm, yarn or pnpm workspace at the root
(pnpm-workspace.yaml, else package.json workspaces) are npm-package units
with one declared edge per member named in another's dependencies of any of
the four kinds. By default imports do not make edges, so those units and their
-dependents answer read incomplete (imports-not-read). A manifest or workspace
file not read is listed in skipped.

-script-edges adds JavaScript and TypeScript file dependencies alongside
declared edges. Each kind counts edges and distinct source files. External
units list the distinct pins reported by the reader, never inferred
versions. Config and data targets keep their file ids. Unassigned scripts
outside member directories are read last. A complete reverse answer needs
all potential script importers, including those outside the workspace.

The members field lists JavaScript and TypeScript paths whose nearest
package.json belongs to the unit. The root is never a member. A nested
package.json stops the search even when unreadable.
Unassigned scripts get their own file units (no-workspace-member).
Installed node_modules trees are excluded. The file
limit bounds reads and leaves path membership intact. Scripts embedded by Go
keep file targets (not-go-source). A target assigned to a package has no
members of its own. Otherwise its incomplete list says no-workspace-member.

Drift checks the wider member directory, including nested nonmember manifests.
It reads .js .jsx .mjs .cjs .ts .tsx .mts .cts files within the shared source
file budget (-max-files).
undeclared lists names no dependency list of the package declares, with file
and line. unplaced lists names it does not declare that cannot be called
undeclared: declared-at-root, unknown-alias or root-manifest-unread. unused
lists dependencies and devDependencies no file imports, as candidates with
reasons: config-file-unread, peer, script, types-package or none-found. It is
input-unread, with the paths in the entry's unread, when nothing was found and a
manifest or configuration file could not be searched. The unit's unread
says which source files were not read. Then unused is null and undeclared may be short.

The lockfile at the root (pnpm-lock.yaml, package-lock.json,
npm-shrinkwrap.json or a Yarn Berry yarn.lock) says which names each installed
package asks for as a peer. An unused entry or an undeclared name that a
declared package asks for reads peer-of, with those packages in peer_of. Every
unused entry reads peers-unread when the lockfile was not read or does not hold
a declared package. An undeclared name imported only for types has type_only true.
Where a tsconfig or jsconfig extends another package's config, a name the
lockfile does not hold reads unknown-alias.
`

func cmdRollup(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("rollup", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	root := flags.String("root", ".", "repository root")
	trust := flags.String("trust-unmeasured", "", "unmeasured dialect ID to trust")
	maxFiles := flags.Int("max-files", lang.DefaultTreeBounds().Files, "most Go, Python and workspace script files read")
	scriptEdges := flags.Bool("script-edges", false, "include JavaScript and TypeScript file dependencies")
	dependents := flags.String("dependents", "", "unit ID whose transitive dependents to print")
	cache := treeCacheFlag(flags)
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, err := fmt.Fprint(out, rollupUsage)
			return err
		}
		return usageError{errors.New("invalid rollup flags; see fathom-lang rollup -h")}
	}
	ctx, cacheErr := cache(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	if flags.NArg() != 0 || *maxFiles < 1 {
		return usageError{errors.New("rollup takes no PATH and a positive -max-files")}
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
		return errors.New("cannot open rollup root")
	}
	defer repo.Close()
	var report compose.RollupReport
	if *scriptEdges {
		report, err = compose.RollupWithScriptEdges(ctx, repo, reader, *maxFiles)
	} else {
		report, err = compose.Rollup(ctx, repo, reader, *maxFiles)
	}
	if err != nil {
		return err
	}
	if *dependents != "" {
		if !slices.ContainsFunc(report.Units, func(u compose.RollupUnit) bool { return u.ID == *dependents }) {
			return usageError{errors.New("-dependents names no unit of this tree: a unit id is KIND:KEY, as in units[].id")}
		}
		report.Dependents = compose.RollupDependents(report, *dependents)
	}
	if err := writeDocument(out, "rollup", report); err != nil {
		return errors.New("cannot write rollup JSON")
	}
	return nil
}
