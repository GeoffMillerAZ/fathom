package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/langroute"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

type checkObservation struct {
	Checked          bool               `json:"checked"`
	CheckState       string             `json:"check_state"`
	Advisory         bool               `json:"advisory,omitempty"`
	Reason           string             `json:"reason,omitempty"`
	Dialect          string             `json:"dialect"`
	Clean            bool               `json:"clean"`
	SyntaxErrorCount int                `json:"syntax_error_count"`
	SyntaxErrors     []lang.SyntaxError `json:"syntax_errors"`
	Incomplete       bool               `json:"incomplete"`
	Structure        *lang.Structure    `json:"structure,omitempty"`
}

type checkFile struct {
	Path  string `json:"path"`
	Error string `json:"error"`
	checkObservation
}

type checkChildResult struct {
	Observation checkObservation `json:"observation"`
	Abandoned   bool             `json:"abandoned"`
}

var errCheckFindings = errors.New("syntax check found a file that is not clean")

func cmdCheck(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	cache := treeCacheFlag(fs)
	root := fs.String("root", ".", "directory the PATH arguments are relative to")
	strict := fs.Bool("strict", false, "exit 1 for findings in a proven dialect")
	child := fs.Bool("supervised-child", false, "run as the supervised child (internal)")
	if err := fs.Parse(args); err != nil {
		return parseError(err)
	}
	if !*child && fs.NArg() == 0 {
		return usageError{errors.New("check needs at least one PATH")}
	}
	rootAbs, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	memory, err := parseSize(defaultMaxMemory)
	if err != nil {
		return err
	}
	ctx, err = cache(ctx)
	if err != nil {
		return err
	}
	if *child {
		return runCheckChild(ctx, rootAbs, memory, in, unredacted(out))
	}
	// The interrupt handler covers the read only and ends before the output is
	// written, so an interrupt keeps the completed rows and a blocked write
	// keeps the default signal (the supervised-read contract, LX-4c).
	readCtx, stop := supervisedInterrupt(ctx)
	files, unreadable, err := superviseAll(readCtx, &supervisor[*checkChildResult]{
		root: rootAbs, deadline: lang.DefaultReadDeadline, memory: memory, task: checkTask(treeResultCache(ctx)),
	}, fs.Args())
	stop()
	if err != nil {
		return err
	}
	rows := make([]checkFile, len(files))
	dirty := false
	for i, f := range files {
		observation := checkObservation{CheckState: "unmeasured", SyntaxErrors: []lang.SyntaxError{}, Incomplete: true}
		if f.Result != nil {
			observation = f.Result.Observation
		}
		dirty = dirty || observation.strictFinding()
		rows[i] = checkFile{Path: f.Path, Error: f.Error, checkObservation: observation}
	}
	if err := writeDocument(out, "check", struct {
		SchemaVersion int         `json:"schema_version"`
		Files         []checkFile `json:"files"`
	}{schemaVersion, rows}); err != nil {
		return err
	}
	if unreadable {
		return errUnreadable
	}
	if *strict && dirty {
		return errCheckFindings
	}
	return nil
}

func checkTask(cache string) task[*checkChildResult] {
	return task[*checkChildResult]{
		childArgs: func(root string, _ uint64) []string {
			args := []string{"check", "-supervised-child", "-root", root}
			if cache != "" {
				args = append(args, "-result-cache", cache)
			}
			return args
		},
		killed: func(path, _ string) entry[*checkChildResult] {
			return entry[*checkChildResult]{Path: path}
		},
		abandoned: func(f entry[*checkChildResult]) bool {
			return f.Result != nil && f.Result.Abandoned
		},
		shown: func(root, path string) string {
			_, shown, _ := resolvePath(root, path)
			return shown
		},
	}
}

func runCheckChild(ctx context.Context, root string, memory uint64, in io.Reader, out io.Writer) error {
	return serveChild(ctx, memory, in, out, func(header childHeader) (
		func(context.Context, string) (entry[*checkChildResult], error), func(), error,
	) {
		r, err := lang.New()
		if err != nil {
			return nil, nil, err
		}
		checks := checkCapabilities(r)
		read := func(ctx context.Context, path string) (entry[*checkChildResult], error) {
			f, src, err := readOneSource(ctx, r, root, header.Siblings, path)
			row := entry[*checkChildResult]{Path: f.Path, Error: f.Error}
			if f.Result != nil {
				observation := observeSyntax(*f.Result, checks[f.Result.Dialect])
				recycle := abandoned(f)
				if err == nil && !recycle {
					var terr error
					observation, recycle, terr = checkSecondReading(lang.WithResultCache(ctx, nil), r, root, path, src, *f.Result, observation)
					if terr != nil {
						return row, terr
					}
				}
				row.Result = &checkChildResult{Observation: observation, Abandoned: recycle}
			}
			return row, err
		}
		return read, func() { r.Close() }, nil
	})
}

// checkCapabilities maps each dialect to its check capability in the reader's
// matrix. The check verb and the review's syntax section read the same map.
func checkCapabilities(r *lang.Reader) map[string]lang.FactCapability {
	checks := make(map[string]lang.FactCapability)
	for _, dialect := range r.CapabilityMatrix().Dialects {
		for _, fact := range dialect.Capabilities {
			if fact.Name == "check" {
				checks[dialect.ID] = fact
			}
		}
	}
	return checks
}

// checkSecondReading is the check verb's tree-context step for a file whose
// first reading was not abandoned: it reads the file again with the markers
// its path can hold and returns the observation the verb reports and whether
// the child must be recycled. The review's syntax section calls it for the
// sides of a file it would list, so E3 has no second implementation of the
// verdict (N43e-D3).
func checkSecondReading(ctx context.Context, r *lang.Reader, root, path string, src []byte, alone lang.Result,
	observation checkObservation) (checkObservation, bool, error) {
	tree, operational, err := treeDependent(ctx, r, root, path, src, alone)
	if err != nil {
		return observation, false, err
	}
	switch {
	case tree:
		observation = unobservedTree(alone)
	case operational:
		// The second reading did not finish. That says nothing about the tree:
		// the file keeps its first observation, read as incomplete.
		observation = undecidedTree(observation)
	}
	// A second reading that was abandoned leaves a parser running in the child,
	// whichever way the file reads.
	return observation, operational, nil
}

func (o checkObservation) strictFinding() bool {
	return o.CheckState == "proven" && !o.Clean
}

func observeSyntax(r lang.Result, capability lang.FactCapability) checkObservation {
	state := capability.State
	if state == "" {
		state = "unmeasured"
	}
	reason := ""
	if state == "ceiling" && strings.HasPrefix(capability.Reason, "grammar-false-alarms:") {
		reason = "grammar-false-alarms"
	}
	checked := r.Skipped == "" && r.SyntaxErrors != nil && state != "ceiling"
	incomplete := r.Incomplete && !onlyShellFunctionsUnknown(r) || !checked
	clean := !incomplete && r.SyntaxErrorCount == 0 && r.Structure == nil
	positions := r.SyntaxErrors
	if positions == nil {
		positions = []lang.SyntaxError{}
	}
	count := r.SyntaxErrorCount
	if state == "ceiling" {
		// LX-53b N-D2: a withheld dialect's count is no syntax finding. The
		// verb states none and prints a count of zero.
		count = 0
	}
	return checkObservation{
		Checked: checked, CheckState: state, Advisory: state != "proven" && !clean, Reason: reason,
		Dialect: r.Dialect, Clean: clean,
		SyntaxErrorCount: count, SyntaxErrors: positions, Incomplete: incomplete, Structure: r.Structure,
	}
}

// onlyShellFunctionsUnknown reports a result that is incomplete for its shell
// function list alone. That gap says nothing about the syntax verdict.
func onlyShellFunctionsUnknown(r lang.Result) bool {
	only := false
	for _, note := range r.Notes {
		switch {
		case strings.HasPrefix(note, "incomplete: shell-functions-unknown "):
			only = true
		case strings.HasPrefix(note, "incomplete: "), strings.HasPrefix(note, "extractor error: "):
			return false
		}
	}
	return only && r.Stop == ""
}

// treeDependent reports whether the file's reading changes when the ancestors
// of its path hold the markers the door's classifier reads (langroute.
// TreeMarkers). The file is read as given, with no siblings, and again with
// every marker. A difference in dialect, skip reason or syntax verdict means
// the file alone does not decide the check, whatever its path or root. The
// door's own siblings-empty note reaches the same answer without a second
// reading for the files it names. The second reading uses the bytes the first
// one read, and resolvePath names the same file.
//
// A second reading that ends in a deadline, a busy reader or an abandoned
// parser is an operational outcome, not a verdict. It is reported as
// operational and never compared: a refused reading is not evidence that the
// tree matters.
func treeDependent(ctx context.Context, r *lang.Reader, root, path string, src []byte, alone lang.Result) (tree, operational bool, err error) {
	// CUE and Timoni differ by the tree, and their parse does not: one parser
	// reads both.
	if alone.Skipped == "" && (alone.Dialect == "cue" || alone.Dialect == "timoni") {
		return false, false, nil
	}
	_, shown, classified := resolvePath(root, path)
	again, err := secondRead(ctx, r, lang.File{Path: classified, Src: src, Siblings: langroute.TreeMarkers(classified)})
	if err != nil {
		return false, false, fmt.Errorf("%s: %w", shown, err) // the second reading failed: the file is not decided either way
	}
	if abandoned(fileResult{Result: &again}) {
		return disclosesSiblings(alone), true, nil
	}
	return disclosesSiblings(alone) || syntaxVerdict(alone) != syntaxVerdict(again), false, nil
}

// secondRead is the tree-context reading. It is a test seam, the reader's own Extract in the command, so a test
// can make only the second reading pass its deadline.
var secondRead = func(ctx context.Context, r *lang.Reader, f lang.File) (lang.Result, error) {
	return r.Extract(ctx, f)
}

// siblingsEmptyNote is the door's own disclosure that a file's classification
// reads sibling paths (chart, role or module roots) and none were given. A
// file the door says that of is not decided by the file alone, even when the
// two readings agree. CUE and Timoni are the exception (treeDependent).
const siblingsEmptyNote = "siblings-empty:"

func disclosesSiblings(r lang.Result) bool {
	for _, note := range r.Notes {
		if strings.HasPrefix(note, siblingsEmptyNote) {
			return true
		}
	}
	return false
}

// syntaxVerdict is what a check reads from a Result: the dialect, whether the
// file was skipped, whether a syntax check completed and what it found.
type verdict struct {
	dialect, skipped string
	checked          bool
	count, shown     int
	incomplete       bool
}

func syntaxVerdict(r lang.Result) verdict {
	return verdict{r.Dialect, r.Skipped, r.SyntaxErrors != nil, r.SyntaxErrorCount, len(r.SyntaxErrors), r.Incomplete}
}

// undecidedTree is the row of a file whose second reading was refused: the first
// observation stays, read as incomplete, so no clean verdict and no tree verdict
// is claimed and a proven dirty file still fails -strict.
func undecidedTree(o checkObservation) checkObservation {
	o.Incomplete, o.Clean = true, false
	o.Advisory = o.CheckState != "proven"
	return o
}

// unobservedTree is the row of a file the tree decides: no syntax verdict is
// given from the file alone.
func unobservedTree(r lang.Result) checkObservation {
	return checkObservation{
		CheckState: "unobserved", Reason: "needs-tree-context", Advisory: true,
		Dialect: r.Dialect, SyntaxErrors: []lang.SyntaxError{}, Incomplete: true,
	}
}
