package view

import (
	"bytes"
	"errors"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// maxInstructionEntries bounds the tree listing that mentions are checked against.
const maxInstructionEntries = 1 << 18

// InstructionFile is one instruction file in the tree. Mentions is nil unless Status is "read".
// A row for a folder says its instruction files could not be listed.
type InstructionFile struct {
	Path     string               `json:"path"`
	Status   string               `json:"status"` // read or unknown
	Reason   string               `json:"reason,omitempty"`
	Mentions []InstructionMention `json:"mentions,omitzero"`
}

// InstructionMention is one place an instruction file names a path. It holds the written text only
// through Path, which is set for a present path alone.
type InstructionMention struct {
	Line   int    `json:"line"`
	Form   string `json:"form"`   // link, import or code
	Status string `json:"status"` // present, missing, pattern, outside or unknown
	// From says where a present path was found: from the file's folder or from the root.
	From string `json:"from,omitempty"`
	Path string `json:"path,omitempty"`
	// Reason says why unknown: skipped-path, name-elsewhere, no-extension or folder-not-found.
	Reason string `json:"reason,omitempty"`
}

// ReadInstructionPaths reads AGENTS.md, CLAUDE.md, GEMINI.md, .github/copilot-instructions.md and
// .cursor/rules/*.mdc under fsys and checks the paths they name against the names in fsys: link
// targets, @path imports and code spans shaped like a path. A missing path is a candidate for a
// stale instruction and not an error.
//
// A code span is shaped like a path when it has no space and either is a file name in the tree or
// has a slash. A span with a slash that is not in the tree must also start with ./, ../, / or ~,
// end with a slash, hold a pattern character, have a last part with a lower case extension, or
// start with a folder that is in the tree.
//
// An @path import that is not in the tree has a slash or the extension of a text file, so that a
// decorator name is not one. A code span that is not in the tree reads missing only when its last
// part has a lower case extension or it ends with a slash, and the folder that would hold it is in
// the tree. Otherwise it reads unknown: it can be a module specifier or a path in another system.
//
// Provisional: see the package comment.
func ReadInstructionPaths(fsys fs.FS) []InstructionFile {
	tree, names, reason := listInstructionTree(fsys)
	if reason != "" {
		return []InstructionFile{{Path: ".", Status: "unknown", Reason: reason}}
	}
	out := []InstructionFile{}
	for _, name := range names {
		if tree.dirs[name] || name == "." {
			out = append(out, InstructionFile{Path: name, Status: "unknown", Reason: "unreadable"})
			continue
		}
		src, reason := readMCPFile(fsys, name)
		if reason == "absent" {
			reason = "unreadable" // a link to nothing is in the tree
		}
		if reason != "" {
			out = append(out, InstructionFile{Path: name, Status: "unknown", Reason: reason})
			continue
		}
		out = append(out, InstructionFile{Path: name, Status: "read", Mentions: tree.mentions(path.Dir(name), src)})
	}
	return out
}

// instructionTree is the tree listing. unread names the paths whose contents are not listed: links,
// version control folders, empty folders such as an unfetched submodule and unreadable folders.
type instructionTree struct {
	dirs, files, unread, bases map[string]bool
}

func instructionName(name string) bool {
	switch path.Base(name) {
	case "AGENTS.md", "CLAUDE.md", "GEMINI.md":
		return true
	}
	return name == ".github/copilot-instructions.md" ||
		path.Ext(name) == ".mdc" && strings.HasSuffix("/"+path.Dir(name), "/.cursor/rules")
}

// listInstructionTree lists fsys and the instruction files and unreadable folders in it, in order.
func listInstructionTree(fsys fs.FS) (instructionTree, []string, string) {
	tree := instructionTree{map[string]bool{".": true}, map[string]bool{}, map[string]bool{}, map[string]bool{}}
	names := []string{}
	seen := 0
	full := errors.New("full")
	err := fs.WalkDir(fsys, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			tree.unread[name] = true
			names = append(names, name)
			return nil
		}
		if name == "." {
			return nil
		}
		if seen++; seen > maxInstructionEntries {
			return full
		}
		tree.bases[entry.Name()] = true
		switch {
		case slices.Contains([]string{".git", ".hg", ".svn", ".bzr"}, entry.Name()):
			tree.unread[name] = true
			if entry.IsDir() {
				return fs.SkipDir
			}
		case entry.IsDir():
			tree.dirs[name] = true
			if list, err := fs.ReadDir(fsys, name); err == nil && len(list) == 0 {
				tree.unread[name] = true
			}
		default:
			if instructionName(name) {
				names = append(names, name)
			}
			if entry.Type().IsRegular() {
				tree.files[name] = true
			} else {
				tree.unread[name] = true
			}
		}
		return nil
	})
	if err != nil {
		return tree, nil, "inventory-limit"
	}
	slices.Sort(names)
	return tree, slices.Compact(names), ""
}

var (
	lineSuffix   = regexp.MustCompile(`(:\d+(-\d+)?(:\d+)?|#.*)$`)
	urlScheme    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]+:`)
	importAt     = regexp.MustCompile("^@[^\\s`]+")
	extension    = regexp.MustCompile(`\.[a-z][a-z0-9]{0,7}$`)
	textFile     = regexp.MustCompile(`\.(md|mdc|mdx|txt|json|ya?ml|toml)$`)
	domainPrefix = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)*\.(com|org|net|io|dev|in)(/|$)`)
)

const patternBytes = "*?[{<$"

// mentions parses src as CommonMark and resolves what it names from the folder dir.
func (t instructionTree) mentions(dir string, src []byte) []InstructionMention {
	out := []InstructionMention{}
	starts := []int{0}
	for i, c := range src {
		if c == '\n' {
			starts = append(starts, i+1)
		}
	}
	add := func(offset int, form, written string) {
		if m, ok := t.resolve(dir, form, written); ok {
			line, found := slices.BinarySearch(starts, offset)
			if found {
				line++
			}
			m.Line = line
			out = append(out, m)
		}
	}
	doc := goldmark.New().Parser().Parse(text.NewReader(src))
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *ast.Link:
			add(inlineOffset(n), "link", string(v.Destination))
		case *ast.Image:
			add(inlineOffset(n), "link", string(v.Destination))
		case *ast.CodeSpan:
			var span []byte
			for c := v.FirstChild(); c != nil; c = c.NextSibling() {
				if leaf, ok := c.(*ast.Text); ok {
					span = append(span, leaf.Segment.Value(src)...)
				}
			}
			add(inlineOffset(n), "code", string(span))
			return ast.WalkSkipChildren, nil
		case *ast.Text:
			segment := v.Segment
			for i := segment.Start; i < segment.Stop; i++ {
				if src[i] != '@' || i > 0 && !bytes.ContainsRune([]byte(" \t\r\n("), rune(src[i-1])) {
					continue
				}
				if found := importAt.Find(src[i:]); found != nil {
					add(i, "import", strings.TrimRight(string(found[1:]), ".,;:!?)]"))
				}
			}
		}
		return ast.WalkContinue, nil
	})
	return out
}

// inlineOffset is where an inline node's first text starts. A node with no text, such as an empty
// link, takes the text before it or the start of its block.
func inlineOffset(n ast.Node) int {
	var first func(ast.Node) (int, bool)
	first = func(n ast.Node) (int, bool) {
		if leaf, ok := n.(*ast.Text); ok {
			return leaf.Segment.Start, true
		}
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			if at, ok := first(c); ok {
				return at, true
			}
		}
		return 0, false
	}
	if at, ok := first(n); ok {
		return at
	}
	for p := n.PreviousSibling(); p != nil; p = p.PreviousSibling() {
		if at, ok := first(p); ok {
			return at
		}
	}
	for p := n.Parent(); p != nil; p = p.Parent() {
		if p.Type() == ast.TypeBlock && p.Lines().Len() > 0 {
			return p.Lines().At(0).Start
		}
	}
	return 0
}

// resolve gives the status of one written path, and false when the text does not name a path.
func (t instructionTree) resolve(dir, form, written string) (InstructionMention, bool) {
	m := InstructionMention{Form: form}
	var target string
	switch form {
	case "link":
		target, _, _ = strings.Cut(written, "#")
		target, _, _ = strings.Cut(target, "?")
		if decoded, err := url.PathUnescape(target); err == nil {
			target = decoded
		}
		target = lineSuffix.ReplaceAllString(target, "")
	default:
		target = lineSuffix.ReplaceAllString(written, "")
		if strings.ContainsAny(target, " \t\r\n") || form == "code" && strings.HasPrefix(target, "@") {
			return m, false
		}
	}
	if target == "" || urlScheme.MatchString(target) || strings.HasPrefix(target, "//") {
		return m, false
	}
	slash := strings.Contains(target, "/")
	if form == "code" && !slash && !t.bases[target] {
		return m, false
	}
	folder := strings.HasSuffix(target, "/")
	dotted := strings.HasPrefix(target, "./") || strings.HasPrefix(target, "../")
	inside := false
	rooted := false // the first part is a folder in the tree
	held := false   // the folder that would hold the path is in the tree
	for _, base := range []struct{ from, dir string }{{"file", dir}, {"root", "."}} {
		if absolutePath(target) {
			break
		}
		name := path.Join(base.dir, target)
		if !fs.ValidPath(name) {
			continue
		}
		inside = true
		if t.dirs[name] || t.files[name] && !folder {
			m.Status, m.From, m.Path = "present", base.from, name
			return m, true
		}
		// Git never lists its own folder, whether or not one is on disk.
		for p := name; p != "."; p = path.Dir(p) {
			if t.unread[p] || path.Base(p) == ".git" {
				m.Status, m.Reason = "unknown", "skipped-path"
				return m, true
			}
		}
		first, _, _ := strings.Cut(target, "/")
		rooted = rooted || slash && t.dirs[path.Join(base.dir, first)]
		held = held || t.dirs[path.Dir(name)]
	}
	pattern := strings.ContainsAny(target, patternBytes) || strings.Contains(target, "...")
	absolute := absolutePath(target)
	switch {
	case domainPrefix.MatchString(target):
		return m, false
	case form == "code" && slash && !(absolute || dotted || folder || pattern || rooted || extension.MatchString(target)):
		return m, false
	case form == "code" && !absolute && !pattern && strings.ContainsAny(target, `()=,;|&"'\:`):
		return m, false
	case form == "import" && !(extension.MatchString(target) && (slash || textFile.MatchString(target)) || absolute || dotted):
		return m, false
	case absolute || !inside:
		m.Status = "outside"
	case pattern:
		m.Status = "pattern"
	case form == "code" && !slash:
		m.Status, m.Reason = "unknown", "name-elsewhere"
	case form == "code" && !folder && !extension.MatchString(target):
		m.Status, m.Reason = "unknown", "no-extension"
	case form == "code" && !held:
		m.Status, m.Reason = "unknown", "folder-not-found"
	default:
		m.Status = "missing"
	}
	return m, true
}
