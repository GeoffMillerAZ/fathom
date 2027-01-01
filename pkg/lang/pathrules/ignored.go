package pathrules

import (
	"bytes"
	"cmp"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// maxIgnoreBytes and maxIgnorePattern bound the work one ignore file can ask
// for. Above either the file or the pattern is not evaluated.
const (
	maxIgnoreBytes   = 1 << 20
	maxIgnorePattern = 4096
)

// The statuses of an IgnoreAnswer. StatusUnknown is the third.
const (
	StatusIgnored    = "ignored"
	StatusNotIgnored = "not-ignored"
)

// IgnoreAnswer says whether the .gitignore files of the tree ignore one path.
// File and Line name the deciding pattern, or the one behind an unknown. A
// not-ignored answer with a line was decided by a negation. Whether git tracks
// the path is not known.
type IgnoreAnswer struct {
	Path   string `json:"path"`
	Status string `json:"status"`
	File   string `json:"file,omitempty"`
	Line   int    `json:"line,omitempty"`
	Reason string `json:"reason,omitempty"` // why the status is unknown
}

// IgnoreGap is an ignore file, or with Line set one of its lines, that is not
// evaluated.
type IgnoreGap struct {
	File   string `json:"file"`
	Line   int    `json:"line,omitempty"`
	Reason string `json:"reason"`
}

// IgnoredReport is the answer of MatchIgnored.
type IgnoredReport struct {
	NotRead     []string       `json:"not_read"` // what git may also use
	Unsupported []IgnoreGap    `json:"unsupported"`
	Paths       []IgnoreAnswer `json:"paths"`
}

// MatchIgnored says for each path, sorted and without repeats, whether the
// .gitignore files from the root of tree down to the path ignore it, matching
// with case. A trailing slash says the path is a directory. The user's global
// excludes, .git/info/exclude, git's configuration and its index are not read.
func MatchIgnored(tree fs.FS, paths ...string) IgnoredReport {
	m := &ignoreTree{tree: tree, dirs: map[string]*ignoreDir{}, parents: map[string]IgnoreAnswer{}}
	report := IgnoredReport{
		NotRead:     []string{".git/info/exclude", "core.excludesFile", "core.ignorecase", "index"},
		Unsupported: []IgnoreGap{},
		Paths:       []IgnoreAnswer{},
	}
	names := make([]string, len(paths))
	for i, p := range paths {
		names[i] = strings.TrimPrefix(p, "./")
	}
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		a := m.answer(name)
		a.Path = name
		report.Paths = append(report.Paths, a)
	}
	for _, d := range m.dirs {
		report.Unsupported = append(report.Unsupported, d.gaps...)
	}
	slices.SortFunc(report.Unsupported, func(a, b IgnoreGap) int {
		return cmp.Or(strings.Compare(a.File, b.File), a.Line-b.Line)
	})
	return report
}

type ignoreTree struct {
	tree    fs.FS
	dirs    map[string]*ignoreDir
	parents map[string]IgnoreAnswer // the verdict on a directory above a path
}

// ignoreDir is one directory: what it holds and what its .gitignore says.
type ignoreDir struct {
	entries  map[string]fs.FileMode
	err      error // the directory was not listed
	patterns []ignorePattern
	gaps     []IgnoreGap
	reason   string // why the .gitignore was not read
}

type ignorePattern struct {
	line     int
	negated  bool
	dirOnly  bool
	baseOnly bool   // no slash: matched against the last segment at any depth
	literal  string // the bytes before the first special one
	glob     []globToken
	// cut is set for "**" right after a literal that is not a slash. Read from
	// the literal on, it would cross directories.
	cut []globToken
	bad string // why the pattern is not evaluated
}

func (m *ignoreTree) dir(name string) *ignoreDir {
	if d := m.dirs[name]; d != nil {
		return d
	}
	d := &ignoreDir{entries: map[string]fs.FileMode{}}
	m.dirs[name] = d
	entries, err := fs.ReadDir(m.tree, cmp.Or(name, "."))
	if err != nil {
		d.err = err
		d.reason = "unreadable"
		d.gaps = []IgnoreGap{{File: path.Join(name, ".gitignore"), Reason: d.reason}}
		return d
	}
	for _, e := range entries {
		d.entries[e.Name()] = e.Type()
	}
	// Git does not follow a linked .gitignore, so only a regular file counts.
	if kind, ok := d.entries[".gitignore"]; !ok || !kind.IsRegular() {
		return d
	}
	file := path.Join(name, ".gitignore")
	content, reason := readIgnore(m.tree, file)
	if reason != "" {
		d.reason = reason
		d.gaps = []IgnoreGap{{File: file, Reason: reason}}
		return d
	}
	d.patterns = ignorePatterns(content)
	for _, p := range d.patterns {
		if p.bad != "" {
			d.gaps = append(d.gaps, IgnoreGap{File: file, Line: p.line, Reason: p.bad})
		}
	}
	return d
}

func readIgnore(tree fs.FS, name string) ([]byte, string) {
	file, err := tree.Open(name)
	if err != nil {
		return nil, "unreadable"
	}
	defer file.Close()
	content, err := io.ReadAll(io.LimitReader(file, maxIgnoreBytes+1))
	if err != nil {
		return nil, "unreadable"
	}
	if len(content) > maxIgnoreBytes {
		return nil, "too-large"
	}
	return content, ""
}

// ignorePatterns reads the lines of a .gitignore file in order.
func ignorePatterns(content []byte) []ignorePattern {
	content = bytes.TrimPrefix(content, []byte("\xef\xbb\xbf"))
	var out []ignorePattern
	for i, line := range strings.Split(string(content), "\n") {
		if line == "" || line[0] == '#' {
			continue
		}
		line = trimTrailingSpaces(strings.TrimSuffix(line, "\r"))
		p := ignorePattern{line: i + 1}
		line, p.negated = strings.CutPrefix(line, "!")
		line, p.dirOnly = strings.CutSuffix(line, "/")
		p.baseOnly = !strings.Contains(line, "/")
		if !p.baseOnly {
			line = strings.TrimPrefix(line, "/")
		}
		if line == "" {
			continue // names nothing
		}
		n := strings.IndexAny(line, `*?[\`)
		if n < 0 {
			n = len(line)
		}
		p.literal = line[:n]
		switch {
		case strings.ContainsRune(line, 0):
			p.literal, _, _ = strings.Cut(p.literal, "\x00")
			p.bad = "NUL byte"
		case len(line) > maxIgnorePattern:
			p.bad = "pattern too long"
		default:
			p.glob, p.bad = compileGlob(line)
			if n > 0 && line[n-1] != '/' && strings.HasPrefix(line[n:], "**") && p.bad == "" {
				p.cut, p.bad = compileGlob(line[n:])
			}
		}
		out = append(out, p)
	}
	return out
}

// trimTrailingSpaces drops the spaces that end a line, unless escaped.
func trimTrailingSpaces(line string) string {
	end := 0
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case ' ':
			continue
		case '\\':
			i++
		}
		end = min(i+1, len(line))
	}
	return line[:end]
}

// matches reports whether p matches rel, a path below the directory of its
// file. The second result is false when that is not known.
func (p ignorePattern) matches(rel string) (bool, bool) {
	if p.baseOnly {
		rel = rel[strings.LastIndexByte(rel, '/')+1:]
	}
	switch {
	case !strings.HasPrefix(rel, p.literal):
		return false, true
	case p.bad != "":
		return false, false
	}
	matched := matchGlob(p.glob, rel)
	// Gits may differ on which reading is right, and the version is not read.
	if p.cut != nil && matchGlob(p.cut, rel[len(p.literal):]) != matched {
		return false, false
	}
	return matched, true
}

// verdict applies the .gitignore files above name, the deepest first and each
// from its last line.
func (m *ignoreTree) verdict(name string, isDir bool) IgnoreAnswer {
	for base := name; base != ""; {
		base = base[:max(strings.LastIndexByte(base, '/'), 0)]
		d := m.dir(base)
		file := path.Join(base, ".gitignore")
		if d.reason != "" {
			return IgnoreAnswer{Status: StatusUnknown, File: file, Reason: d.reason}
		}
		rel := strings.TrimPrefix(name[len(base):], "/")
		for _, p := range slices.Backward(d.patterns) {
			if p.dirOnly && !isDir {
				continue
			}
			matched, known := p.matches(rel)
			switch {
			case !known:
				return IgnoreAnswer{Status: StatusUnknown, File: file, Line: p.line, Reason: "unsupported-pattern"}
			case matched && p.negated:
				return IgnoreAnswer{Status: StatusNotIgnored, File: file, Line: p.line}
			case matched:
				return IgnoreAnswer{Status: StatusIgnored, File: file, Line: p.line}
			}
		}
	}
	return IgnoreAnswer{Status: StatusNotIgnored}
}

// answer decides the directories above name from the root down. An ignored one
// decides the path, which nothing below can include again.
func (m *ignoreTree) answer(name string) IgnoreAnswer {
	unknown := func(reason string) IgnoreAnswer { return IgnoreAnswer{Status: StatusUnknown, Reason: reason} }
	name, slash := strings.CutSuffix(name, "/")
	if !fs.ValidPath(name) || name == "." {
		return unknown("invalid-path")
	}
	parts := strings.Split(name, "/")
	if slices.Contains(parts, ".git") {
		return unknown("git-directory")
	}
	dir := ""
	for i, part := range parts {
		d := m.dir(dir)
		kind, found := d.entries[part]
		child := path.Join(dir, part)
		if i == len(parts)-1 {
			switch {
			case d.err != nil:
				// The kind of the path is not known.
			case found && slash && !kind.IsDir():
				return unknown("not-a-directory")
			case found || slash:
				return m.verdict(child, slash || kind.IsDir())
			}
			asFile := m.verdict(child, false)
			if asFile != m.verdict(child, true) {
				return unknown("kind-unknown")
			}
			return asFile
		}
		switch {
		case found && kind&fs.ModeSymlink != 0:
			return unknown("beyond-a-link")
		case found && !kind.IsDir():
			return unknown("beyond-a-file")
		}
		above, seen := m.parents[child]
		if !seen {
			above = m.verdict(child, true)
			m.parents[child] = above
		}
		if above.Status != StatusNotIgnored {
			return above
		}
		// A path absent from a successful listing inherits the rules above
		// it. Never look it up by name. A listed directory that disappears
		// during the walk is unreadable, even if ReadDir says not found.
		if !found && m.dirs[child] == nil {
			m.dirs[child] = &ignoreDir{}
		}
		// Another repository starts here, and what it ignores is its own.
		if _, nested := m.dir(child).entries[".git"]; nested {
			return unknown("nested-repository")
		}
		dir = child
	}
	return unknown("invalid-path")
}

// IgnoredDirs returns the test MatchIgnored puts to a directory of tree, for a
// walk that asks one directory at a time. An unknown answer is false. The
// returned function is not safe for concurrent use.
func IgnoredDirs(tree fs.FS) func(dir string) bool {
	m := &ignoreTree{tree: tree, dirs: map[string]*ignoreDir{}, parents: map[string]IgnoreAnswer{}}
	return func(dir string) bool { return m.answer(dir+"/").Status == StatusIgnored }
}
