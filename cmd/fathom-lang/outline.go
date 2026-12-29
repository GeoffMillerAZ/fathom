package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/supervise"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// outlineFile is one entry of outline's JSON output, built by pkg/lang/view.
type outlineFile = view.OutlineFile

// cmdOutline prints the shape of each PATH: its symbols nested by span containment, as text or JSON. It reads on
// extract's read path (supervised unless -in-process) and adds no text the read does not carry.
func cmdOutline(ctx context.Context, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("outline", flag.ContinueOnError)
	root := fs.String("root", ".", "directory the PATH arguments are relative to")
	format := fs.String("format", "text", "output form: text or json")
	maxNodes := fs.Int("max-nodes", 0, "the most nodes one file's outline holds, deepest level dropped first; 0 means no limit")
	deadline := fs.Duration("deadline", lang.DefaultReadDeadline, "the time one file's read may take; it may only be lowered")
	moduleSize := moduleFlag(fs)
	maxMemory := fs.String("max-memory", defaultMaxMemory, "the memory the supervised child may hold, such as 512MiB or 4GiB")
	inProcess := fs.Bool("in-process", false, "read in this process, with no supervised child")
	skeleton := fs.Bool("skeleton", false, "text form with each node's doc span (doc=FIRST-LAST, doc=- when none or unknown) and the dialect's docspan state; the doc span is positions only, never comment text")
	if err := fs.Parse(args); err != nil {
		return parseError(err)
	}
	if *format != "text" && *format != "json" {
		return usageError{fmt.Errorf("-format %q: want text or json", *format)}
	}
	if *skeleton && *format == "json" {
		return usageError{errors.New("-skeleton prints text: the JSON form always carries doc_line and doc_end_line")}
	}
	if *maxNodes < 0 {
		return usageError{fmt.Errorf("-max-nodes %d must be 0 or more", *maxNodes)}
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
		return usageError{errors.New("outline needs at least one PATH")}
	}
	rootAbs, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	cfg := readConfig{deadline: *deadline, results: treeResultCache(ctx)}
	var files []fileResult
	var unreadable bool
	if tree := supervise.OverlayTree(ctx); tree != nil {
		files, unreadable, err = extractOverlay(ctx, cfg, tree, rootAbs, memory, *inProcess, fs.Args())
	} else if *inProcess {
		files, unreadable, err = extractInProcess(ctx, cfg, rootAbs, nil, fs.Args())
	} else {
		ctx, stop := supervisedInterrupt(ctx)
		files, unreadable, err = extractSupervised(ctx, cfg, rootAbs, "", memory, nil, fs.Args())
		stop()
	}
	if err != nil {
		return err
	}
	opts := view.OutlineOptions{MaxNodes: *maxNodes}
	var states map[string]string // dialect -> docspan state, for -skeleton
	if *skeleton {
		if states, err = docSpanStates(); err != nil {
			return err
		}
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
	entries := make([]outlineFile, 0, len(files))
	for _, f := range files {
		k := keyed[f.Path]
		if k.result != nil {
			f.Result = k.result
		}
		o := opts
		if f.Result != nil {
			o.DocSpan = states[f.Result.Dialect]
		}
		e := view.OutlineEntry(f.Path, f.Error, f.Result, o)
		if e.Outline != nil {
			e.Outline.Reason = k.reason
		}
		entries = append(entries, e)
	}
	if *format == "json" {
		err = writeDocument(out, "outline", view.NewOutlineReport(entries))
	} else {
		err = writeOutlineText(out, entries, *skeleton)
	}
	if err != nil {
		return err
	}
	if unreadable {
		return errUnreadable
	}
	return nil
}

// writeOutlineText prints each file's text form in order. A file that could not be read prints one line with its
// error and no nodes.
func writeOutlineText(out io.Writer, entries []outlineFile, skeleton bool) error {
	for _, e := range entries {
		var err error
		if e.Outline != nil {
			text := e.Outline.Text()
			if skeleton {
				text = e.Outline.SkeletonText()
			}
			_, err = io.WriteString(out, text)
		} else {
			_, err = fmt.Fprintf(out, "# %s error=%s\n", e.Path, e.Error)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// docSpanStates is the docspan fact state of every dialect of the embedded capability matrix, so a doc=- of a
// skeleton says whether the dialect is measured.
func docSpanStates() (map[string]string, error) {
	r, err := lang.New()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	states := map[string]string{}
	for _, d := range r.CapabilityMatrix().Dialects {
		for _, c := range d.Capabilities {
			if c.Name == "docspan" {
				states[d.ID] = c.State
			}
		}
	}
	return states, nil
}
