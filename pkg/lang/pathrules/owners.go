package pathrules

import (
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// maxOwnersBytes is the size above which GitHub does not load the file.
const maxOwnersBytes = 3 << 20

// ownerLocations is GitHub's search order. The first file found is used.
var ownerLocations = []string{".github/CODEOWNERS", "CODEOWNERS", "docs/CODEOWNERS"}

// The statuses of an Answer.
const (
	StatusOwned        = "owned"
	StatusNoRule       = "no-rule"
	StatusWithoutOwner = "rule-without-owner"
	StatusUnknown      = "unknown"
)

// Owner is one owner of a winning rule. An email owner has no handle: the
// address is not kept.
type Owner struct {
	Kind   string `json:"kind"`             // "handle" or "email"
	Handle string `json:"handle,omitempty"` // "@user" or "@org/team"
}

// Answer says who owns one path.
type Answer struct {
	Path   string  `json:"path"`
	Status string  `json:"status"`
	Line   int     `json:"line,omitempty"` // the winning line, or the line behind an unknown
	Owners []Owner `json:"owners,omitempty"`
	Reason string  `json:"reason,omitempty"` // why the status is unknown
}

// Skipped is a line that is not evaluated.
type Skipped struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

// OwnersReport is the answer of MatchOwners.
type OwnersReport struct {
	File        string    `json:"file,omitempty"` // the CODEOWNERS file used
	Ignored     []string  `json:"ignored"`        // later files GitHub does not read
	Reason      string    `json:"reason,omitempty"`
	Unsupported []Skipped `json:"unsupported"`
	Paths       []Answer  `json:"paths"`
}

var (
	handleOwner = regexp.MustCompile(`^@[A-Za-z0-9_-]+(/[A-Za-z0-9._-]+)?$`)
	emailOwner  = regexp.MustCompile(`^[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+$`)
)

// MatchOwners reads the CODEOWNERS file of tree and answers for each path,
// sorted and without repeats. An answer is unknown when the file, the path, or
// a line that could have won was not read.
func MatchOwners(tree fs.FS, paths ...string) OwnersReport {
	report := OwnersReport{Ignored: []string{}, Unsupported: []Skipped{}, Paths: []Answer{}}
	var content []byte
	root, rootErr := fs.ReadDir(tree, ".")
	for _, location := range ownerLocations {
		var found bool
		err := rootErr
		if err == nil {
			found, err = present(tree, root, location)
		}
		switch {
		case err != nil && report.File == "":
			report.File, report.Reason = location, "unreadable"
		case !found:
		case report.File != "":
			report.Ignored = append(report.Ignored, location)
		default:
			report.File = location
			content, report.Reason = readOwners(tree, location)
		}
	}
	var lines []ownerLine
	if report.Reason == "" {
		lines = ownerLines(Parse(content))
		for _, l := range lines {
			if l.skip != "" {
				report.Unsupported = append(report.Unsupported, Skipped{Line: l.rule.Line, Reason: l.skip})
			}
		}
	}
	names := make([]string, len(paths))
	for i, p := range paths {
		names[i] = strings.TrimPrefix(p, "./")
	}
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		a := Answer{Path: name, Status: StatusUnknown, Reason: report.Reason}
		if report.Reason == "" {
			a = answer(tree, lines, name)
		}
		report.Paths = append(report.Paths, a)
	}
	return report
}

// present reports whether location is in tree under exactly that name.
func present(tree fs.FS, root []fs.DirEntry, location string) (bool, error) {
	entries := root
	// Each candidate is either at the root or one directory below it.
	// Stat on the directory would follow a link before we could reject it.
	if dir := path.Dir(location); dir != "." {
		i := slices.IndexFunc(root, func(e fs.DirEntry) bool { return e.Name() == dir })
		if i < 0 {
			return false, nil
		}
		if root[i].Type()&fs.ModeSymlink != 0 {
			return false, fs.ErrInvalid
		}
		if !root[i].IsDir() {
			return false, nil
		}
		var err error
		entries, err = fs.ReadDir(tree, dir)
		if err != nil {
			return false, err
		}
	}
	return slices.ContainsFunc(entries, func(e fs.DirEntry) bool {
		return e.Name() == path.Base(location) && !e.IsDir()
	}), nil
}

// readOwners returns the file's content, or why it was not read. A link is not
// followed.
func readOwners(tree fs.FS, location string) ([]byte, string) {
	entries, err := fs.ReadDir(tree, path.Dir(location))
	if err != nil {
		return nil, "unreadable"
	}
	for _, e := range entries {
		if e.Name() == path.Base(location) && !e.Type().IsRegular() {
			return nil, "not-a-regular-file"
		}
	}
	file, err := tree.Open(location)
	if err != nil {
		return nil, "unreadable"
	}
	defer file.Close()
	content, err := io.ReadAll(io.LimitReader(file, maxOwnersBytes+1))
	if err != nil {
		return nil, "unreadable"
	}
	if len(content) > maxOwnersBytes {
		return nil, "too-large"
	}
	return content, ""
}

// ownerLine is a rule, or with skip set a line that is not evaluated.
type ownerLine struct {
	rule Rule
	skip string
}

// ownerLines returns the file's rules and skipped lines in line order.
func ownerLines(f *File) []ownerLine {
	var lines []ownerLine
	for _, u := range f.unsupported {
		lines = append(lines, ownerLine{rule: Rule{Line: u.Line}, skip: u.Reason})
	}
	for _, r := range f.rules {
		lines = append(lines, ownerLine{rule: r, skip: unsureReason(r.Pattern)})
	}
	slices.SortFunc(lines, func(a, b ownerLine) int { return a.rule.Line - b.rule.Line })
	return lines
}

// unsureReason names why the meaning of a pattern Match accepts is not known.
func unsureReason(pattern string) string {
	switch {
	case strings.Trim(pattern, "/") == "" || pattern == "**/":
		return "pattern names no file or directory"
	case strings.Contains(pattern, "//"):
		return "empty path segment"
	case strings.Contains(pattern, "***"):
		return "three asterisks"
	case strings.Contains(pattern, "#"):
		return "# inside a pattern"
	case strings.ContainsFunc(pattern, func(r rune) bool { return !unicode.IsPrint(r) }):
		return "unprintable character"
	}
	return ""
}

// answer walks the lines from the last one and stops at the first that wins or
// could have won.
func answer(tree fs.FS, lines []ownerLine, name string) Answer {
	unknown := func(reason string, line int) Answer {
		return Answer{Path: name, Status: StatusUnknown, Reason: reason, Line: line}
	}
	if !fs.ValidPath(name) || name == "." {
		return unknown("invalid-path", 0)
	}
	if info, err := fs.Stat(tree, name); err == nil && info.IsDir() {
		return unknown("is-a-directory", 0)
	}
	parts := pathSegments(name)
	for _, l := range slices.Backward(lines) {
		if l.skip != "" {
			return unknown("unsupported-line", l.rule.Line)
		}
		segs, dirOnly := compilePattern(l.rule.Pattern)
		cascade := cascades(segs, dirOnly)
		if !matchSegments(segs, parts, dirOnly, cascade) {
			// GitHub documents "docs/*" only. Whether "src/x*" owns what is
			// under a directory it matches is not known.
			if !cascade && segs[len(segs)-1] != "*" && matchSegments(segs, parts, dirOnly, true) {
				return unknown("directory-under-wildcard", l.rule.Line)
			}
			continue
		}
		a := Answer{Path: name, Status: StatusWithoutOwner, Line: l.rule.Line}
		for _, o := range l.rule.Owners {
			switch {
			case handleOwner.MatchString(o):
				a.Owners = append(a.Owners, Owner{Kind: "handle", Handle: o})
			case emailOwner.MatchString(o):
				a.Owners = append(a.Owners, Owner{Kind: "email"})
			default:
				return unknown("owner-syntax", l.rule.Line)
			}
			a.Status = StatusOwned
		}
		return a
	}
	return Answer{Path: name, Status: StatusNoRule}
}
