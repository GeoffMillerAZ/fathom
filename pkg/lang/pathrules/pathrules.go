// Package pathrules is provisional: it matches GitHub CODEOWNERS and
// .gitignore patterns against repository paths and says which line decides. It
// imports the standard library only.
//
// MatchIgnored follows git's own rules for .gitignore files. What follows here
// is CODEOWNERS.
//
// Patterns follow GitHub's CODEOWNERS semantics, which are gitignore's
// anchoring rules:
//   - A leading slash anchors the pattern at the repository root:
//     "/docs/" is the root docs directory and nothing nested.
//   - A slash inside the pattern anchors it too: "docs/*" and
//     "internal/auth/token.go" match from the root only.
//   - A pattern with no slash, or only a trailing one, matches at any depth:
//     "*.go", "README.md", "apps/" (a directory named apps anywhere).
//   - A trailing slash (or a literal name) owns everything under that
//     directory. A trailing wildcard segment ("docs/*") owns that level only.
//   - "**" matches any run of directories: "docs/**", "a/**/b.txt".
//   - "*" alone matches every path.
//
// Syntax GitHub does not honor (a "!" negation, "[...]" character ranges,
// backslash escapes) and GitLab's "[Section]" headers is not approximated: the
// line is reported by Unsupported with its line number.
//
// Inline comments and full-line comments are skipped.
package pathrules

import (
	"path"
	"strings"
)

// Rule is one CODEOWNERS entry. A rule with no owner clears ownership.
type Rule struct {
	Line    int // 1-based
	Pattern string
	Owners  []string // as written
}

// Unsupported is a CODEOWNERS line whose syntax is not evaluated. It matches
// nothing. It is named rather than approximated.
type Unsupported struct {
	Line   int    // 1-based line in the CODEOWNERS file
	Text   string // the line, trimmed, inline comment removed
	Reason string // what is not supported
}

// File holds the parsed lines of a CODEOWNERS file.
type File struct {
	rules       []Rule
	unsupported []Unsupported
}

// Parse parses the content of a CODEOWNERS file.
func Parse(content []byte) *File {
	f := &File{}
	for i, line := range strings.Split(string(content), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		for _, mark := range []string{" #", "\t#"} {
			if idx := strings.Index(line, mark); idx >= 0 {
				line = strings.TrimSpace(line[:idx])
			}
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if reason := unsupportedReason(fields[0]); reason != "" {
			f.unsupported = append(f.unsupported, Unsupported{Line: i + 1, Text: line, Reason: reason})
			continue
		}
		r := Rule{Line: i + 1, Pattern: fields[0]}
		if len(fields) > 1 {
			r.Owners = fields[1:]
		}
		f.rules = append(f.rules, r)
	}
	return f
}

// Rules returns the evaluated rules in file order. The slice is a copy.
func (f *File) Rules() []Rule { return append([]Rule(nil), f.rules...) }

// Unsupported returns the lines that are not evaluated, in file order. The
// slice is a copy.
func (f *File) Unsupported() []Unsupported { return append([]Unsupported(nil), f.unsupported...) }

// For returns the last rule that matches filePath, and false when none does.
// It does not look at unsupported lines. MatchOwners does.
func (f *File) For(filePath string) (Rule, bool) {
	filePath = strings.TrimPrefix(strings.TrimPrefix(filePath, "./"), "/")
	for i := len(f.rules) - 1; i >= 0; i-- {
		if Match(f.rules[i].Pattern, filePath) {
			r := f.rules[i]
			r.Owners = append([]string(nil), r.Owners...)
			return r, true
		}
	}
	return Rule{}, false
}

// unsupportedReason names why the first token of a rule line is not a
// pattern this package evaluates, or returns "" when it is.
func unsupportedReason(token string) string {
	switch {
	case strings.HasPrefix(token, "[") || strings.HasPrefix(token, "^["):
		return "GitLab section header"
	case strings.HasPrefix(token, "!"):
		return "negation (!) is not supported by CODEOWNERS"
	case strings.Contains(token, "\\"):
		return "backslash escapes are not supported by CODEOWNERS"
	case strings.Contains(token, "["):
		return "character ranges ([...]) are not supported by CODEOWNERS"
	}
	return ""
}

// Match reports whether filePath (repo-relative, slash-separated, a file) is
// matched by pattern. See the package comment for the rules.
//
// The pattern is split into segments, each matched with path.Match. "**" is a
// segment of its own that spans any number of directories. An unanchored
// pattern (no leading or inner slash) is the same pattern behind "**/", so it
// matches at any depth. A pattern that is spent while path segments remain
// matched a directory, and owns what is under it, unless its last segment is a
// wildcard and it has no trailing slash ("docs/*").
func Match(pattern, filePath string) bool {
	segs, dirOnly := compilePattern(pattern)
	return matchSegments(segs, pathSegments(filePath), dirOnly, cascades(segs, dirOnly))
}

// compilePattern returns pattern's segments (anchored patterns as written,
// unanchored ones behind a leading "**") and whether it named a directory
// by a trailing slash.
func compilePattern(pattern string) (segs []string, dirOnly bool) {
	dirOnly = strings.HasSuffix(pattern, "/")
	body := strings.Trim(pattern, "/")
	anchored := strings.HasPrefix(pattern, "/") || strings.Contains(body, "/")
	for _, s := range strings.Split(body, "/") {
		if s == "" || (s == "**" && len(segs) > 0 && segs[len(segs)-1] == "**") {
			continue
		}
		segs = append(segs, s)
	}
	if !anchored && len(segs) > 0 {
		segs = append([]string{"**"}, segs...)
	}
	return segs, dirOnly
}

// cascades reports whether a pattern that matched a directory owns the files
// under it: a trailing slash or a literal last segment does, a wildcard last
// segment does not.
func cascades(segs []string, dirOnly bool) bool {
	if dirOnly || len(segs) == 0 {
		return true
	}
	return !strings.ContainsAny(segs[len(segs)-1], "*?")
}

// matchSegments matches the pattern segments ps against the path segments xs,
// the pattern anchored at xs[0].
func matchSegments(ps, xs []string, dirOnly, cascade bool) bool {
	if len(ps) == 0 {
		if len(xs) > 0 {
			return cascade // the pattern named a directory above the file
		}
		return !dirOnly // the pattern named the file itself
	}
	if ps[0] == "**" {
		if len(ps) == 1 {
			if dirOnly {
				return len(xs) > 1 // "docs/**/": the directories inside, so not a file directly in docs
			}
			return len(xs) > 0 // "docs/**": everything inside
		}
		for i := 0; i <= len(xs); i++ {
			if matchSegments(ps[1:], xs[i:], dirOnly, cascade) {
				return true
			}
		}
		return false
	}
	if len(xs) == 0 {
		return false
	}
	if ok, _ := path.Match(ps[0], xs[0]); !ok {
		return false
	}
	return matchSegments(ps[1:], xs[1:], dirOnly, cascade)
}

// pathSegments splits a slash-separated path into non-empty segments.
func pathSegments(p string) []string {
	parts := strings.Split(p, "/")
	out := make([]string, 0, len(parts))
	for _, s := range parts {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}
