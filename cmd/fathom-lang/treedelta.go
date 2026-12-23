package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// treeDeltaReport is the treedelta output: the envelope version, the tree
// digest of each root and the file-level delta of two roots.
type treeDeltaReport struct {
	SchemaVersion int         `json:"schema_version"`
	TreeDigests   treeDigests `json:"tree_digests"`
	view.DeltaResult
	Symbols *view.SymbolTrace `json:"symbols,omitempty"`
	Facts   *view.FactDelta   `json:"facts,omitempty"`
	Locks   *lockSection      `json:"locks,omitempty"`
	Graph   *change.Graph     `json:"graph,omitempty"`
}

// treeDigests names each root by lang.DigestTree. A side with no digest
// gives the reason it is unknown.
type treeDigests struct {
	Old treeDigest `json:"old"`
	New treeDigest `json:"new"`
}

// treeDigest is one root's digest, or the reason it has none.
type treeDigest struct {
	Digest  string `json:"digest,omitempty"`
	Unknown string `json:"unknown,omitempty"`
}

var errTreeDeltaIncomplete = errors.New("tree delta incomplete; see refused, skipped and residuals")

// cmdTreeDelta compares two directory trees file by file from bytes and
// modes only. It reads no version control, no network and no store.
func cmdTreeDelta(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("treedelta", flag.ContinueOnError)
	listUnchanged := flags.Bool("list-unchanged", false, "also list unchanged paths per root (test harness)")
	symbols := flags.Bool("symbols", false, "also trace Go and Python symbols that moved between files (provisional)")
	facts := flags.Bool("facts", false, "also compare the facts of the files that differ (provisional)")
	locks := flags.Bool("locks", false, "also list what changed in npm and Cargo lockfiles (provisional)")
	graph := flags.Bool("graph", false, "also compare the dependency graphs of the two trees (provisional)")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	if flags.NArg() != 2 {
		return usageError{errors.New("treedelta takes OLD and NEW")}
	}
	result, digests := treeDeltaRead(ctx, flags.Arg(0), flags.Arg(1), *listUnchanged, 0, true)
	report := treeDeltaReport{SchemaVersion: schemaVersion, TreeDigests: digests, DeltaResult: result}
	if *symbols || *facts {
		oldFiles, newFiles, err := readDeltaTrees(ctx, flags.Arg(0), flags.Arg(1), result)
		if err != nil {
			return err
		}
		if *symbols {
			trace := view.TraceMovedSymbols(oldFiles, newFiles)
			trace.ListUnmeasured(result, oldFiles, newFiles)
			report.Symbols = &trace
		}
		if *facts {
			delta := view.DiffFacts(factSides(oldFiles, newFiles, result))
			report.Facts = &delta
		}
	}
	if *locks {
		report.Locks = diffTreeLocks(flags.Arg(0), flags.Arg(1), result)
	}
	if *graph {
		section, err := diffTreeGraphs(ctx, flags.Arg(0), flags.Arg(1), result)
		if err != nil {
			return err
		}
		report.Graph = section
	}
	if err := writeJSON(out, report); err != nil {
		return err
	}
	if !result.Complete {
		return errTreeDeltaIncomplete
	}
	return nil
}

// readDeltaTrees reads the files of both trees. A root the delta refused is
// not read again and stays unread.
func readDeltaTrees(ctx context.Context, oldPath, newPath string, delta view.DeltaResult) (oldFiles, newFiles []view.FileResult, err error) {
	memory, err := parseSize(defaultMaxMemory)
	if err != nil {
		return nil, nil, err
	}
	ctx, stop := supervisedInterrupt(ctx)
	defer stop()
	read := func(path, refused string) []view.FileResult {
		var root *os.Root
		if refused == "" {
			root, refused = openDeltaRoot(path)
		}
		if refused != "" {
			return []view.FileResult{{Path: ".", Err: refused}}
		}
		defer root.Close()
		ctx, cancel := context.WithTimeout(ctx, linksDeadline)
		defer cancel()
		files, _, _ := readTreeFiles(ctx, root, defaultTreeLimits(), memory)
		return files
	}
	return read(oldPath, delta.Old.Refused), read(newPath, delta.New.Refused), nil
}

// factSides keeps the files the delta did not find equal. A path the delta did
// not decide, and one it decided that was not read, is named unread on its
// side, so it never reads as added or removed.
func factSides(oldFiles, newFiles []view.FileResult, delta view.DeltaResult) ([]view.FileResult, []view.FileResult) {
	var out [2][]view.FileResult
	var read [2]map[string]view.FileResult
	for i, files := range [2][]view.FileResult{oldFiles, newFiles} {
		read[i] = map[string]view.FileResult{}
		for _, file := range files {
			read[i][file.Path] = file
		}
	}
	keep := func(side int, path string) {
		file, ok := read[side][path]
		if !ok {
			file = view.FileResult{Path: path, Err: "unread"}
		}
		out[side] = append(out[side], file)
	}
	for _, entry := range delta.Entries {
		if entry.Old != nil {
			keep(0, entry.Path)
		}
		if entry.New != nil {
			keep(1, entry.Path)
		}
	}
	// A move is a rename: a removal and an addition.
	for _, move := range delta.Moves {
		keep(0, move.From)
		keep(1, move.To)
	}
	unread := func(path, reason string) {
		for side := range out {
			out[side] = append(out[side], view.FileResult{Path: path, Err: reason})
		}
	}
	for _, residual := range delta.Residuals {
		unread(residual.Path, residual.Reason)
	}
	for i, root := range [2]view.DeltaRoot{delta.Old, delta.New} {
		if root.Refused != "" {
			out[i] = append(out[i], view.FileResult{Path: ".", Err: root.Refused})
		}
		for _, skip := range root.Skipped {
			if skip.Path != ".git" {
				unread(skip.Path, skip.Reason)
			}
		}
	}
	return out[0], out[1]
}

// treeDelta opens both roots and compares them; zero workers takes the
// default.
func treeDelta(ctx context.Context, oldPath, newPath string, listUnchanged bool, workers int) view.DeltaResult {
	result, _ := treeDeltaRead(ctx, oldPath, newPath, listUnchanged, workers, false)
	return result
}

// treeDeltaRead compares two roots and, when digest is set, names each by its
// tree digest from the same open roots. A root the delta refuses has no digest.
func treeDeltaRead(ctx context.Context, oldPath, newPath string, listUnchanged bool, workers int, digest bool) (view.DeltaResult, treeDigests) {
	oldRoot, reason := openDeltaRoot(oldPath)
	if reason != "" {
		return view.RefusedRoot("old", reason), treeDigests{Old: treeDigest{Unknown: reason}, New: treeDigest{Unknown: unreadRoot}}
	}
	defer oldRoot.Close()
	newRoot, reason := openDeltaRoot(newPath)
	if reason != "" {
		return view.RefusedRoot("new", reason), treeDigests{Old: treeDigest{Unknown: unreadRoot}, New: treeDigest{Unknown: reason}}
	}
	defer newRoot.Close()
	limits := defaultTreeLimits()
	result := view.TreeDelta(ctx, oldRoot.FS(), newRoot.FS(), treeDeltaOptions(limits, listUnchanged, workers))
	if !digest {
		return result, treeDigests{}
	}
	return result, treeDigests{
		Old: digestSide(ctx, oldRoot.FS(), result.Old, limits.bytes),
		New: digestSide(ctx, newRoot.FS(), result.New, limits.bytes),
	}
}

// treeDeltaOptions bounds a comparison by the tree limits.
func treeDeltaOptions(limits linkLimits, listUnchanged bool, workers int) view.DeltaOptions {
	return view.DeltaOptions{
		Tree: view.TreeOptions{
			Workers:      workers,
			MaxEntries:   limits.entries,
			MaxFiles:     limits.files,
			MaxBytes:     limits.bytes,
			MaxFileBytes: limits.fileBytes,
			Timeout:      linksDeadline,
		},
		ListUnchanged: listUnchanged,
	}
}

// unreadRoot is the digest reason for a side the comparison never opened.
const unreadRoot = "not-read"

// digestSide names one root by its tree digest, or gives the reason it has
// none. The digest covers exactly what the delta decided: a residual or a
// skip other than the root .git entry withholds it, with that reason, so the
// digest never reads bytes the delta left undecided.
func digestSide(ctx context.Context, fsys fs.FS, side view.DeltaRoot, maxBytes int64) treeDigest {
	if side.Refused != "" {
		return treeDigest{Unknown: side.Refused}
	}
	if len(side.Residuals) > 0 {
		return treeDigest{Unknown: side.Residuals[0].Reason}
	}
	for _, skip := range side.Skipped {
		if skip.Path != ".git" {
			return treeDigest{Unknown: skip.Reason}
		}
	}
	ctx, cancel := context.WithTimeout(ctx, linksDeadline)
	defer cancel()
	guard := &digestGuard{ctx: ctx, fsys: fsys, max: maxBytes}
	sum, err := lang.DigestTree(guard)
	switch {
	case guard.stop != "":
		return treeDigest{Unknown: guard.stop}
	case err != nil:
		return treeDigest{Unknown: "unreadable"}
	}
	return treeDigest{Digest: sum}
}

// errDigestStopped ends a digest read that the guard has stopped.
var errDigestStopped = errors.New("tree digest stopped")

// digestGuard is the fs.FS a tree digest reads through. It hides the root
// .git entry, which the delta skips, so two checkouts of the same files digest
// the same. It stops reading once ctx ends (stop "time-limit") or once the
// bytes read pass max (stop "byte-limit").
type digestGuard struct {
	ctx  context.Context
	fsys fs.FS
	max  int64
	read int64
	stop string
}

// halted reports whether the guard has stopped, recording the time limit if
// ctx has ended.
func (g *digestGuard) halted() bool {
	if g.stop == "" && g.ctx.Err() != nil {
		g.stop = "time-limit"
	}
	return g.stop != ""
}

// hidden reports whether name is the root .git entry.
func (g *digestGuard) hidden(name string) bool {
	return name == ".git" || strings.HasPrefix(name, ".git/")
}

func (g *digestGuard) Open(name string) (fs.File, error) {
	if g.hidden(name) {
		return nil, fs.ErrNotExist
	}
	if g.halted() {
		return nil, errDigestStopped
	}
	file, err := g.fsys.Open(name)
	if err != nil {
		return nil, err
	}
	return &guardedFile{File: file, guard: g}, nil
}

func (g *digestGuard) ReadDir(name string) ([]fs.DirEntry, error) {
	if g.halted() {
		return nil, errDigestStopped
	}
	entries, err := fs.ReadDir(g.fsys, name)
	if name == "." {
		entries = slices.DeleteFunc(entries, func(e fs.DirEntry) bool { return e.Name() == ".git" })
	}
	return entries, err
}

// Lstat with ReadLink makes the guard a fs.ReadLinkFS, without which a tree
// holding a symlink has no digest.
func (g *digestGuard) Lstat(name string) (fs.FileInfo, error) {
	if g.hidden(name) {
		return nil, fs.ErrNotExist
	}
	return fs.Lstat(g.fsys, name)
}

func (g *digestGuard) ReadLink(name string) (string, error) {
	if g.hidden(name) {
		return "", fs.ErrNotExist
	}
	return fs.ReadLink(g.fsys, name)
}

// guardedFile counts the bytes a digest reads from one file.
type guardedFile struct {
	fs.File
	guard *digestGuard
}

func (f *guardedFile) Read(p []byte) (int, error) {
	if f.guard.halted() {
		return 0, errDigestStopped
	}
	n, err := f.File.Read(p)
	f.guard.read += int64(n)
	if f.guard.read > f.guard.max {
		f.guard.stop = "byte-limit"
		return n, errDigestStopped
	}
	return n, err
}

// openDeltaRoot opens a root that is a real directory, never a symlink.
func openDeltaRoot(name string) (*os.Root, string) {
	info, err := os.Lstat(name)
	switch {
	case err != nil:
		return nil, "unreadable"
	case !info.IsDir():
		return nil, "not-directory"
	}
	root, err := os.OpenRoot(name)
	if err != nil {
		return nil, "unreadable"
	}
	if after, err := root.Lstat("."); err != nil || !os.SameFile(info, after) || after.Mode()&fs.ModeSymlink != 0 {
		root.Close()
		return nil, "unreadable"
	}
	return root, ""
}
