package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
	"github.com/geoffmilleraz/fathom/pkg/lang/gittree"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// treeDeltaReport is the treedelta output: the envelope version, the tree
// digest of each root and the file-level delta of two roots.
type treeDeltaReport struct {
	SchemaVersion int         `json:"schema_version"`
	TreeDigests   treeDigests `json:"tree_digests"`
	view.DeltaResult
	Symbols *view.SymbolTrace `json:"symbols,omitempty"`
	// JavaScript is the per-symbol delta of each differing JavaScript file.
	JavaScript []view.DeltaDoc `json:"javascript_deltas,omitempty"`
	Facts      *treeFacts      `json:"facts,omitempty"`
	Locks      *lockSection    `json:"locks,omitempty"`
	Graph      *change.Graph   `json:"graph,omitempty"`
}

// treeDigests names each root by lang.DigestTree. A side with no digest
// gives the reason it is unknown.
type treeDigests struct {
	Old treeDigest `json:"old"`
	New treeDigest `json:"new"`
}

// treeDigest is one root's digest, or the reason it has none.
type treeDigest struct {
	Digest string `json:"digest,omitempty"`
	// GitTree is the git tree id of a side read with -git, verified against
	// the tree bytes.
	GitTree string `json:"git_tree,omitempty"`
	Unknown string `json:"unknown,omitempty"`
}

var errTreeDeltaIncomplete = errors.New("tree delta incomplete; see refused, skipped and residuals")

// cmdTreeDelta compares two directory trees, or with -git two revisions of one
// repository, file by file from bytes and modes only. It runs no version
// control and reads no network and no store.
func cmdTreeDelta(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("treedelta", flag.ContinueOnError)
	bounds := treeBoundFlags(flags)
	listUnchanged := flags.Bool("list-unchanged", false, "also list unchanged paths per root (test harness)")
	symbols := flags.Bool("symbols", false, "also trace Go, Python and JavaScript symbols that moved between files (provisional)")
	facts := flags.Bool("facts", false, "also compare the facts of the files that differ (provisional)")
	locks := flags.Bool("locks", false, "also list what changed in npm and Cargo lockfiles (provisional)")
	graph := flags.Bool("graph", false, "also compare the dependency graphs of the two trees (provisional)")
	gitDir := flags.String("git", "", "repository holding OLD and NEW as revisions (provisional)")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	ctx, cacheErr := bounds(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	if flags.NArg() != 2 {
		return usageError{errors.New("treedelta takes OLD and NEW")}
	}
	if *gitDir != "" && (*locks || *graph) {
		return usageError{errors.New("-git takes no -locks or -graph")}
	}
	open := openDirSide
	if *gitDir != "" {
		open = openGitSide(*gitDir)
	}
	oldSide, newSide := open(flags.Arg(0)), open(flags.Arg(1))
	defer oldSide.close()
	defer newSide.close()
	result, digests := treeDeltaRead(ctx, oldSide, newSide, *listUnchanged, 0, true)
	report := treeDeltaReport{SchemaVersion: schemaVersion, TreeDigests: digests, DeltaResult: result}
	if *symbols || *facts {
		oldFiles, newFiles, err := readDeltaTrees(ctx, oldSide, newSide, result)
		if err != nil {
			return err
		}
		if *symbols {
			loadChangedSources(oldSide, oldFiles, result)
			loadChangedSources(newSide, newFiles, result)
			trace := view.TraceRenamedSymbols(oldFiles, newFiles)
			trace.ListUnmeasured(result, oldFiles, newFiles)
			report.Symbols = &trace
			report.JavaScript = view.JavaScriptTreeDelta(result, oldFiles, newFiles)
		}
		if *facts {
			report.Facts = diffTreeFacts(factSides(oldFiles, newFiles, result))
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
	if err := writeDocument(out, "treedelta", report); err != nil {
		return err
	}
	if !result.Complete {
		return fmt.Errorf("%w%s", errTreeDeltaIncomplete, stoppedBy(ctx, slices.Concat(
			[]linkSkip{{Reason: result.Old.Refused}, {Reason: result.New.Refused}},
			result.Old.Skipped, result.Old.Residuals, result.New.Skipped, result.New.Residuals)))
	}
	return nil
}

// treeFacts is the "facts" section: view.FactDelta, with a count on the
// type-unread rows.
type treeFacts struct {
	Changes []view.FactChange `json:"changes"`
	Unknown []treeFactUnknown `json:"unknown"`
}

type treeFactUnknown struct {
	view.FactUnknown
	Count int `json:"count,omitempty"`
}

// diffTreeFacts adds, for each file on both sides, one row that counts the IDL
// field types that read unknown on both. factSides puts a path on both sides
// only when its bytes differ. A file already unknown as a whole gets no row.
func diffTreeFacts(oldFiles, newFiles []view.FileResult) *treeFacts {
	delta := view.DiffFacts(oldFiles, newFiles)
	out := &treeFacts{Changes: delta.Changes, Unknown: []treeFactUnknown{}}
	whole := map[string]bool{}
	for _, u := range delta.Unknown {
		out.Unknown = append(out.Unknown, treeFactUnknown{FactUnknown: u})
		whole[u.Path] = whole[u.Path] || u.Entity == "" && u.Template == ""
	}
	type field struct{ path, entity, key string }
	before, counts := map[field]int{}, map[string]int{}
	for side, files := range [2][]view.FileResult{oldFiles, newFiles} {
		for _, file := range files {
			if d := file.Result.Dialect; d != "protobuf" && d != "openapi" || whole[file.Path] {
				continue
			}
			for _, f := range file.Result.Facts {
				at := field{file.Path, f.Entity, f.Key}
				switch {
				case f.Value != "unknown" || !strings.HasPrefix(f.Key, "idl.fieldtype."):
				case side == 0:
					before[at]++
				case before[at] > 0:
					before[at]--
					counts[file.Path]++
				}
			}
		}
	}
	for path, n := range counts {
		row := view.FactUnknown{Path: path, Template: "idl.fieldtype.*", Reason: "type-unread"}
		out.Unknown = append(out.Unknown, treeFactUnknown{row, n})
	}
	slices.SortFunc(out.Unknown, func(a, b treeFactUnknown) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Entity, b.Entity),
			cmp.Compare(a.Template, b.Template), cmp.Compare(a.Reason, b.Reason))
	})
	return out
}

// comparedTree is one side of a comparison: an opened tree, or the reason it was
// refused.
type comparedTree struct {
	fsys    fs.FS
	root    *os.Root // the directory, nil for a git tree
	gitTree string
	refused string
}

func (d comparedTree) close() {
	if d.root != nil {
		d.root.Close()
	}
}

func openDirSide(name string) comparedTree {
	root, reason := openDeltaRoot(name)
	if reason != "" {
		return comparedTree{refused: reason}
	}
	return comparedTree{fsys: root.FS(), root: root}
}

// openGitSide opens a revision of the repository at dir as a side.
func openGitSide(dir string) func(string) comparedTree {
	return func(rev string) comparedTree {
		tree, err := gittree.OpenGitTree(dir, rev, gittree.Limits{})
		if err != nil {
			return comparedTree{refused: gitReason(err)}
		}
		return comparedTree{fsys: tree, gitTree: tree.TreeID()}
	}
}

// readDeltaTrees reads the files of both trees. A side the delta refused is
// not read and stays unread.
func readDeltaTrees(ctx context.Context, oldSide, newSide comparedTree, delta view.DeltaResult) (oldFiles, newFiles []view.FileResult, err error) {
	memory, err := parseSize(defaultMaxMemory)
	if err != nil {
		return nil, nil, err
	}
	ctx, stop := supervisedInterrupt(ctx)
	defer stop()
	read := func(side comparedTree, refused string) []view.FileResult {
		// The delta names one refused side only, so the side says whether it opened.
		refused = cmp.Or(refused, side.refused)
		if refused != "" {
			return []view.FileResult{{Path: ".", Err: refused}}
		}
		ctx, cancel := context.WithTimeout(ctx, treeLimits(ctx).timeout())
		defer cancel()
		limits := treeLimits(ctx)
		if side.root != nil {
			files, _, _ := readTreeFiles(ctx, side.root, limits, memory)
			return files
		}
		paths, skipped := inventoryLinks(ctx, side.fsys, limits.entries)
		load := func(b *linkByteBudget, name string) ([]byte, error) { return b.readTreeFile(side.fsys, name) }
		files, _, _ := readTreeFilesWith(ctx, load, paths, skipped, limits, memory)
		return files
	}
	return read(oldSide, delta.Old.Refused), read(newSide, delta.New.Refused), nil
}

// loadChangedSources gives the symbol trace the bytes of each changed or moved
// file that was read, and of each package.json. A file that does not load again stays without them.
func loadChangedSources(side comparedTree, files []view.FileResult, delta view.DeltaResult) {
	changed := map[string]bool{}
	for _, entry := range delta.Entries {
		changed[entry.Path] = true
	}
	for _, move := range delta.Moves {
		changed[move.From], changed[move.To] = true, true
	}
	for i := range files {
		if file := &files[i]; (changed[file.Path] || path.Base(file.Path) == "package.json") && file.Err == "" && file.Src == nil {
			if src, err := fs.ReadFile(side.fsys, file.Path); err == nil {
				file.Src = src
			}
		}
	}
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
	oldSide, newSide := openDirSide(oldPath), openDirSide(newPath)
	defer oldSide.close()
	defer newSide.close()
	result, _ := treeDeltaRead(ctx, oldSide, newSide, listUnchanged, workers, false)
	return result
}

// treeDeltaRead compares two sides and, when digest is set, names each by its
// tree digest from the same open trees. A side the delta refuses has no digest.
func treeDeltaRead(ctx context.Context, oldSide, newSide comparedTree, listUnchanged bool, workers int, digest bool) (view.DeltaResult, treeDigests) {
	if reason := oldSide.refused; reason != "" {
		return view.RefusedRoot("old", reason), treeDigests{Old: treeDigest{Unknown: reason}, New: treeDigest{Unknown: unreadRoot}}
	}
	if reason := newSide.refused; reason != "" {
		return view.RefusedRoot("new", reason), treeDigests{Old: treeDigest{Unknown: unreadRoot}, New: treeDigest{Unknown: reason}}
	}
	limits := treeLimits(ctx)
	result := view.TreeDelta(ctx, oldSide.fsys, newSide.fsys, treeDeltaOptions(limits, listUnchanged, workers))
	if !digest {
		return result, treeDigests{}
	}
	digests := treeDigests{
		Old: digestSide(ctx, oldSide.fsys, result.Old, limits.bytes),
		New: digestSide(ctx, newSide.fsys, result.New, limits.bytes),
	}
	digests.Old.GitTree, digests.New.GitTree = oldSide.gitTree, newSide.gitTree
	return result, digests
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
			Timeout:      limits.timeout(),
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
	ctx, cancel := context.WithTimeout(ctx, treeLimits(ctx).timeout())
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
