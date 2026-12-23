package change

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// Limits of one trace and of the tree it is matched against.
const (
	PackTraceMaxBytes   = 16 << 20
	packTraceMaxEntries = 1 << 18
)

// Written shapes of a frame.
const (
	TraceGo     = "go"
	TracePython = "python"
	TraceNode   = "node"
)

// TraceRefusal is why a trace gave no anchors. It holds no text of the trace.
// Provisional.
type TraceRefusal struct {
	Reason string // "no-frame", "too-large", "tree-too-large"
}

func (r *TraceRefusal) Error() string { return fmt.Sprintf("trace refused: %s", r.Reason) }

// TraceFrame is one frame of a trace that is in the tree. TraceLine is the line
// of the trace that writes it. Provisional.
type TraceFrame struct {
	Path      string `json:"path"`
	Line      int    `json:"line"`
	Format    string `json:"format"`
	TraceLine int    `json:"trace_line"`
}

// TraceResult is what a trace says about a tree. Read counts every frame the
// trace writes, and is Frames, External, Ambiguous and Stale together. Gaps
// names each tree file an ambiguous frame may mean, each stale line, and what
// was not read. Provisional.
type TraceResult struct {
	Anchors   []PackAnchor
	Frames    []TraceFrame
	Gaps      []PackGap
	Read      int
	External  int
	Ambiguous int
	Stale     int
}

// writtenFrame is a frame as the trace writes it. It never leaves this file.
type writtenFrame struct {
	path, function, format string
	line, traceLine        int
}

var (
	goFrame     = regexp.MustCompile(`^\t+(\S.*\.(?:go|s)):(\d+)(?: \+0x[0-9a-f]+)?(?: fp=\S.*)?$`)
	pythonFrame = regexp.MustCompile(`^\s*File "(.+)", line (\d+)(?:, in .*)?$`)
	nodeCalled  = regexp.MustCompile(`^\s*at .*?\((.+):(\d+):\d+\)(?: \{)?$`)
	nodeBare    = regexp.MustCompile(`^\s*at (?:async )?(\S.*):(\d+):\d+(?: \{)?$`)
	// The margin CPython draws beside the members of an ExceptionGroup.
	groupMargin  = regexp.MustCompile(`^ *\| ?`)
	pythonStdlib = regexp.MustCompile(`(?i)(?:^|/)(?:lib/python\d+\.\d+|python\d+/lib)/`)
)

// scanTrace reads every frame, nearest the failure first. Each line is matched
// by one written shape. Python prints the failing frame last, so each of its
// tracebacks is reversed, and the tracebacks keep their order.
func scanTrace(trace []byte) []writtenFrame {
	var out, python []writtenFrame
	flush := func() {
		slices.Reverse(python)
		out = append(out, python...)
		python = python[:0]
	}
	function := ""
	for i, raw := range bytes.Split(trace, []byte("\n")) {
		line := strings.TrimRight(string(raw), "\r")
		add := func(to *[]writtenFrame, format, written, number, function string) {
			if n, err := strconv.Atoi(number); err == nil && n > 0 {
				*to = append(*to, writtenFrame{path: written, function: function, format: format, line: n, traceLine: i + 1})
			}
		}
		plain := groupMargin.ReplaceAllString(line, "")
		if m := pythonFrame.FindStringSubmatch(plain); m != nil {
			add(&python, TracePython, m[1], m[2], "")
			continue
		}
		// A source or caret line is indented. Anything else ends a traceback.
		if len(python) > 0 && (strings.Contains(plain, "Traceback (most recent call last)") ||
			strings.TrimSpace(plain) != "" && !strings.HasPrefix(plain, " ")) {
			flush()
		}
		if m := goFrame.FindStringSubmatch(line); m != nil {
			// "created by" says where a goroutine started, which is no frame of its stack.
			if strings.HasSuffix(function, ")") && !strings.HasPrefix(function, "created by ") {
				add(&out, TraceGo, m[1], m[2], function)
			}
			function = ""
			continue
		}
		function = line
		m := nodeCalled.FindStringSubmatch(line)
		if m == nil {
			m = nodeBare.FindStringSubmatch(line)
		}
		if m != nil {
			add(&out, TraceNode, m[1], m[2], "")
		}
	}
	flush()
	return out
}

// traceTree is the regular files of a tree, by base name.
type traceTree struct {
	names   map[string][]string
	modules []string // Go module paths the tree declares
}

func readTraceTree(ctx context.Context, tree fs.FS) (traceTree, []PackGap, error) {
	out := traceTree{names: map[string][]string{}}
	gaps := []PackGap{}
	entries := 0
	err := fs.WalkDir(tree, ".", func(name string, d fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			gaps = append(gaps, PackGap{Path: name, Reason: "unreadable"})
			return nil
		}
		if entries++; entries > packTraceMaxEntries {
			return &TraceRefusal{Reason: "tree-too-large"}
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "node_modules" {
				return fs.SkipDir
			}
			// A virtual environment holds other projects' code.
			if _, err := fs.Lstat(tree, path.Join(name, "pyvenv.cfg")); err == nil && name != "." {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		out.names[d.Name()] = append(out.names[d.Name()], name)
		if d.Name() == "go.mod" {
			data, ok := readTraceFile(tree, name)
			if !ok {
				gaps = append(gaps, PackGap{Path: name, Reason: "unreadable"})
			}
			for line := range strings.Lines(string(data)) {
				if f := strings.Fields(line); len(f) >= 2 && f[0] == "module" {
					out.modules = append(out.modules, strings.Trim(f[1], `"`))
				}
			}
		}
		return nil
	})
	return out, gaps, err
}

func readTraceFile(tree fs.FS, name string) ([]byte, bool) {
	info, err := fs.Lstat(tree, name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > lang.DefaultMaxFileBytes {
		return nil, false
	}
	data, err := fs.ReadFile(tree, name)
	return data, err == nil
}

// standardGo says that a function belongs to the Go toolchain: its package path
// starts with no domain and with no module of the tree.
func (t traceTree) standardGo(function string) bool {
	if len(t.modules) == 0 {
		return false
	}
	name, _, _ := strings.Cut(function, "(")
	first, _, slash := strings.Cut(name, "/")
	if !slash {
		first, _, _ = strings.Cut(first, ".")
		if first == "main" {
			return false
		}
	} else if strings.Contains(first, ".") {
		return false
	}
	return !slices.ContainsFunc(t.modules, func(m string) bool {
		return strings.HasPrefix(function, m+".") || strings.HasPrefix(function, m+"/") || strings.HasPrefix(function, m+"_test.")
	})
}

// match lists the tree files that share the longest run of whole trailing path
// segments with a frame: the file name and one directory at least, or a file at
// the root. None means the frame is outside the tree.
func (t traceTree) match(f writtenFrame) []string {
	written := f.path
	if rest, ok := strings.CutPrefix(written, "file://"); ok {
		if decoded, err := url.PathUnescape(rest); err == nil {
			written = decoded
		}
	} else if strings.HasPrefix(written, "node:") || strings.HasPrefix(written, "<") || strings.Contains(written, "://") {
		return nil
	}
	written = path.Clean(strings.ReplaceAll(written, `\`, "/"))
	// installed is how many segments a frame of an installed package must share.
	installed := 0
	switch f.format {
	case TraceGo:
		// The module cache writes module@version.
		if strings.Contains(written, "@v") || t.standardGo(f.function) {
			return nil
		}
	case TraceNode:
		if slices.Contains(strings.Split(written, "/"), "node_modules") {
			return nil
		}
	case TracePython:
		found := false
		for _, marker := range []string{"site-packages/", "dist-packages/"} {
			if _, rest, ok := strings.Cut(written, marker); ok {
				installed, found = strings.Count(rest, "/")+1, true
			}
		}
		if !found && pythonStdlib.MatchString(written) {
			return nil
		}
	}
	segments := strings.Split(written, "/")
	var out []string
	best := 0
	for _, candidate := range t.names[segments[len(segments)-1]] {
		parts := strings.Split(candidate, "/")
		n := 0
		for n < len(parts) && n < len(segments) && parts[len(parts)-1-n] == segments[len(segments)-1-n] {
			n++
		}
		if n < 2 && len(parts) > 1 || n < installed {
			continue
		}
		if n > best {
			best, out = n, out[:0]
		}
		if n == best {
			out = append(out, candidate)
		}
	}
	slices.Sort(out)
	return out
}

// ReadTraceAnchors turns the frames of a Go panic, a Python traceback or a Node
// stack into lines of tree, nearest the failure first. It returns positions
// only, and refuses with a *TraceRefusal a trace that writes no frame it can
// read. Provisional.
func ReadTraceAnchors(ctx context.Context, tree fs.FS, trace []byte) (TraceResult, error) {
	if len(trace) > PackTraceMaxBytes {
		return TraceResult{}, &TraceRefusal{Reason: "too-large"}
	}
	written := scanTrace(trace)
	if len(written) == 0 {
		return TraceResult{}, &TraceRefusal{Reason: "no-frame"}
	}
	files, gaps, err := readTraceTree(ctx, tree)
	if err != nil {
		return TraceResult{}, err
	}
	out := TraceResult{Anchors: []PackAnchor{}, Frames: []TraceFrame{}, Gaps: gaps, Read: len(written)}
	lines := map[string]int{} // -1 for a file that was not read
	for _, f := range written {
		found := files.match(f)
		switch {
		case len(found) == 0:
			out.External++
			continue
		case len(found) > 1:
			out.Ambiguous++
			for _, name := range found {
				out.Gaps = append(out.Gaps, PackGap{Path: name, Line: f.line, Reason: "ambiguous"})
			}
			continue
		}
		name := found[0]
		count, ok := lines[name]
		if !ok {
			count = -1
			if data, read := readTraceFile(tree, name); read {
				count = bytes.Count(data, []byte("\n"))
				if len(data) > 0 && data[len(data)-1] != '\n' {
					count++
				}
			}
			lines[name] = count
		}
		// A file that was not read may hold the line, so the frame stands.
		if count < 0 {
			out.Gaps = append(out.Gaps, PackGap{Path: name, Line: f.line, Reason: "unreadable"})
		} else if f.line > count {
			out.Stale++
			out.Gaps = append(out.Gaps, PackGap{Path: name, Line: f.line, Reason: "stale"})
			continue
		}
		out.Frames = append(out.Frames, TraceFrame{Path: name, Line: f.line, Format: f.format, TraceLine: f.traceLine})
		out.Anchors = append(out.Anchors, PackAnchor{Path: name, Line: f.line, EndLine: f.line, Rank: len(out.Anchors) + 1})
	}
	slices.SortFunc(out.Gaps, func(a, b PackGap) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Reason, b.Reason))
	})
	out.Gaps = slices.Compact(out.Gaps)
	return out, nil
}
