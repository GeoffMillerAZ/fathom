package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps/boundaries"
)

const boundariesUsage = `usage:
  fathom-lang boundaries --rules FILE [--root DIR] [--strict]
                         [--trust-unmeasured ID] [--sarif] [PATH...]

Evaluate direct imports. A schema_version 2 rule may use deny_reachable
(provisional) to deny a target through any chain of imports: the whole tree is
then read, "chains" holds one shortest chain per violating file, and
"undecided" lists the files with no chain whose walk is incomplete. PATHs are repository-relative slash paths. With no
PATHs, discover governed files below --root (default the working directory).
Print JSON to stdout and one line per finding to stderr. Exit 1 for violations
or failed reads, and with --strict also for unverified rules. Misuse exits 2.
With --sarif (provisional) print SARIF 2.1.0 instead of JSON, unknowns as kind "open".
`

var errBoundaryFindings = errors.New("boundary findings requested a nonzero exit")

func cmdBoundaries(ctx context.Context, args []string, out, errw io.Writer) error {
	flags := flag.NewFlagSet("boundaries", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	rulesFile := flags.String("rules", "", "boundary rules JSON document")
	root := flags.String("root", ".", "repository root")
	strict := flags.Bool("strict", false, "fail on unverified rules")
	trust := flags.String("trust-unmeasured", "", "unmeasured dialect ID to trust")
	sarif := flags.Bool("sarif", false, "print SARIF 2.1.0 instead of JSON")
	cache := treeCacheFlag(flags)
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			if _, err := fmt.Fprint(out, boundariesUsage); err != nil {
				return errors.New("cannot write boundary usage")
			}
			return nil
		}
		return usageError{errors.New("invalid boundaries flags; see fathom-lang boundaries -h")}
	}
	ctx, cacheErr := cache(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	if *rulesFile == "" {
		return usageError{errors.New("boundaries requires --rules")}
	}
	rules, rulesDigest, err := readBoundaryRules(*rulesFile)
	if err != nil {
		return err
	}
	var opts []deps.Option
	if *trust != "" {
		opts = append(opts, deps.TrustUnmeasured(*trust))
	}
	reader, err := deps.New(opts...)
	if err != nil {
		return usageError{err}
	}
	var reading provenanceRead
	if *sarif {
		reading = beginProvenance(ctx, provenanceSource{name: "root", dir: *root})
	}
	repo, err := os.OpenRoot(*root)
	if err != nil {
		return errors.New("cannot open boundary root")
	}
	defer repo.Close()

	names := flags.Args()
	var unsafe []string
	if len(names) == 0 {
		names, unsafe, err = discoverBoundaryFiles(ctx, repo.FS(), rules)
		if err != nil {
			return err
		}
	}
	var files []deps.FileDeps
	var readErr error
	if len(names) != 0 {
		inputs := make([]deps.Input, 0, len(names))
		for _, name := range names {
			inputs = append(inputs, deps.Input{Path: name})
		}
		files, readErr = reader.ReadFiles(ctx, repo.FS(), inputs)
		if errors.Is(readErr, deps.ErrInput) {
			return usageError{readErr}
		}
		// On cancellation ReadFiles returns a sorted prefix. Account for the
		// unread suffix so completed files cannot make that rule look clean.
		if len(files) < len(names) {
			ordered := slices.Clone(names)
			slices.Sort(ordered)
			for _, name := range ordered[len(files):] {
				files = append(files, deps.FileDeps{Path: name})
			}
		}
	}
	// A governed file the evidence contract cannot name is not read, but it
	// stays in the evaluation, which reports its scope unverified.
	for _, name := range unsafe {
		files = append(files, deps.FileDeps{Path: name})
	}
	results := boundaries.EvaluateBoundaries(rules, boundaryEvidence(files))
	if rules.Reachable() {
		reached, err := evaluateReachableRules(ctx, rules, *root, *trust, flags.Args(), errw)
		if err != nil {
			return err
		}
		for _, result := range reached {
			at := slices.IndexFunc(results, func(r boundaries.Result) bool { return r.ID == result.ID })
			results[at] = result
		}
	}
	doc := struct {
		SchemaVersion int                 `json:"schema_version"`
		Rules         []boundaries.Result `json:"rules"`
	}{schemaVersion, results}
	if *sarif {
		header, err := reading.finishWithOptions(ctx, flags, map[string]string{"rules_sha256": rulesDigest})
		if err != nil {
			return err
		}
		if err := writeVerbSARIF(out, "boundaries", header, boundarySARIF(results)); err != nil {
			return errors.New("cannot write boundary SARIF")
		}
	} else if err := writeDocument(out, "boundaries", doc); err != nil {
		return errors.New("cannot write boundary JSON")
	}
	failed := false
	for _, result := range results {
		if err := writeBoundaryFindings(errw, result, len(unsafe)); err != nil {
			return errors.New("cannot write boundary findings")
		}
		failed = failed || result.Verdict == boundaries.VerdictViolated ||
			(*strict && result.Verdict == boundaries.VerdictUnverified)
	}
	if readErr != nil {
		return readErr
	}
	if failed {
		return errBoundaryFindings
	}
	return nil
}

func readBoundaryRules(file string) (boundaries.Rules, string, error) {
	src, err := os.Open(file)
	if err != nil {
		return boundaries.Rules{}, "", fmt.Errorf("cannot open boundary rules: %w", err)
	}
	defer src.Close()
	// Name exactly the bytes accepted by the bounded parser, even for
	// rules outside the source tree or a file replaced after parsing.
	sum := sha256.New()
	rules, err := boundaries.ParseRules(io.TeeReader(src, sum))
	if errors.Is(err, boundaries.ErrRules) {
		return boundaries.Rules{}, "", usageError{err}
	}
	return rules, fmt.Sprintf("%x", sum.Sum(nil)), err
}

func discoverBoundaryFiles(ctx context.Context, repo fs.FS, rules boundaries.Rules) (names, unsafe []string, err error) {
	err = fs.WalkDir(repo, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return errors.New("cannot walk boundary root")
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if name == ".git" && entry.IsDir() {
			return fs.SkipDir
		}
		if name == ".git" || entry.IsDir() {
			return nil
		}
		switch {
		case rules.Governs(name):
			names = append(names, name)
		case !pathGrammar.Governs(name):
			// A name outside the path grammar is never matched against
			// rule globs: any rule might select it, so it is kept unread,
			// whatever its type, as a governed safe name would be read.
			unsafe = append(unsafe, name)
		}
		return nil
	})
	return names, unsafe, err
}

// pathGrammar selects every name inside the dependency path grammar, so its
// Governs reports grammar membership with the library's own check.
var pathGrammar = func() boundaries.Rules {
	rules, err := boundaries.ParseRules(strings.NewReader(
		`{"schema_version":1,"rules":[{"id":"grammar","from":["**"],"deny":["**"],"reason":"Path grammar."}]}`))
	if err != nil {
		panic(err)
	}
	return rules
}()

func writeBoundaryFindings(out io.Writer, result boundaries.Result, unread int) error {
	for _, edge := range result.Violations {
		if _, err := fmt.Fprintf(out, "%s: violated %s:%d -> %s\n", result.ID, edge.From, edge.Line, edge.To); err != nil {
			return err
		}
	}
	for _, chain := range result.Chains {
		if _, err := fmt.Fprintf(out, "%s: violated %s\n", result.ID, chainText(chain)); err != nil {
			return err
		}
	}
	for _, name := range result.Undecided {
		if _, err := fmt.Fprintf(out, "%s: undecided %s\n", result.ID, name); err != nil {
			return err
		}
	}
	for _, file := range result.Unverified {
		note := ""
		if file.Path == "***" && unread > 0 {
			noun := "files"
			if unread == 1 {
				noun = "file"
			}
			note = fmt.Sprintf(" (%d %s named outside the path grammar, not read)", unread, noun)
		}
		if _, err := fmt.Fprintf(out, "%s: unverified %s%s\n", result.ID, file.Path, note); err != nil {
			return err
		}
	}
	if result.MatchedFiles == 0 {
		_, err := fmt.Fprintf(out, "%s: unverified (no governed files in scope)\n", result.ID)
		return err
	}
	return nil
}

// boundaryEvidence hands a Node runtime arc to the boundary rules as an
// external one. The rules take runtime arcs from Go only, and would drop it.
func boundaryEvidence(files []deps.FileDeps) []deps.FileDeps {
	out := slices.Clone(files)
	for i := range out {
		if out[i].Dialect != "javascript" && out[i].Dialect != "typescript" {
			continue
		}
		out[i].Edges = slices.Clone(out[i].Edges)
		for j, edge := range out[i].Edges {
			if edge.Resolution == deps.ResolvedRuntime && strings.HasPrefix(edge.To, "node:") &&
				(edge.Provenance == deps.ProvenanceBuiltin || edge.Provenance == deps.ProvenanceDeclared) {
				out[i].Edges[j].Resolution = deps.ResolvedExternal
			}
		}
	}
	return out
}
