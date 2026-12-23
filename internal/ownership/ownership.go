// Package ownership parses GitHub-style CODEOWNERS files and resolves file
// ownership via standard CODEOWNERS semantics: the last matching rule wins.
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
//     directory; a trailing wildcard segment ("docs/*") owns that level only.
//   - "**" matches any run of directories: "docs/**", "a/**/b.txt".
//   - "*" alone matches every path.
//
// Syntax GitHub does not honor (a "!" negation, "[...]" character ranges,
// backslash escapes) and GitLab's "[Section]" headers is not approximated: the
// line is skipped and reported by Unsupported with its line number.
//
// Inline comments (# …) are stripped from rule lines.
// Full-line comments and blank lines are skipped.
package ownership

import (
	"sort"

	"github.com/geoffmilleraz/fathom/pkg/lang/pathrules"
)

// Unsupported is a CODEOWNERS line whose syntax is not evaluated. It matches
// nothing; it is named rather than approximated.
type Unsupported = pathrules.Unsupported

// Owners holds the parsed rules from a CODEOWNERS file.
// The zero value is not useful; always obtain via Parse.
type Owners struct{ file *pathrules.File }

// Parse parses a CODEOWNERS file from content. See pkg/lang/pathrules.
//
// Parse never returns a non-nil error for syntactically valid CODEOWNERS files;
// the error return is reserved for future strict-mode use.
func Parse(content []byte) (*Owners, error) {
	return &Owners{file: pathrules.Parse(content)}, nil
}

// Unsupported returns the lines Parse skipped because their syntax is not
// evaluated (negation, character ranges, backslash escapes, GitLab section
// headers), in file order. The slice is a copy.
func (o *Owners) Unsupported() []Unsupported {
	return o.file.Unsupported()
}

// For returns the owners for the given file path according to CODEOWNERS
// semantics: the last rule that matches the path wins.
//
// Returns an empty (non-nil) slice when no rule matches.
func (o *Owners) For(filePath string) []string {
	rule, _ := o.file.For(filePath)
	if rule.Owners == nil {
		return []string{}
	}
	return rule.Owners
}

// Rollup returns a map from owner to the number of rules in which that owner
// appears.  The map is freshly allocated on each call (safe to mutate).
//
// The map itself is a Go map; key ordering is non-deterministic in a range loop,
// but the counts are deterministic.  Callers that need a stable iteration order
// should sort the keys themselves.
func (o *Owners) Rollup() map[string]int {
	result := make(map[string]int)
	for _, r := range o.file.Rules() {
		// Use a local set so a repeated owner in one rule is counted once per rule.
		seen := make(map[string]struct{}, len(r.Owners))
		for _, owner := range r.Owners {
			if _, dup := seen[owner]; dup {
				continue
			}
			seen[owner] = struct{}{}
			result[owner]++
		}
	}
	return result
}

// SortedOwners returns the owners from Rollup sorted lexicographically.
// This is a convenience helper for callers that need stable output.
func (o *Owners) SortedOwners() []string {
	m := o.Rollup()
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// matchPattern reports whether filePath is matched by pattern under GitHub's
// CODEOWNERS semantics; see pathrules.Match.
func matchPattern(pattern, filePath string) bool {
	return pathrules.Match(pattern, filePath)
}
