package view

import (
	"cmp"
	"context"
	"errors"
	"io"
	"io/fs"
	"path"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/pathrules"
)

// TreeOptions sets the bounds of a tree read. Zero takes the default. A file
// cannot use more than the door's per-file size bound. Read, if supplied,
// extracts one file from the already bounded bytes and may be called in
// parallel. The sorted sibling names must be treated as read-only.
type TreeOptions struct {
	Workers      int
	MaxEntries   int
	MaxFiles     int
	MaxBytes     int64
	MaxFileBytes int64
	Timeout      time.Duration
	Read         func(context.Context, lang.File) (*lang.Result, error)
}

// TreeSkip identifies a path the tree read could not finish. Subtree means
// the inventory could not or deliberately did not enumerate that directory.
type TreeSkip struct {
	Path    string `json:"path"`
	Reason  string `json:"reason"`
	Subtree bool   `json:"subtree,omitempty"`
}

// TreeResult carries read outcomes and skip evidence in path order. Files
// includes skipped paths as FileResult entries so a tree join can use them
// as evidence. FilesRead also counts a reader result that disclosed a partial
// or skipped extraction.
type TreeResult struct {
	Files     []FileResult `json:"files"`
	FilesRead int          `json:"files_read"`
	Skipped   []TreeSkip   `json:"skipped"`
}

func (o TreeOptions) limits() TreeOptions {
	bounds := lang.DefaultTreeBounds()
	if o.Workers == 0 {
		o.Workers = min(4, runtime.GOMAXPROCS(0))
	}
	if o.MaxEntries == 0 {
		o.MaxEntries = bounds.Entries
	}
	if o.MaxFiles == 0 {
		o.MaxFiles = bounds.Files
	}
	if o.MaxBytes == 0 {
		o.MaxBytes = bounds.Bytes
	}
	if o.MaxFileBytes == 0 {
		o.MaxFileBytes = lang.DefaultMaxFileBytes
	}
	o.MaxFileBytes = min(o.MaxFileBytes, lang.DefaultMaxFileBytes)
	if o.Timeout == 0 {
		o.Timeout = bounds.Deadline
	}
	return o
}

// ReadTree reads an fs.FS in memory. Defaults are four workers (or fewer
// when GOMAXPROCS is smaller), 16,384 inventory entries, 4,096 files,
// 64 MiB total and 30 seconds. File and byte limits admit work in logical
// path order. A deadline reports paths whose results were still outstanding.
// When a directory cannot be enumerated the result discloses its subtree.
// The filesystem is assumed unchanged for the duration of one read.
func ReadTree(ctx context.Context, fsys fs.FS, opts TreeOptions) TreeResult {
	scanned := scanTree(ctx, fsys, opts, nil, func() (treeReader[lang.Result], func(), error) {
		return openLanguageReader(opts.Read)
	})
	out := TreeResult{Files: make([]FileResult, len(scanned.files)), Skipped: scanned.skipped, FilesRead: scanned.filesRead}
	for i, entry := range scanned.files {
		file := FileResult{Path: entry.path, Err: entry.reason}
		if entry.result != nil {
			file.Err, file.Result = "", *entry.result
		}
		out.Files[i] = file
	}
	return out
}

type treeReader[T any] func(context.Context, lang.File) (*T, string)

type treeFile[T any] struct {
	path   string
	result *T
	reason string
}

type treeReport[T any] struct {
	files     []treeFile[T]
	filesRead int
	skipped   []TreeSkip
}

func openLanguageReader(read func(context.Context, lang.File) (*lang.Result, error)) (treeReader[lang.Result], func(), error) {
	closeReader := func() {}
	if read == nil {
		reader, err := lang.New()
		if err != nil {
			return nil, nil, err
		}
		closeReader = func() { reader.Close() }
		read = func(ctx context.Context, file lang.File) (*lang.Result, error) {
			result, err := reader.Extract(ctx, file)
			return &result, err
		}
	}
	return func(ctx context.Context, file lang.File) (*lang.Result, string) {
		result, err := read(ctx, file)
		switch {
		case err != nil || result == nil:
			return nil, "unreadable"
		case result.Skipped == lang.SkipDeadline:
			return result, lang.SkipDeadline
		case result.Incomplete:
			return result, "unreadable"
		default:
			return result, result.Skipped
		}
	}, closeReader, nil
}

func scanTree[T any](ctx context.Context, fsys fs.FS, opts TreeOptions, skipFile func(string) string,
	openReader func() (treeReader[T], func(), error),
) treeReport[T] {
	opts = opts.limits()
	if opts.Workers < 1 || opts.MaxEntries < 1 || opts.MaxFiles < 1 ||
		opts.MaxBytes < 1 || opts.MaxFileBytes < 1 || opts.Timeout < 0 {
		return refusedTree[T]("invalid-limits")
	}
	if fsys == nil {
		return refusedTree[T]("unreadable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()

	if ctx.Err() != nil {
		return refusedTree[T]("time-limit")
	}
	// Canceled callers may leave an uninterruptible filesystem open. Keep
	// that call's slot until its producer and workers have all returned.
	if activeTreeReads.Add(1) > int64(max(4, runtime.GOMAXPROCS(0))) {
		activeTreeReads.Add(-1)
		return refusedTree[T](lang.SkipBusy)
	}
	var scan struct {
		mu      sync.Mutex
		listed  *treeInventory
		replies []treeReply[T]
	}
	done := make(chan struct{})
	var worker sync.WaitGroup
	worker.Go(func() {
		defer close(done)
		defer activeTreeReads.Add(-1)
		listed := listTree(ctx, fsys, opts.MaxEntries)
		if skipFile != nil {
			listed.paths = slices.DeleteFunc(listed.paths, func(name string) bool {
				reason := skipFile(name)
				if reason == "" {
					return false
				}
				listed.skipped = append(listed.skipped, TreeSkip{Path: name, Reason: reason})
				return true
			})
		}
		scan.mu.Lock()
		scan.listed = &listed
		scan.replies = make([]treeReply[T], len(listed.paths))
		scan.mu.Unlock()
		readTreeJobs(ctx, fsys, opts, listed.paths, openReader, func(reply treeReply[T]) {
			scan.mu.Lock()
			defer scan.mu.Unlock()
			if ctx.Err() == nil {
				reply.received = true
				scan.replies[reply.index] = reply
			}
		})
	})
	select {
	case <-done:
		worker.Wait()
	case <-ctx.Done():
	}

	// A canceled filesystem call may still be running. Snapshot only the
	// inventory and results it already published, then release the lock.
	scan.mu.Lock()
	listed, replies := scan.listed, slices.Clone(scan.replies)
	scan.mu.Unlock()
	if listed == nil {
		return refusedTree[T]("time-limit")
	}

	out := treeReport[T]{
		files:   make([]treeFile[T], len(listed.paths), len(listed.paths)+len(listed.skipped)),
		skipped: listed.skipped,
	}
	for i, name := range listed.paths {
		reply := replies[i]
		if !reply.received {
			reply.reason = "time-limit"
		}
		if reply.result != nil {
			out.filesRead++
		}
		if reply.reason != "" {
			out.skipped = append(out.skipped, TreeSkip{Path: name, Reason: reply.reason})
		}
		out.files[i] = treeFile[T]{path: name, result: reply.result, reason: reply.reason}
	}
	for _, skip := range listed.skipped {
		out.files = append(out.files, treeFile[T]{path: skip.Path, reason: skip.Reason})
	}
	slices.SortStableFunc(out.files, func(a, b treeFile[T]) int { return cmp.Compare(a.path, b.path) })
	slices.SortFunc(out.skipped, func(a, b TreeSkip) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Reason, b.Reason))
	})
	return out
}

// Count active operations, including work that is still unwinding after a
// caller has returned.
var activeTreeReads atomic.Int64

func refusedTree[T any](reason string) treeReport[T] {
	return treeReport[T]{
		files:   []treeFile[T]{{path: ".", reason: reason}},
		skipped: []TreeSkip{treeRefusal(reason)},
	}
}

func treeRefusal(reason string) TreeSkip {
	return TreeSkip{Path: ".", Reason: reason, Subtree: true}
}

type treeInventory struct {
	paths   []string
	skipped []TreeSkip
	// Delta mode only: symlinks as entries, and the residuals it names
	// instead of walking or comparing.
	links     []string
	residuals []TreeSkip
}

func listTree(ctx context.Context, fsys fs.FS, maxEntries int) treeInventory {
	return listTreeMode(ctx, fsys, maxEntries, false)
}

// listTreeMode lists regular files. In delta mode it also lists symlinks,
// names an invalid entry name, names a directory below the root that holds
// a .git entry as a nested repository without walking it, and names other
// non-regular entries and unreadable directories as residuals.
func listTreeMode(ctx context.Context, fsys fs.FS, maxEntries int, delta bool) treeInventory {
	out := treeInventory{skipped: []TreeSkip{}, residuals: []TreeSkip{}}
	dirs := []string{"."}
	visited := 0
	skipped := lang.SkippedFolders(ctx, pathrules.IgnoredDirs(fsys))
	unreadable := func(dir string) {
		skip := TreeSkip{Path: dir, Reason: "unreadable", Subtree: true}
		if delta {
			out.residuals = append(out.residuals, skip)
		} else {
			out.skipped = append(out.skipped, skip)
		}
	}
	for len(dirs) != 0 {
		if ctx.Err() != nil {
			return treeInventory{skipped: []TreeSkip{treeRefusal("time-limit")}}
		}
		dir := dirs[len(dirs)-1]
		dirs = dirs[:len(dirs)-1]
		file, err := fsys.Open(dir)
		if err != nil {
			unreadable(dir)
			continue
		}
		entries, ok := file.(fs.ReadDirFile)
		if !ok {
			file.Close()
			unreadable(dir)
			continue
		}
		var listed []fs.DirEntry
		for {
			if ctx.Err() != nil {
				file.Close()
				return treeInventory{skipped: []TreeSkip{treeRefusal("time-limit")}}
			}
			batch, err := entries.ReadDir(min(127, maxEntries-visited) + 1)
			visited += len(batch)
			if visited > maxEntries {
				file.Close()
				return treeInventory{skipped: []TreeSkip{treeRefusal("inventory-limit")}}
			}
			listed = append(listed, batch...)
			if err != nil || len(batch) == 0 {
				if err != io.EOF {
					unreadable(dir)
				}
				break
			}
		}
		file.Close()
		if delta && dir != "." && slices.ContainsFunc(listed, func(e fs.DirEntry) bool { return e.Name() == ".git" }) {
			out.residuals = append(out.residuals, TreeSkip{Path: dir, Reason: ResidualNestedRepo, Subtree: true})
			continue
		}
		for _, entry := range listed {
			name := path.Join(dir, entry.Name())
			if delta && !validDeltaName(entry.Name()) {
				out.residuals = append(out.residuals, TreeSkip{Path: strconv.Quote(name), Reason: ResidualNameInvalid, Subtree: entry.IsDir()})
				continue
			}
			switch entry.Name() {
			case ".git", ".hg", ".svn", ".bzr":
				out.skipped = append(out.skipped, TreeSkip{Path: name, Reason: "vcs-metadata", Subtree: entry.IsDir()})
			default:
				switch {
				case entry.IsDir() && !delta && skipped(name):
					out.skipped = append(out.skipped, TreeSkip{Path: name, Reason: lang.SkipFolder, Subtree: true})
				case entry.IsDir():
					dirs = append(dirs, name)
				case entry.Type().IsRegular():
					out.paths = append(out.paths, name)
				case delta && entry.Type()&fs.ModeSymlink != 0:
					out.links = append(out.links, name)
				case delta:
					out.residuals = append(out.residuals, TreeSkip{Path: name, Reason: ResidualNotRegular})
				default:
					out.skipped = append(out.skipped, TreeSkip{Path: name, Reason: "not-regular"})
				}
			}
		}
	}
	slices.Sort(out.paths)
	slices.Sort(out.links)
	return out
}

type treeJob struct {
	index int
	data  []byte
}

type treeReply[T any] struct {
	index    int
	result   *T
	reason   string
	received bool
}

func readTreeJobs[T any](ctx context.Context, fsys fs.FS, opts TreeOptions, paths []string,
	openReader func() (treeReader[T], func(), error), say func(treeReply[T]),
) {
	if len(paths) == 0 {
		return
	}
	read, closeReader, err := openReader()
	if err != nil {
		for i := range paths {
			say(treeReply[T]{index: i, reason: "reader-unavailable"})
		}
		return
	}
	defer closeReader()

	workers := min(opts.Workers, opts.MaxFiles, len(paths))
	jobs := make(chan treeJob, workers)
	var wg sync.WaitGroup
	wg.Go(func() {
		defer close(jobs)
		budget := treeByteBudget{remaining: opts.MaxBytes, perFile: opts.MaxFileBytes}
		for i, name := range paths {
			if ctx.Err() != nil {
				return
			}
			switch {
			case i >= opts.MaxFiles:
				say(treeReply[T]{index: i, reason: "file-limit"})
			case budget.remaining == 0:
				say(treeReply[T]{index: i, reason: "byte-limit"})
			default:
				data, reason := budget.readFile(ctx, fsys, name)
				if reason != "" {
					say(treeReply[T]{index: i, reason: reason})
					continue
				}
				select {
				case jobs <- treeJob{index: i, data: data}:
				case <-ctx.Done():
					return
				}
			}
		}
	})
	for range workers {
		wg.Go(func() {
			for {
				var job treeJob
				select {
				case <-ctx.Done():
					return
				case next, ok := <-jobs:
					if !ok || ctx.Err() != nil {
						return
					}
					job = next
				}
				result, reason := read(ctx, lang.File{Path: paths[job.index], Src: job.data, Siblings: paths})
				if ctx.Err() != nil {
					return
				}
				say(treeReply[T]{index: job.index, result: result, reason: reason})
			}
		})
	}
	wg.Wait()
}

type treeByteBudget struct {
	remaining, perFile int64
}

func (b *treeByteBudget) readFile(ctx context.Context, fsys fs.FS, name string) ([]byte, string) {
	limit := min(b.remaining, b.perFile)
	var stat func(string) (fs.FileInfo, error)
	switch files := fsys.(type) {
	case fs.ReadLinkFS:
		stat = files.Lstat
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			if ctx.Err() != nil {
				return nil, "time-limit"
			}
			info, err := stat(parent)
			if err != nil || !info.IsDir() {
				return nil, "unreadable"
			}
		}
	case fs.StatFS:
		stat = files.Stat
	}
	check := func(info fs.FileInfo, err error) string {
		switch {
		case ctx.Err() != nil:
			return "time-limit"
		case err != nil || !info.Mode().IsRegular():
			return "unreadable"
		case info.Size() <= limit:
			return ""
		case b.remaining < b.perFile:
			return "byte-limit"
		default:
			return "file-byte-limit"
		}
	}
	if ctx.Err() != nil {
		return nil, "time-limit"
	}
	if stat != nil {
		if reason := check(stat(name)); reason != "" {
			return nil, reason
		}
	}
	file, err := fsys.Open(name)
	if err != nil {
		return nil, "unreadable"
	}
	defer file.Close()
	if ctx.Err() != nil {
		return nil, "time-limit"
	}
	if stat == nil {
		if reason := check(file.Stat()); reason != "" {
			return nil, reason
		}
	}
	data, err := b.read(ctx, file)
	switch {
	case ctx.Err() != nil:
		return nil, "time-limit"
	case errors.Is(err, errTreeBytes):
		return nil, "byte-limit"
	case errors.Is(err, errTreeFileBytes):
		return nil, "file-byte-limit"
	case err != nil:
		return nil, "unreadable"
	default:
		return data, ""
	}
}

var (
	errTreeBytes     = errors.New("tree exceeds byte budget")
	errTreeFileBytes = errors.New("source exceeds per-file byte budget")
)

// read charges attempted bytes even when a growing file or I/O failure
// discards them. A full tree budget leaves a byte-limit skip unless the
// stream has already returned EOF. File metadata cannot establish EOF.
func (b *treeByteBudget) read(ctx context.Context, r io.Reader) ([]byte, error) {
	stream := &treeStream{ctx: ctx, source: r}
	limit := &io.LimitedReader{R: stream, N: min(b.remaining, b.perFile+1)}
	raw, err := io.ReadAll(limit)
	n := int64(len(raw))
	b.remaining -= n
	if err != nil {
		return nil, err
	}
	if n > b.perFile {
		return nil, errTreeFileBytes
	}
	if limit.N == 0 && !stream.eof {
		return nil, errTreeBytes
	}
	return raw, nil
}

type treeStream struct {
	ctx    context.Context
	source io.Reader
	eof    bool
}

func (r *treeStream) Read(buf []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := r.source.Read(buf)
	r.eof = err == io.EOF
	return n, err
}

// TreeLinks is Links over one tree read, with the reason skipped-folder on each
// link that is unknown only because the read did not walk a folder. A link that
// finds its target by name has no path to place, so when any folder was skipped
// its miss takes that reason too. Provisional.
func TreeLinks(files []FileResult) []Link {
	// The reasons are compared before the gate on missing targets, which can
	// give the same reason to a link with and without the folders.
	links := joinLinks(files)
	skipped := func(f FileResult) bool { return f.Err == lang.SkipFolder }
	if !slices.ContainsFunc(files, skipped) {
		return finishLinks(links, files)
	}
	// A link that reads the same with the folders forgotten is unknown for
	// some other reason.
	without := joinLinks(slices.DeleteFunc(slices.Clone(files), skipped))
	for i, link := range links {
		switch {
		case link.Reason == "target-not-in-tree" && nameStrategy(link.Strategy):
			links[i].Reason = lang.SkipFolder
			continue
		case link.Reason != "unreadable":
			continue
		}
		if _, same := slices.BinarySearchFunc(without, link, compareLinks); !same {
			links[i].Reason = lang.SkipFolder
		}
	}
	return finishLinks(links, files)
}

// nameStrategy says whether a link's target is found by a name and not a path.
func nameStrategy(strategy string) bool {
	switch strategy {
	case "entity-name", "resource-selector", "template-path":
		return true
	}
	return false
}
