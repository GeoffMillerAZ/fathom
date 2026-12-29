package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const affectedUsage = `usage:
  fathom-lang affected [-root DIR] [-kinds deps,links,order] [-deps-kinds LIST]
                       [-go-config GOOS/GOARCH/cgo0|cgo1] [-trust-unmeasured ID]
                       [-observed DIR] [-declared FILE] [-max-memory SIZE] [-brief] PATH...
  fathom-lang affected -keys [-toolchain VALUE] [-observed DIR] [-declared FILE]
                       [-root DIR] [-go-config GOOS/GOARCH/cgo0|cgo1] [-max-memory SIZE]

Print the files that a change to the PATHs may reach. "core" is the PATHs and
what reaches them through files read whole: no file on the way has a stop that
may hide an arc. "widened" is every other file that reaches a PATH or a stopper.
The superset is core and widened together. A conftest.py in it widens to the
pytest files at or below its folder, which pytest runs with it. "stoppers" names each file or
directory that may hide an arc to a changed file, with its stop codes. A symbol
counts under its file. An unknown code counts as one that may hide an arc. An
image-name arc rests on an equal name, so it widens and never enters the core.

"reached" is true on a widened file that a chain of read arcs, image-name arcs
aside, joins to a changed file, so run its tests first. An unmarked file means no
read arc, not that it cannot be reached. A changed file that is not in the tree
marks nothing. The Go answer of written imports marks no file, since every chain
it reads is already in core.

-brief (provisional, schema affected-brief) lists the reached widened files,
counts the others in "widened_unreached" and gives each stop code once, with its
count of files and first position.

Each file has its "role" (see roles), test for a test file. A generated,
vendored or fixture file has that role even when it is a test. An empty role has
its reason in "role_unknown".

The superset covers the followed arcs. "unvouched_kinds" names the followed
kinds for which a file outside the superset has no vouched coverage record, so
an arc of that kind could be missing with no stopper. Only import is ever
vouched. "unfollowed_kinds" names the deps kinds that were not followed and by
which a file outside the superset names a superset file or a directory above
one, such as config-ref for go.mod. Add them with -deps-kinds (default import,
embed, build-input). It names every deps kind when -kinds has no deps.
"unread_feeders" names the arc sources that -kinds did not select. No arc of
theirs was read, so the answer says nothing about them.

When every PATH is a .go file the go command builds (no name starts with _ or .,
no testdata folder) or a file that a go:embed pattern matches, and neither -kinds
nor -deps-kinds is given, written Go imports and embed patterns answer. A
matched file seeds the folder of the file that embeds it, only its tests when
that is a test file. "core" is then the Go files of the reached folders, only the
test files of a folder whose tests alone are reached, and the matched files.
"go_packages" lists each folder of core and widened, with its "depth" (null when
only a stop lists it) and "test_only". A stop in a Go file widens to its folder
and what reaches it, or to the tests of its folder for a test file. Any other
stop widens to every folder. A deleted .go file seeds its folder, and a deleted
file still matches its pattern. Both are listed in "not_in_tree".

The Go answer covers every build. -go-config limits it to the files of one build
and the answer names it in "go_config". "outside_build" lists the PATHs that
reach nothing in that build. -go-config is refused when the PATHs do not get the
Go answer.

-observed and -declared say what tests read while they run. With either one,
written Go imports answer, any changed file of the tree can be a PATH, and
-kinds, -deps-kinds and a second root are refused. -observed DIR reads the Go
test logs that scripts/test-inputs.sh writes. -declared FILE is JSON:
{"schema_version":1,"env_ignored":[NAME],"packages":{DIR:{"reads":[PATH or
DIR/],"programs":{NAME:PIN},"env":[NAME]}}}. A read that ends in / covers all
below it. A read without the slash that names a folder covers its direct files. A read
that hits a changed path reaches only the tests of that folder.
A changed path hits a read that names it, or the folder that holds it. A new or
removed path also hits the nearest folder that stays. "test_inputs" has each arc
with its source, the environment names the tests read without those that
env_ignored lists, that list, the commit of the observation and what is not
seen. A folder with tests and no record (no-test-record), a partial record
(partial-test-record) or a program start with no "programs" key
(undeclared-program-start) is a stopper that widens to its tests. A changed
go.mod, go.sum, go.work, C or assembly file widens to every folder
(build-file). Reads by a started program and reads outside the tree are not
seen. Programs that outside modules start are not seen.

Read the tree after the change. For other PATHs, one that is not in it, such as
a deleted file, is a stopper, the superset is then every file, and the exit code
is 1. For a deleted file, also run the verb on the tree before the change. With
-kinds deps, arcs go through a proven Go package to its files.

-keys takes no PATH and prints one input key for each folder with a _test.go
file, so a caller can tell that nothing a test rests on changed. A key covers the
Go files of the folder, the non-test files of every package it imports directly
or not, embedded files, their C, assembly and .syso files, go.mod, go.sum,
go.work, go.work.sum, the observed and declared reads, the reader identity, the
-toolchain value, the program pins, -go-config and a hash of the value of each
declared env name. An observed folder counts by the names and types of its
children. "unknown" lists what no key byte stands for. A key with such a part is
"partial" and never equals a whole key. The key is evidence, not a proof that a
test passes. Nothing is stored or run, and the skip is the caller's decision.
`

type affectedReport struct {
	SchemaVersion int      `json:"schema_version"`
	Kinds         []string `json:"kinds"`
	DepsKinds     []string `json:"deps_kinds"`
	compose.Affected
	// The two Go lists are absent when the PATHs were not answered as Go files.
	GoPackages []compose.AffectedGoPackage `json:"go_packages,omitzero"`
	NotInTree  []string                    `json:"not_in_tree,omitzero"`
	// The two build fields are absent without -go-config.
	GoConfig     string   `json:"go_config,omitzero"`
	OutsideBuild []string `json:"outside_build,omitzero"`
	// Absent without -observed and -declared.
	TestInputs *compose.TestInputsUsed `json:"test_inputs,omitzero"`
	Trusted    []string                `json:"trusted"`
	FilesRead  int                     `json:"files_read"`
	Skipped    []linkSkip              `json:"skipped"`
}

var _ = registerVerb(verbRecord{
	Name: "affected",
	Usage: `  fathom-lang affected [-root DIR] [-kinds deps,links,order] [-deps-kinds LIST]
                       [-go-config GOOS/GOARCH/cgo0|cgo1] [-trust-unmeasured ID]
                       [-observed DIR] [-declared FILE] [-max-memory SIZE] [-brief] PATH...
  fathom-lang affected -keys [-toolchain VALUE] [-observed DIR] [-declared FILE]
                       [-root DIR] [-go-config GOOS/GOARCH/cgo0|cgo1] [-max-memory SIZE]`,
	Run:         cmdAffected,
	Schemas:     []string{"affected", "affected-brief", "affected-keys"},
	Provisional: true,
})

func cmdAffected(ctx context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags, common := newGraphFlags("affected")
	goConfig := flags.String("go-config", "", "Go build configuration: GOOS/GOARCH/cgo0 or cgo1")
	observed := flags.String("observed", "", "directory of Go test logs")
	declared := flags.String("declared", "", "file of declared test inputs")
	keys := flags.Bool("keys", false, "print one input key for each test package")
	toolchain := flags.String("toolchain", "", "name of the Go toolchain, for -keys")
	brief := flags.Bool("brief", false, "print the answer without the bulk (provisional)")
	if help, err := parseGraphFlags(flags, args, affectedUsage, out); help || err != nil {
		return err
	}
	ctx, cacheErr := common.bounds(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	if !*keys && *toolchain != "" {
		return usageError{errors.New("-toolchain needs -keys")}
	}
	if *keys && flags.NArg() > 0 {
		return usageError{errors.New("affected -keys takes no PATH")}
	}
	if !*keys && flags.NArg() == 0 {
		return usageError{errors.New("affected needs at least one PATH")}
	}
	if *keys && *brief {
		return usageError{errors.New("-brief does not apply to -keys")}
	}
	write := func(report affectedReport) error {
		if *brief {
			return writeBriefAffected(out, report)
		}
		return writeDocument(out, "affected", report)
	}
	run, err := common.run()
	if err != nil {
		return err
	}
	named, err := common.roots.named()
	if err != nil {
		return usageError{err}
	}
	chosen, withInputs := false, false
	flags.Visit(func(f *flag.Flag) {
		chosen = chosen || f.Name == "kinds" || f.Name == "deps-kinds"
		withInputs = withInputs || f.Name == "observed" || f.Name == "declared"
	})
	if *keys {
		if named != nil || chosen {
			return usageError{errors.New("-keys needs one root and no -kinds or -deps-kinds")}
		}
		var inputs compose.TestInputs
		if withInputs {
			given, err := testInputs(*observed, *declared)
			if err != nil {
				return err
			}
			inputs = *given
		}
		return affectedKeys(ctx, run.root, compose.UnitKeyOptions{Inputs: inputs, GoConfig: *goConfig, Toolchain: *toolchain}, out)
	}
	if withInputs {
		if named != nil || chosen {
			return usageError{errors.New("-observed and -declared need one root and no -kinds or -deps-kinds")}
		}
		inputs, err := testInputs(*observed, *declared)
		if err != nil {
			return err
		}
		return affectedGo(ctx, run.root, *goConfig, flags.Args(), inputs, write)
	}
	if named == nil && affectedGoPaths(ctx, flags, run.root) {
		return affectedGo(ctx, run.root, *goConfig, flags.Args(), nil, write)
	}
	if *goConfig != "" {
		return usageError{errors.New("-go-config needs PATHs that Go imports and embed patterns answer, one root and no -kinds or -deps-kinds")}
	}
	run.expandGoPackages = run.kinds.Deps && !run.kinds.Links && !run.kinds.Order && slices.Contains(run.kinds.FollowedDepsKinds(), "import")
	loaded, err := loadGraph(ctx, run)
	if err != nil {
		return err
	}
	repo, err := openTreeRoot(run.root)
	if err != nil {
		return err
	}
	defer repo.Close()
	roles := affectedRoles(ctx, repo)
	b, tree := loaded.build, loaded.tree
	answer, err := compose.ComputeAffected(b, flags.Args(), roles)
	if err != nil {
		return inputUsage(err)
	}
	report := affectedReport{
		SchemaVersion: schemaVersion, Kinds: run.kinds.Names(), DepsKinds: run.kinds.FollowedDepsKinds(),
		Affected: answer, Trusted: b.Trusted(), FilesRead: tree.FilesRead, Skipped: tree.Skipped,
	}
	if report.Trusted == nil {
		report.Trusted = []string{}
	}
	if err := write(report); err != nil {
		return err
	}
	return graphExit(ctx, b, tree.Skipped, answer.Changed...)
}

// declaredLimit bounds the declaration file.
const declaredLimit = 1 << 20

func testInputs(observed, declared string) (*compose.TestInputs, error) {
	inputs := &compose.TestInputs{ObservedDir: observed}
	if declared == "" {
		if observed == "" {
			return nil, usageError{errors.New("-observed and -declared need a name")}
		}
		return inputs, nil
	}
	f, err := os.Open(declared)
	if err != nil {
		return nil, inputUsage(compose.InputError{Err: errors.New("cannot open the -declared file")})
	}
	defer f.Close()
	inputs.Declared, err = io.ReadAll(io.LimitReader(f, declaredLimit+1))
	if err != nil || len(inputs.Declared) > declaredLimit {
		return nil, inputUsage(compose.InputError{Err: errors.New("cannot read the -declared file within 1 MiB")})
	}
	return inputs, nil
}

func affectedRoles(ctx context.Context, repo *os.Root) []view.FileRole {
	limits := treeLimits(ctx)
	return view.ClassifyFiles(ctx, repo.FS(), view.TreeOptions{
		MaxEntries: limits.entries, MaxFiles: limits.files, MaxBytes: limits.bytes,
		MaxFileBytes: limits.fileBytes, Timeout: limits.timeout(),
	}).Files
}

// affectedGoPaths says written imports and embed patterns answer the PATHs:
// each is a Go file the go command builds or a file a go:embed pattern matches,
// and no flag asks for other arcs. A testdata file can be read at run time, so
// by its name alone it is neither.
func affectedGoPaths(ctx context.Context, flags *flag.FlagSet, root string) bool {
	chosen := false
	flags.Visit(func(f *flag.Flag) { chosen = chosen || f.Name == "kinds" || f.Name == "deps-kinds" })
	if chosen {
		return false
	}
	var others []string
	for _, p := range flags.Args() {
		// A colon or a hash can make the PATH a node id.
		if !fs.ValidPath(p) || strings.ContainsAny(p, ":#") {
			return false
		}
		if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(p))); err == nil && info.IsDir() {
			return false
		}
		built := strings.HasSuffix(p, ".go")
		for _, name := range strings.Split(p, "/") {
			built = built && name != "testdata" && !strings.HasPrefix(name, "_") && !strings.HasPrefix(name, ".")
		}
		if !built {
			others = append(others, p)
		}
	}
	if len(others) == 0 {
		return true
	}
	repo, err := os.OpenRoot(root)
	if err != nil {
		return false
	}
	defer repo.Close()
	ctx, cancel := context.WithTimeout(ctx, treeLimits(ctx).timeout())
	defer cancel()
	// What cannot be matched keeps the graph answer, which reports its own gaps.
	matched, err := compose.GoEmbeddedPaths(ctx, repo, others, compose.Limits{Bytes: treeLimits(ctx).bytes})
	return err == nil && !slices.ContainsFunc(others, func(p string) bool { return !slices.Contains(matched, p) })
}

func affectedGo(ctx context.Context, root, goConfig string, paths []string, inputs *compose.TestInputs, write func(affectedReport) error) error {
	repo, err := os.OpenRoot(root)
	if err != nil {
		return errors.New("cannot open the graph root")
	}
	defer repo.Close()
	ctx, cancel := context.WithTimeout(ctx, treeLimits(ctx).timeout())
	defer cancel()
	limits := treeLimits(ctx)
	var answer compose.AffectedGo
	roles, bounds := affectedRoles(ctx, repo), compose.Limits{Entries: limits.entries, Files: limits.files, Bytes: limits.bytes}
	if inputs == nil {
		answer, err = compose.AffectedGoBuild(ctx, repo, goConfig, paths, roles, bounds)
	} else {
		answer, err = compose.AffectedGoWithTestInputs(ctx, repo, goConfig, paths, roles, *inputs, bounds)
	}
	if err != nil {
		return inputUsage(err)
	}
	if err := write(affectedReport{
		SchemaVersion: schemaVersion, Kinds: []string{"deps"}, DepsKinds: []string{"import"},
		Affected: answer.Affected, GoPackages: answer.GoPackages, NotInTree: answer.NotInTree,
		GoConfig: answer.GoConfig, OutsideBuild: answer.OutsideBuild,
		TestInputs: answer.TestInputs,
		Trusted:    []string{}, FilesRead: answer.FilesRead, Skipped: answer.Skipped,
	}); err != nil {
		return err
	}
	if len(answer.Unread) > 0 {
		return fmt.Errorf("%s was not read; see skipped paths%s", answer.Unread[0], stoppedBy(ctx, answer.Skipped))
	}
	return treeReadExit(ctx, answer.Skipped, "graph tree read incomplete; see skipped paths")
}

type affectedKeysReport struct {
	SchemaVersion int               `json:"schema_version"`
	GoConfig      string            `json:"go_config,omitzero"`
	Units         []compose.UnitKey `json:"units"`
	// Present when the test folders are not all known.
	UnitsUnknown string     `json:"units_unknown,omitzero"`
	FilesRead    int        `json:"files_read"`
	Skipped      []linkSkip `json:"skipped"`
}

func affectedKeys(ctx context.Context, root string, opts compose.UnitKeyOptions, out io.Writer) error {
	repo, err := os.OpenRoot(root)
	if err != nil {
		return errors.New("cannot open the graph root")
	}
	defer repo.Close()
	identity, err := readerIdentity(map[string]string{"verb": "affected -keys"})
	if err != nil {
		return err
	}
	// A build that names no released code gives no digest.
	opts.Reader = identity.Digest
	ctx, cancel := context.WithTimeout(ctx, treeLimits(ctx).timeout())
	defer cancel()
	limits := treeLimits(ctx)
	answer, err := compose.ComputeUnitKeys(ctx, repo, opts, compose.Limits{Entries: limits.entries, Files: limits.files, Bytes: limits.bytes})
	if err != nil {
		return inputUsage(err)
	}
	if err := writeDocument(out, "affected-keys", affectedKeysReport{
		SchemaVersion: schemaVersion, GoConfig: opts.GoConfig, Units: answer.Units,
		UnitsUnknown: answer.UnitsUnknown, FilesRead: answer.FilesRead, Skipped: answer.Skipped,
	}); err != nil {
		return err
	}
	return treeReadExit(ctx, answer.Skipped, "graph tree read incomplete; see skipped paths")
}
