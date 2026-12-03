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
	if o.Workers == 0 {
		o.Workers = min(4, runtime.GOMAXPROCS(0))
	}
	if o.MaxEntries == 0 {
		o.MaxEntries = 16384
	}
	if o.MaxFiles == 0 {
		o.MaxFiles = 4096
	}
	if o.MaxBytes == 0 {
		o.MaxBytes = 64 << 20
	}
	if o.MaxFileBytes == 0 {
		o.MaxFileBytes = lang.DefaultMaxFileBytes
	}
	o.MaxFileBytes = min(o.MaxFileBytes, lang.DefaultMaxFileBytes)
	if o.Timeout == 0 {
		o.Timeout = lang.DefaultReadDeadline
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
	opts = opts.limits()
	if opts.Workers < 1 || opts.MaxEntries < 1 || opts.MaxFiles < 1 ||
		opts.MaxBytes < 1 || opts.MaxFileBytes < 1 || opts.Timeout < 0 {
		return refusedTree("invalid-limits")
	}
	if fsys == nil {
		return refusedTree("unreadable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()

	if ctx.Err() != nil {
		return refusedTree("time-limit")
	}
	// Canceled callers may leave an uninterruptible filesystem open. Keep
	// that call's slot until its producer and workers have all returned.
	if activeTreeReads.Add(1) > int64(max(4, runtime.GOMAXPROCS(0))) {
		activeTreeReads.Add(-1)
		return refusedTree(lang.SkipBusy)
	}
	var scan struct {
		mu      sync.Mutex
		listed  *treeInventory
		replies []treeReply
	}
	done := make(chan struct{})
	var worker sync.WaitGroup
	worker.Go(func() {
		defer close(done)
		defer activeTreeReads.Add(-1)
		listed := listTree(ctx, fsys, opts.MaxEntries)
		scan.mu.Lock()
		scan.listed = &listed
		scan.replies = make([]treeReply, len(listed.paths))
		scan.mu.Unlock()
		readTreeJobs(ctx, fsys, opts, listed.paths, func(reply treeReply) {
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
		return refusedTree("time-limit")
	}

	out := TreeResult{Files: make([]FileResult, len(listed.paths), len(listed.paths)+len(listed.skipped)), Skipped: listed.skipped}
	for i, name := range listed.paths {
		reply := replies[i]
		if !reply.received {
			reply.reason = "time-limit"
		}
		file := FileResult{Path: name, Err: reply.reason}
		if reply.result != nil {
			file.Err, file.Result = "", *reply.result
			out.FilesRead++
		}
		if reply.reason != "" {
			out.Skipped = append(out.Skipped, TreeSkip{Path: name, Reason: reply.reason})
		}
		out.Files[i] = file
	}
	for _, skip := range listed.skipped {
		out.Files = append(out.Files, FileResult{Path: skip.Path, Err: skip.Reason})
	}
	slices.SortStableFunc(out.Files, func(a, b FileResult) int { return cmp.Compare(a.Path, b.Path) })
	slices.SortFunc(out.Skipped, func(a, b TreeSkip) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Reason, b.Reason))
	})
	return out
}

// Count active operations, including work that is still unwinding after a
// caller has returned.
var activeTreeReads atomic.Int64

func refusedTree(reason string) TreeResult {
	return TreeResult{
		Files:   []FileResult{{Path: ".", Err: reason}},
		Skipped: []TreeSkip{{Path: ".", Reason: reason, Subtree: true}},
	}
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
			return treeInventory{skipped: refusedTree("time-limit").Skipped}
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
				return treeInventory{skipped: refusedTree("time-limit").Skipped}
			}
			batch, err := entries.ReadDir(min(127, maxEntries-visited) + 1)
			visited += len(batch)
			if visited > maxEntries {
				file.Close()
				return treeInventory{skipped: refusedTree("inventory-limit").Skipped}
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

type treeReply struct {
	index    int
	result   *lang.Result
	reason   string
	received bool
}

func readTreeJobs(ctx context.Context, fsys fs.FS, opts TreeOptions, paths []string, say func(treeReply)) {
	if len(paths) == 0 {
		return
	}
	read := opts.Read
	if read == nil {
		reader, err := lang.New()
		if err != nil {
			for i := range paths {
				say(treeReply{index: i, reason: "reader-unavailable"})
			}
			return
		}
		defer reader.Close()
		read = func(ctx context.Context, f lang.File) (*lang.Result, error) {
			result, err := reader.Extract(ctx, f)
			return &result, err
		}
	}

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
				say(treeReply{index: i, reason: "file-limit"})
			case budget.remaining == 0:
				say(treeReply{index: i, reason: "byte-limit"})
			default:
				data, reason := budget.readFile(ctx, fsys, name)
				if reason != "" {
					say(treeReply{index: i, reason: reason})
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
				result, err := read(ctx, lang.File{Path: paths[job.index], Src: job.data, Siblings: paths})
				switch {
				case ctx.Err() != nil:
					return
				case err != nil || result == nil:
					say(treeReply{index: job.index, reason: "unreadable"})
				case result.Skipped == lang.SkipDeadline:
					say(treeReply{index: job.index, result: result, reason: lang.SkipDeadline})
				case result.Incomplete:
					say(treeReply{index: job.index, result: result, reason: "unreadable"})
				default:
					say(treeReply{index: job.index, result: result, reason: result.Skipped})
				}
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
