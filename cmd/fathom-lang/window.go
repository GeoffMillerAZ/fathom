package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/geoffmilleraz/fathom/internal/readlimit"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/supervise"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// defaultWindowSize is the number of lines of a window when -size is not given.
const defaultWindowSize = 100

// afterWindowRead is a test seam, nil in the command: it runs in the process that reads, after a file's bytes are in
// hand and before they are used, so a test can change the file on disk and show the answer still comes from the bytes.
var afterWindowRead func(path string)

// windowAcquire is a test seam, nil in the command: it runs inside the bounded acquisition of a file, so a test can
// make the acquisition stall and show the deadline ends it.
var windowAcquire func(path string)

// windowReaderOptions is a test seam, nil in the command: it adds reader options (a slow extractor) in the process
// that reads, so a test can make the extraction stall under a controlled clock.
var windowReaderOptions func() []lang.Option

// windowAbandonLimit is the number of abandoned local acquisitions at which window starts no more, as the reader
// refuses new work at GOMAXPROCS abandoned reads. A test seam: a test may lower it.
var windowAbandonLimit = func() int { return runtime.GOMAXPROCS(0) }

// acquireAbandoned counts the local acquisitions that passed their deadline and are still running in this process.
var acquireAbandoned readlimit.Group

func windowOptions(cfg readConfig) []lang.Option {
	opts := cfg.options()
	if windowReaderOptions != nil {
		opts = append(opts, windowReaderOptions()...)
	}
	return opts
}

// windowAnswer is one entry of window's output: view.WindowAnswer, field for field, and the plain YAML reason.
type windowAnswer struct {
	Path  string           `json:"path"`
	Line  int              `json:"line"`
	Size  int              `json:"size"`
	Lines int              `json:"lines"`
	Plan  *view.WindowPlan `json:"plan"`
	Error string           `json:"error"`
	// Reason says why a plain YAML file has no key paths (view.PlainYAML), else it is omitted.
	Reason string `json:"reason,omitempty"`
}

// cmdWindow plans the lines to show around each PATH:LINE: the extent of the largest symbol, doc block included,
// that holds the line and fits -size lines, else -size lines centered on it. Each distinct path is read once
// through extract's read path (supervised unless -in-process), and its lines are counted from the file so a plan
// never runs past the end. Positions only: the file's text is never printed.
func cmdWindow(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	fs := flag.NewFlagSet("window", flag.ContinueOnError)
	cache := treeCacheFlag(fs)
	root := fs.String("root", ".", "directory the PATH parts are relative to")
	size := fs.Int("size", defaultWindowSize, "the most lines one window holds")
	deadline := fs.Duration("deadline", lang.DefaultReadDeadline, "the time one file's read may take; it may only be lowered")
	moduleSize := moduleFlag(fs)
	maxMemory := fs.String("max-memory", defaultMaxMemory, "the memory the supervised child may hold, such as 512MiB or 4GiB")
	inProcess := fs.Bool("in-process", false, "read in this process, with no supervised child")
	child := fs.Bool("supervised-child", false, "run as the supervised child: read the batch from standard input (internal)")
	sent := fs.Bool(sentFlag, false, "with -supervised-child: the parent sends each source (internal)")
	segment := fs.Bool("segment", false, "with -supervised-child, answer segment's reads (internal)")
	yamlKeys := fs.Bool("yaml-keys", false, "with -supervised-child, read the key paths of plain YAML (internal)")
	positional, err := parseFlagsAnywhere(fs, args)
	if err != nil {
		return err
	}
	ctx, cacheErr := cache(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	if *size < 1 {
		return usageError{fmt.Errorf("-size %d must be 1 or more", *size)}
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
	if *child {
		return runWindowChild(ctx, readConfig{deadline: *deadline, segment: *segment, yamlKeys: *yamlKeys}, *root, memory, *sent, in, unredacted(out))
	}
	if len(positional) == 0 {
		return usageError{errors.New("window needs at least one PATH:LINE")}
	}
	queries := make([]atRequest, 0, len(positional))
	for _, a := range positional {
		q, err := parseAtQuery(a)
		if err != nil {
			return usageError{err}
		}
		if q.end != q.start || strings.Contains(a[strings.LastIndex(a, ":")+1:], "-") {
			return usageError{fmt.Errorf("%q: window takes PATH:LINE, not a range", a)}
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
	var files []windowEntry
	var unreadable bool
	if tree := supervise.OverlayTree(ctx); tree != nil {
		files, unreadable, err = windowOverlay(ctx, cfg, tree, rootAbs, memory, *inProcess, paths)
	} else if *inProcess {
		files, unreadable, err = windowInProcess(ctx, cfg, rootAbs, paths)
	} else {
		files, unreadable, err = windowSupervised(ctx, cfg, rootAbs, memory, paths)
	}
	if err != nil {
		return err
	}
	type read struct {
		ix    *view.Index
		lines int
		err   string
	}
	reads := map[string]read{}
	for _, f := range files {
		r := read{err: f.Error}
		if f.Result != nil && f.Result.Result != nil {
			r.ix, r.lines = view.NewIndex(*f.Result.Result), f.Result.Lines
		}
		reads[f.Path] = r
	}
	candidates := map[string]lang.Result{}
	for _, f := range files {
		if f.Result != nil && f.Result.Result != nil && keyCandidate(f.Path, *f.Result.Result) {
			candidates[f.Path] = *f.Result.Result
		}
	}
	keyed, err := readYAMLKeys(ctx, cfg, rootAbs, memory, *inProcess, candidates)
	if err != nil {
		return err
	}
	reasons := map[string]string{}
	for p, k := range keyed {
		if reasons[p] = k.reason; k.result != nil {
			lines := k.lines
			if lines == 0 {
				lines = reads[p].lines
			}
			reads[p] = read{ix: view.NewIndex(*k.result), lines: lines}
		}
	}
	answers := make([]windowAnswer, 0, len(queries))
	for _, q := range queries {
		_, shown, _ := resolvePath(rootAbs, q.path)
		r := reads[shown]
		a := view.AnswerWindow(shown, q.start, *size, r.lines, r.ix, r.err)
		answers = append(answers, windowAnswer{
			Path: a.Path, Line: a.Line, Size: a.Size, Lines: a.Lines, Plan: a.Plan, Error: a.Error, Reason: reasons[shown],
		})
	}
	for _, a := range answers {
		unreadable = unreadable || a.Error != ""
	}
	if err := writeDocument(out, "window", struct {
		SchemaVersion int            `json:"schema_version"`
		Queries       []windowAnswer `json:"queries"`
	}{view.NewWindowReport(nil).SchemaVersion, answers}); err != nil {
		return err
	}
	if unreadable {
		return errUnreadable
	}
	return nil
}

// windowRead is what a window read hands back for one file: the Result and the number of lines of the very bytes
// it was extracted from, so a file that changes on disk never gives a count for another version.
type windowRead struct {
	Result *lang.Result `json:"result"`
	Lines  int          `json:"lines"`
	// Segment is set only for segment, from the same bytes.
	Segment *view.Segmentation `json:"segment,omitempty"`
}

type windowEntry = entry[*windowRead]

// countLines is the number of lines of src: its newlines, plus one for a last line with no newline.
func countLines(src []byte) int {
	n := bytes.Count(src, []byte{'\n'})
	if len(src) > 0 && src[len(src)-1] != '\n' {
		n++
	}
	return n
}

// readRegular reads the regular file at path, at most limit bytes. A nonregular input (a FIFO, a device) is refused
// by the mode of the opened descriptor (opened without blocking on unix), since reading it may never return; a file over limit is refused, not truncated.
func readRegular(path string, limit int) ([]byte, error) {
	f, err := openForRead(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil {
		return nil, err
	} else if !fi.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	src, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(src) > limit {
		return nil, fmt.Errorf("file is larger than the %d-byte read limit", limit)
	}
	return src, nil
}

// readWindowOne reads one PATH for window: the bytes once, bounded by the read deadline and the size limit, then
// the line count and the extraction from those bytes. A file that cannot be read is an entry of its own; the error
// returned is only for a cancelled run.
func readWindowOne(ctx context.Context, r *lang.Reader, rootAbs string, deadline time.Duration, p string, derive ...func(string, []byte, *windowRead)) (windowEntry, error) {
	return readWindowFrom(ctx, r, rootAbs, deadline, p, func(readPath string) ([]byte, error) {
		// Only segment derives. window keeps reading what at reads.
		if len(derive) > 0 {
			if err := refuseLinkOut(rootAbs, readPath); err != nil {
				return nil, err
			}
		}
		return readRegular(readPath, lang.DefaultMaxFileBytes)
	}, derive...)
}

// readWindowFrom is readWindowOne over the bytes load gives.
func readWindowFrom(ctx context.Context, r *lang.Reader, rootAbs string, deadline time.Duration, p string, load func(string) ([]byte, error), derive ...func(string, []byte, *windowRead)) (windowEntry, error) {
	readPath, shown, classified := resolvePath(rootAbs, p)
	if beforeRead != nil {
		beforeRead(shown)
	}
	start := time.Now()
	if acquireAbandoned.Saturated(windowAbandonLimit()) {
		return windowEntry{Path: shown, Error: fmt.Sprintf("read-busy: %d acquisitions past the %v deadline are still running, so this read was not started", acquireAbandoned.Abandoned(), deadline)}, nil
	}
	src, out, err := readlimit.Run(ctx, &acquireAbandoned, deadline, func() ([]byte, error) {
		if windowAcquire != nil {
			windowAcquire(shown)
		}
		return load(readPath)
	})
	switch {
	case out == readlimit.Canceled:
		return windowEntry{}, fmt.Errorf("%s: %w", shown, err)
	case out == readlimit.DeadlineExceeded:
		return windowEntry{Path: shown, Error: fmt.Sprintf("read-deadline: reading the file passed its %v deadline", deadline)}, nil
	case err != nil:
		return windowEntry{Path: shown, Error: publicRead(rootAbs, err)}, nil
	}
	if afterWindowRead != nil {
		afterWindowRead(readPath)
	}
	// One deadline covers the acquisition and the extraction of a file: the extraction gets what is left.
	exCtx := ctx
	if deadline > 0 {
		left := deadline - time.Since(start)
		if left <= 0 {
			return windowEntry{Path: shown, Error: fmt.Sprintf("read-deadline: reading the file passed its %v deadline", deadline)}, nil
		}
		var cancel context.CancelFunc
		exCtx, cancel = context.WithTimeout(ctx, left)
		defer cancel()
	}
	got, err := r.Extract(exCtx, lang.File{Path: classified, Src: src})
	if err == nil && got.Skipped == lang.SkipBusy {
		// The reader holds GOMAXPROCS abandoned extractions: this file was acquired but not parsed. Say so as a
		// refused acquisition says it. In-process the reader stays saturated and refuses the later files; supervised,
		// the supervisor ends the child after a read-deadline or read-busy entry, so a fresh reader never saturates.
		return windowEntry{Path: shown, Error: "read-busy: " + strings.TrimPrefix(strings.Join(got.Notes, "; "), "busy: ")}, nil
	}
	if err == nil && got.Incomplete && hasDeadlineNote(got.Notes) {
		// The reader's own full-deadline timer and the shared one end at nearly the same moment: either way the
		// file is unreadable, so one input has one answer.
		return windowEntry{Path: shown, Error: fmt.Sprintf("read-deadline: reading the file passed its %v deadline", deadline)}, nil
	}
	if err != nil {
		if ctx.Err() == nil && exCtx.Err() != nil {
			return windowEntry{Path: shown, Error: fmt.Sprintf("read-deadline: reading the file passed its %v deadline", deadline)}, nil
		}
		if ctx.Err() != nil {
			return windowEntry{}, fmt.Errorf("%s: %w", shown, err)
		}
		return windowEntry{Path: shown, Error: lang.PublicReadError(rootAbs, err).Error()}, nil
	}
	// A window is positions only, so it carries no signature digest (LP2-45c).
	for i := range got.Symbols {
		got.Symbols[i].SignatureShapeFingerprint = ""
	}
	read := &windowRead{Result: &got, Lines: countLines(src)}
	for _, d := range derive {
		d(shown, src, read)
	}
	return windowEntry{Path: shown, Result: read}, nil
}

// hasDeadlineNote reports whether the reader's notes say the read passed its deadline.
func hasDeadlineNote(notes []string) bool {
	for _, n := range notes {
		if strings.HasPrefix(n, "read-deadline:") {
			return true
		}
	}
	return false
}

func windowInProcess(ctx context.Context, cfg readConfig, rootAbs string, paths []string) ([]windowEntry, bool, error) {
	r, err := lang.New(windowOptions(cfg)...)
	if err != nil {
		return nil, false, err
	}
	defer r.Close()
	files := []windowEntry{}
	unreadable := false
	for _, p := range paths {
		fr, err := readWindowOne(ctx, r, rootAbs, cfg.deadline, p, cfg.derive(ctx)...)
		if err != nil {
			return nil, false, err
		}
		unreadable = unreadable || fr.Error != ""
		files = append(files, fr)
	}
	return files, unreadable, nil
}

// windowTask is window's task: its child answers a path with the Result and the line count of one read. A file
// whose child was killed is an entry with an error and no Result, so no plan is made from nothing.
func windowTask(cfg readConfig) task[*windowRead] {
	return task[*windowRead]{
		childArgs: func(root string, memory uint64) []string {
			args := []string{"window", "-supervised-child", "-root", root, "-deadline", cfg.deadline.String(), "-max-memory", strconv.FormatUint(memory, 10)}
			if cfg.results != "" {
				args = append(args, "-result-cache", cfg.results)
			}
			if cfg.segment {
				args = append(args, "-segment")
			}
			if cfg.yamlKeys {
				args = append(args, "-yaml-keys")
			}
			return args
		},
		killed: func(path, why string) windowEntry {
			return windowEntry{Path: path, Error: killedNotePrefix + why + ", so none of its facts are returned"}
		},
		abandoned: func(e windowEntry) bool {
			if strings.HasPrefix(e.Error, "read-deadline:") || strings.HasPrefix(e.Error, "read-busy:") {
				return true // the child holds the blocked acquisition or extraction
			}
			return e.Result != nil && e.Result.Result != nil && abandoned(fileResult{Result: e.Result.Result})
		},
		shown: func(root, p string) string {
			_, shown, _ := resolvePath(root, p)
			return shown
		},
	}
}

func windowSupervised(ctx context.Context, cfg readConfig, rootAbs string, memory uint64, paths []string) ([]windowEntry, bool, error) {
	return superviseAll(ctx, &supervisor[*windowRead]{deadline: cfg.deadline, root: rootAbs, memory: memory, task: windowTask(cfg)}, paths)
}

// runWindowChild is window's child half: answer one path per line until standard input ends.
func runWindowChild(ctx context.Context, cfg readConfig, root string, memory uint64, sent bool, in io.Reader, out io.Writer) error {
	return serveChild(ctx, memory, in, out, func(childHeader) (func(context.Context, string) (windowEntry, error), func(), error) {
		rootAbs, err := filepath.Abs(root)
		if err != nil {
			return nil, nil, err
		}
		r, err := lang.New(windowOptions(cfg)...)
		if err != nil {
			return nil, nil, err
		}
		read := func(ctx context.Context, p string) (windowEntry, error) {
			if !sent {
				return readWindowOne(ctx, r, rootAbs, cfg.deadline, p, cfg.derive(ctx)...)
			}
			s, err := parseSent(p)
			if err != nil {
				return windowEntry{}, err
			}
			return readWindowFrom(ctx, r, rootAbs, cfg.deadline, s.Path, s.load, cfg.derive(ctx)...)
		}
		return read, func() { r.Close() }, nil
	})
}

// parseFlagsAnywhere parses fs's flags wherever they stand among the arguments, so PATH:LINE may come first
// (window PATH:LINE -size N). It returns the arguments that are not flags, in order; "--" ends the flags.
func parseFlagsAnywhere(fs *flag.FlagSet, args []string) ([]string, error) {
	// The terminator is the first "--" that is not the value of a flag ("-root --" gives root the value "--").
	cut := len(args)
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			cut = i
			break
		}
		if len(a) > 1 && a[0] == '-' && !strings.Contains(a, "=") {
			if f := fs.Lookup(strings.TrimLeft(a, "-")); f != nil {
				if b, ok := f.Value.(interface{ IsBoolFlag() bool }); !ok || !b.IsBoolFlag() {
					i++ // the next argument is this flag's value, even if it reads "--"
				}
			}
		}
	}
	var positional []string
	rest := args[:cut]
	for len(rest) > 0 {
		if err := fs.Parse(rest); err != nil {
			return nil, parseError(err)
		}
		if fs.NArg() == 0 {
			break
		}
		consumed := len(rest) - fs.NArg()
		positional = append(positional, rest[consumed])
		rest = rest[consumed+1:]
	}
	if cut < len(args) {
		positional = append(positional, args[cut+1:]...)
	}
	return positional, nil
}
