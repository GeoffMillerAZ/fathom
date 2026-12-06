package deps

// needs_written.go -- LX-69a, needs -written and -written-exclude (issue 440;
// design rules N1 to N8 of docs/design/minimal-vendoring.md): a provider file
// that a consumer file names, written out from the tree root, is kept with
// the line that names it. The view reads, with a walk of its own after every
// other walk, every regular file under the root outside the provider and
// the excluded paths (W1), finds each occurrence of the provider path (W2),
// and keeps a regular non-Go provider file an occurrence names exactly (W3).
// A Go file is listed, never kept (W3b): a Go file is proven only as a member
// of a needed directory (N4). Directories, patterns, missing names, paths
// through a symbolic link and paths with a .. segment are listed, never kept
// and never a verdict (W4).
//
// What a written path does not say (W6): the file is named, not shown to be
// read or run. A name in a comment, a changelog or a string counts. A file
// that lists the provider's files (a keep list, a manifest, a reading)
// proves every file it lists: the caller excludes it. With a root below the
// repository root, a document's repository-root spelling can name a file of
// another tree. A written name that names nothing is counted, never a
// verdict: a name is not a build (N6). The walk writes nothing, runs no tool
// and follows no symbolic link; nothing is followed from a kept file.

import (
	"bytes"
	"cmp"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// NeedsWrittenPath is the reason of a file kept by a written path, and the
// kind of its one chain step (LX-69a). It never appears in reaches.
const NeedsWrittenPath = "written path"

// The reasons of a file the written walk did not read (written_unread).
// None is a stopper and none enters limits.reached: an unread naming file
// can only leave a provider file unexplained, never falsely proven.
const (
	NeedsWrittenOverBytes  = "max_file_bytes"
	NeedsWrittenNUL        = "nul byte"
	NeedsWrittenUnreadable = "unreadable"
	NeedsWrittenMaxFiles   = "max_files"
	// NeedsWrittenDeadline is listed once, on the file the walk reached
	// at the deadline: the walk stopped there.
	NeedsWrittenDeadline = "deadline: the walk stopped here; this file and every later file in walk order are unread"
)

// NeedsWrittenCutScope ends written_read.scope when the walk was cut at the
// deadline.
const NeedsWrittenCutScope = "; the walk was cut at the deadline"

// The whys of a written pattern (written_patterns).
const (
	NeedsWrittenGlob   = "holds * or ?"
	NeedsWrittenCut    = "the run ended at [, { or $"
	NeedsWrittenDotDot = "a .. segment"
)

// NeedsWrittenIrregular is the why of a written name that reaches an
// irregular file (a device, a pipe or a socket): listed in written_missing,
// since it names no regular file.
const NeedsWrittenIrregular = "an irregular file, not a regular one"

// NeedsWrittenName is one occurrence that keeps nothing: its text (the
// provider path, a slash, the run, trailing dots and slashes removed; a run
// with a .. segment as written), the file and line that hold it, and why,
// for a pattern.
type NeedsWrittenName struct {
	Path string `json:"path"`
	File string `json:"file"`
	Line int    `json:"line"`
	Why  string `json:"why,omitempty"`
}

// NeedsWrittenRead is what the written walk read: its scope in words, the
// files read whole and their bytes.
type NeedsWrittenRead struct {
	Scope string `json:"scope"`
	Files int    `json:"files"`
	Bytes int64  `json:"bytes"`
}

// NeedsWritten is the part of the report -written adds; nil without it, so
// the report is the same bytes as before.
type NeedsWritten struct {
	// WrittenExclude echoes -written-exclude, cleaned and sorted.
	WrittenExclude     []string           `json:"written_exclude"`
	WrittenRead        NeedsWrittenRead   `json:"written_read"`
	WrittenGo          []NeedsWrittenName `json:"written_go"`
	WrittenDirectories []NeedsWrittenName `json:"written_directories"`
	WrittenPatterns    []NeedsWrittenName `json:"written_patterns"`
	WrittenMissing     []NeedsWrittenName `json:"written_missing"`
	WrittenLinks       []NeedsWrittenName `json:"written_links"`
	WrittenUnread      []NeedsSkip        `json:"written_unread"`
}

// writtenInput validates -written and -written-exclude before the read.
func (n *needsRun) writtenInput() error {
	if len(n.opt.WrittenExclude) > 0 && !n.opt.Written {
		return fmt.Errorf("%w: -written-exclude needs -written", ErrNeedsInput)
	}
	if !n.opt.Written {
		return nil
	}
	if n.opt.Provider == "." {
		return fmt.Errorf("%w: -written reads the tree outside the provider, so the provider cannot be the root", ErrNeedsInput)
	}
	ex := make([]string, 0, len(n.opt.WrittenExclude))
	for _, e := range n.opt.WrittenExclude {
		p, ok := needsCleanPath(strings.TrimRight(e, "/"))
		if !ok || e == "" || p == "." {
			return fmt.Errorf("%w: a -written-exclude must be a relative slash path inside the root", ErrNeedsInput)
		}
		ex = append(ex, p)
	}
	slices.Sort(ex)
	n.opt.WrittenExclude = slices.Compact(ex)
	return nil
}

// needsWrittenStop reports whether b ends a W2 run: ASCII whitespace and
// the note's closed set of delimiters.
func needsWrittenStop(b byte) bool {
	switch b {
	case ' ', '\t', '\n', '\v', '\f', '\r', ']', '[', '"', '\'', '`', '(', ')', ':', ',', ';', '<', '>', '|', '#', '{', '}', '$', '\\':
		return true
	}
	return false
}

// needsWrittenPathByte reports whether b may precede a path: an occurrence
// starts at the beginning of a file or after a byte that is not one.
func needsWrittenPathByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_' || b == '-' || b == '.' || b == '/'
}

// needsWrittenOcc is one W2 occurrence: run is the text as written, its
// trailing dots and slashes not yet removed.
type needsWrittenOcc struct {
	run  string
	file string
	line int
	cut  byte // the byte that ended the run, 0 at the end of the file
}

// needsWrittenScan calls each with the W2 occurrences of provider in data,
// in order: nothing is held past the call.
func needsWrittenScan(data []byte, provider, file string, each func(needsWrittenOcc)) {
	p := []byte(provider + "/")
	line, counted := 1, 0
	for from := 0; ; {
		i := bytes.Index(data[from:], p)
		if i < 0 {
			return
		}
		i += from
		from = i + 1
		if i > 0 && needsWrittenPathByte(data[i-1]) {
			continue
		}
		j := i + len(p)
		for j < len(data) && !needsWrittenStop(data[j]) {
			j++
		}
		if j == i+len(p) {
			continue
		}
		var cut byte
		if j < len(data) {
			cut = data[j]
		}
		line += bytes.Count(data[counted:i], []byte("\n"))
		counted = i
		each(needsWrittenOcc{run: string(data[i:j]), file: file, line: line, cut: cut})
	}
}

// The classes of an occurrence (W3, W3b, W4).
const (
	writtenKept = iota
	writtenGo
	writtenDirectory
	writtenPattern
	writtenMissing
	writtenLink
)

// writtenClass classes one occurrence by the exact entry names of each
// directory under the provider, never by Lstat: a view that folds case (as
// the macOS default file system) or has no Lstat (so fs.Lstat follows links)
// would resolve a spelling no walk lists or a path through a link. Each
// segment must be an entry of its parent, spelled exactly, and its type is
// the entry's: a symbolic link anywhere on the path is a link, never
// followed; a name with no exact entry names nothing.
//
// A .. segment is tested on the run as written, before its trailing dots
// and slashes are removed, so one at the end of the run is not lost; such a
// run is listed as written.
func (n *needsRun) writtenClass(o needsWrittenOcc) (class int, clean, why string) {
	text := strings.TrimRight(o.run, "./")
	switch {
	case strings.ContainsAny(text, "*?"):
		return writtenPattern, text, NeedsWrittenGlob
	case o.cut == '[' || o.cut == '{' || o.cut == '$':
		return writtenPattern, text, NeedsWrittenCut
	case slices.Contains(strings.Split(o.run, "/"), ".."):
		return writtenPattern, o.run, NeedsWrittenDotDot
	}
	clean = path.Clean(text)
	if clean == n.opt.Provider {
		return writtenDirectory, clean, ""
	}
	cur := n.opt.Provider
	rest := strings.Split(strings.TrimPrefix(clean, n.opt.Provider+"/"), "/")
	for i, seg := range rest {
		entries, reason := n.readDir(cur)
		if reason != "" {
			return writtenMissing, clean, ""
		}
		var e fs.DirEntry
		for _, x := range entries {
			if x.Name() == seg {
				e = x
				break
			}
		}
		last := i == len(rest)-1
		switch t := typeOf(e); {
		case e == nil:
			return writtenMissing, clean, ""
		case t&fs.ModeSymlink != 0:
			return writtenLink, clean, ""
		case !last && !t.IsDir():
			return writtenMissing, clean, ""
		case !last:
			cur += "/" + e.Name()
			continue
		case t.IsDir():
			return writtenDirectory, clean, ""
		case !t.IsRegular():
			return writtenMissing, clean, NeedsWrittenIrregular
		case strings.HasSuffix(e.Name(), ".go"):
			return writtenGo, clean, ""
		}
	}
	return writtenKept, clean, ""
}

// typeOf is the type bits of a directory entry, 0 for none.
func typeOf(e fs.DirEntry) fs.FileMode {
	if e == nil {
		return 0
	}
	return e.Type()
}

// written is W1 to W4: the written walk, then the class of each occurrence.
// It runs last, after the check's walk and the widened units, so no time
// it spends is read by another walk and its limits change none.
func (n *needsRun) written() {
	w := &NeedsWritten{WrittenExclude: n.opt.WrittenExclude}
	n.rep.NeedsWritten = w
	w.WrittenRead.Scope = "every regular file under the root outside the provider and written_exclude"
	if len(n.opt.Consumer) > 0 {
		w.WrittenRead.Scope += "; -consumer does not narrow it"
	}
	excluded := func(p string) bool {
		if needsUnder(p, n.opt.Provider) {
			return true
		}
		for _, e := range n.opt.WrittenExclude {
			if needsUnder(p, e) {
				return true
			}
		}
		return false
	}
	unread := func(p, reason string) { w.WrittenUnread = append(w.WrittenUnread, NeedsSkip{Path: p, Reason: reason}) }
	// Each occurrence is classed as its file is read, so only what the
	// report holds outlives the file. The walk is lexical and a file's
	// occurrences come in order, so the first that keeps a file is its
	// smallest (file, line): the chain is that one step.
	classify := func(o needsWrittenOcc) {
		class, clean, why := n.writtenClass(o)
		name := NeedsWrittenName{Path: clean, File: o.file, Line: o.line, Why: why}
		switch class {
		case writtenKept:
			n.keep(clean, clean, "", NeedsWrittenPath, []NeedsStep{{File: o.file, Line: o.line, Kind: NeedsWrittenPath}})
		case writtenGo:
			w.WrittenGo = append(w.WrittenGo, name)
		case writtenDirectory:
			w.WrittenDirectories = append(w.WrittenDirectories, name)
		case writtenPattern:
			w.WrittenPatterns = append(w.WrittenPatterns, name)
		case writtenMissing:
			w.WrittenMissing = append(w.WrittenMissing, name)
		case writtenLink:
			w.WrittenLinks = append(w.WrittenLinks, name)
		}
	}
	count := 0
	stopped := false
	_ = fs.WalkDir(n.fsys, ".", func(q string, d fs.DirEntry, err error) error {
		if err != nil {
			if q != "." {
				unread(q, NeedsWrittenUnreadable)
			}
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if q != "." && (d.Name() == ".git" || excluded(q)) {
				return fs.SkipDir
			}
			return nil
		}
		if excluded(q) || !d.Type().IsRegular() {
			return nil
		}
		if n.ctx.Err() != nil {
			// The deadline: one entry, on the file the walk reached, says
			// that it and every later file in walk order are unread.
			unread(q, NeedsWrittenDeadline)
			stopped = true
			return fs.SkipAll
		}
		if count >= n.opt.MaxFiles {
			unread(q, NeedsWrittenMaxFiles)
			return nil
		}
		count++
		data, reason := n.writtenRead(q)
		w.WrittenRead.Bytes += int64(len(data))
		if reason != "" {
			unread(q, reason)
			return nil
		}
		w.WrittenRead.Files++
		needsWrittenScan(data, n.opt.Provider, q, classify)
		return nil
	})
	if stopped {
		w.WrittenRead.Scope += NeedsWrittenCutScope
	}
	byName := func(a, b NeedsWrittenName) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), strings.Compare(a.Why, b.Why))
	}
	for _, s := range []*[]NeedsWrittenName{&w.WrittenGo, &w.WrittenDirectories, &w.WrittenPatterns, &w.WrittenMissing, &w.WrittenLinks} {
		slices.SortFunc(*s, byName)
		*s = slices.Compact(*s)
		if *s == nil {
			*s = []NeedsWrittenName{}
		}
	}
	slices.SortFunc(w.WrittenUnread, func(a, b NeedsSkip) int { return strings.Compare(a.Path, b.Path) })
	if w.WrittenUnread == nil {
		w.WrittenUnread = []NeedsSkip{}
	}
	if w.WrittenExclude == nil {
		w.WrittenExclude = []string{}
	}
}

// writtenRead reads one file whole under the reader's byte bound; a file
// over it, holding a NUL byte or unreadable is not read, with the reason.
// The bytes returned are those read, for the count.
func (n *needsRun) writtenRead(name string) ([]byte, string) {
	f, err := n.fsys.Open(name)
	if err != nil {
		return nil, NeedsWrittenUnreadable
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(NeedsMaxFileBytes)+1))
	switch {
	case err != nil:
		return data, NeedsWrittenUnreadable
	case len(data) > NeedsMaxFileBytes:
		return data, NeedsWrittenOverBytes
	case bytes.IndexByte(data, 0) >= 0:
		return data, NeedsWrittenNUL
	}
	return data, ""
}
