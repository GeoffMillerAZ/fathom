package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/supervise"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// atRequest is one PATH:LINE[-END] argument.
type atRequest struct {
	path       string
	start, end int
}

// atAnswer is one entry of at's output: view.AtAnswer, field for field, and the plain YAML reason.
type atAnswer struct {
	Path      string        `json:"path"`
	Start     int           `json:"start"`
	End       int           `json:"end"`
	Status    view.Status   `json:"status"`
	Enclosing *lang.Symbol  `json:"enclosing"`
	Touched   []lang.Symbol `json:"touched"`
	Complete  bool          `json:"complete"`
	Error     string        `json:"error"`
	// Reason says why a plain YAML file has no key paths (view.PlainYAML), else it is omitted.
	Reason string `json:"reason,omitempty"`
}

// parseAtQuery reads PATH:LINE or PATH:LINE-END. The split is at the last colon.
func parseAtQuery(arg string) (atRequest, error) {
	i := strings.LastIndex(arg, ":")
	if i <= 0 || i == len(arg)-1 {
		return atRequest{}, fmt.Errorf("%q is not PATH:LINE or PATH:LINE-END", arg)
	}
	lines := arg[i+1:]
	if lines[0] == '-' {
		return atRequest{}, fmt.Errorf("%q: line must be 1 or more", arg)
	}
	startText, endText, isRange := strings.Cut(lines, "-")
	start, err := strconv.Atoi(startText)
	if err != nil || startText[0] == '+' {
		return atRequest{}, fmt.Errorf("%q: line %q is not a number", arg, startText)
	}
	if start < 1 {
		return atRequest{}, fmt.Errorf("%q: line must be 1 or more", arg)
	}
	end := start
	if isRange {
		end, err = strconv.Atoi(endText)
		if err != nil || endText[0] == '+' || endText[0] == '-' {
			return atRequest{}, fmt.Errorf("%q: end line %q is not a number", arg, endText)
		}
		if end < start {
			return atRequest{}, fmt.Errorf("%q: end line %d is before start line %d", arg, end, start)
		}
	}
	return atRequest{path: arg[:i], start: start, end: end}, nil
}

// cmdAt answers which symbol holds each PATH:LINE[-END] and which symbols it touches. Each distinct path is read
// once, through extract's read path (supervised unless -in-process), and the queries on it share that read.
func cmdAt(ctx context.Context, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("at", flag.ContinueOnError)
	root := fs.String("root", ".", "directory the PATH parts are relative to")
	deadline := fs.Duration("deadline", lang.DefaultReadDeadline, "the time one file's read may take; it may only be lowered")
	moduleSize := moduleFlag(fs)
	maxMemory := fs.String("max-memory", defaultMaxMemory, "the memory the supervised child may hold, such as 512MiB or 4GiB")
	inProcess := fs.Bool("in-process", false, "read in this process, with no supervised child")
	if err := fs.Parse(args); err != nil {
		return parseError(err)
	}
	if *deadline <= 0 || *deadline > lang.DefaultReadDeadline {
		return usageError{fmt.Errorf("-deadline %v must be above 0 and at most %v", *deadline, lang.DefaultReadDeadline)}
	}
	memory, err := parseSize(*maxMemory)
	if err != nil {
		return usageError{err}
	}
	ctx, err = configureModule(ctx, fs, *moduleSize, memory, *deadline)
	if err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return usageError{errors.New("at needs at least one PATH:LINE[-END]")}
	}
	queries := make([]atRequest, 0, fs.NArg())
	for _, a := range fs.Args() {
		q, err := parseAtQuery(a)
		if err != nil {
			return usageError{err}
		}
		queries = append(queries, q)
	}
	rootAbs, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	// One read per distinct path, in order of first appearance.
	var paths []string
	seen := map[string]bool{}
	for _, q := range queries {
		_, shown, _ := resolvePath(rootAbs, q.path)
		if !seen[shown] {
			seen[shown] = true
			paths = append(paths, q.path)
		}
	}
	cfg := readConfig{deadline: *deadline, results: treeResultCache(ctx)}
	var files []fileResult
	var unreadable bool
	if tree := supervise.OverlayTree(ctx); tree != nil {
		files, unreadable, err = extractOverlay(ctx, cfg, tree, rootAbs, memory, *inProcess, paths)
	} else if *inProcess {
		files, unreadable, err = extractInProcess(ctx, cfg, rootAbs, nil, paths)
	} else {
		ctx, stop := supervisedInterrupt(ctx)
		files, unreadable, err = extractSupervised(ctx, cfg, rootAbs, "", memory, nil, paths)
		stop()
	}
	if err != nil {
		return err
	}
	type read struct {
		ix  *view.Index
		err string
	}
	reads := map[string]read{}
	for _, f := range files {
		r := read{err: f.Error}
		if f.Result != nil {
			r.ix = view.NewIndex(*f.Result)
		}
		reads[f.Path] = r
	}
	candidates := map[string]lang.Result{}
	for _, f := range files {
		if f.Result != nil && keyCandidate(f.Path, *f.Result) {
			candidates[f.Path] = *f.Result
		}
	}
	keyed, err := readYAMLKeys(ctx, cfg, rootAbs, memory, *inProcess, candidates)
	if err != nil {
		return err
	}
	reasons := map[string]string{}
	for p, k := range keyed {
		if reasons[p] = k.reason; k.result != nil {
			reads[p] = read{ix: view.NewIndex(*k.result)}
		}
	}
	answers := make([]atAnswer, 0, len(queries))
	for _, q := range queries {
		_, shown, _ := resolvePath(rootAbs, q.path)
		answer := view.AnswerAt(shown, q.start, q.end, reads[shown].ix, reads[shown].err)
		answers = append(answers, atAnswer{
			Path: answer.Path, Start: answer.Start, End: answer.End, Status: answer.Status, Enclosing: answer.Enclosing,
			Touched: answer.Touched, Complete: answer.Complete, Error: answer.Error, Reason: reasons[shown],
		})
	}
	if err := writeDocument(out, "at", struct {
		SchemaVersion int        `json:"schema_version"`
		Queries       []atAnswer `json:"queries"`
	}{view.NewAtReport(nil).SchemaVersion, answers}); err != nil {
		return err
	}
	if unreadable {
		return errUnreadable
	}
	return nil
}
