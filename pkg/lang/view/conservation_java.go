package view

import (
	"context"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// TestsLanguageUnread is a changed test file of a language with no test reader.
const TestsLanguageUnread = "language-unread"

// ReadJavaTests is ReadTestConservation for the JUnit 4 and 5 tests of .java
// paths. Tests of one path pair by name and body, then by name. A file that
// does not parse, a JUnit 3 class and a TestNG file read unknown.
func ReadJavaTests(ctx context.Context, sources []TestSource) TestConservation {
	return readMethodTests(ctx, sources, ".java", extractor.ScanJavaTests)
}

// readMethodTests is test conservation over the files of one suffix, whose
// tests scan names by their classes and method.
func readMethodTests(ctx context.Context, sources []TestSource, suffix string,
	scan func(context.Context, []byte) ([]extractor.JavaTest, string)) TestConservation {
	out := TestConservation{Removed: []TestPosition{}, Renamed: []TestMove{}, Skipped: []TestPosition{},
		Weakened: []TestAssertions{}, Unknown: []ReviewSectionUnknown{}}
	sources = slices.Clone(sources)
	slices.SortStableFunc(sources, func(a, b TestSource) int { return strings.Compare(a.Path, b.Path) })

	newUnread := false
	read := func(name, side string, src []byte, unread string) []extractor.JavaTest {
		if unread == "" && src == nil {
			return nil
		}
		if unread == "" {
			tests, reason := scan(ctx, src)
			if reason == "" {
				if tests == nil {
					tests = []extractor.JavaTest{}
				}
				return tests
			}
			if unread = reason; reason == extractor.ScriptSyntaxError {
				unread = TestsUnparsed
			}
		}
		newUnread = newUnread || side == "new"
		out.Unknown = append(out.Unknown, ReviewSectionUnknown{Path: name, Side: side, Reason: unread})
		return nil
	}
	olds, news := make([][]extractor.JavaTest, len(sources)), make([][]extractor.JavaTest, len(sources))
	for i, s := range sources {
		if strings.HasSuffix(s.Path, suffix) {
			olds[i] = read(s.Path, "old", s.Old, s.OldUnread)
			news[i] = read(s.Path, "new", s.New, s.NewUnread)
			continue
		}
		switch s.NewUnread {
		case ResidualNestedRepo, ResidualUnreadable, ResidualNameInvalid:
			newUnread = true
		}
	}

	bodies := map[string]TestPosition{}
	for i, tests := range news {
		for _, t := range tests {
			if _, ok := bodies[t.Body]; !ok && t.Body != "" {
				bodies[t.Body] = TestPosition{sources[i].Path, t.Line, t.Name}
			}
		}
	}

	for i, old := range olds {
		s := sources[i]
		// An unread new side of this path says nothing about its old tests.
		if news[i] == nil && (s.New != nil || s.NewUnread != "") {
			continue
		}
		pair, taken := make([]int, len(old)), make([]bool, len(news[i]))
		for n := range pair {
			pair[n] = -1
		}
		for _, sameBody := range []bool{true, false} {
			for n, was := range old {
				for m, now := range news[i] {
					if pair[n] < 0 && !taken[m] && now.Name == was.Name && (!sameBody || now.Body == was.Body) {
						pair[n], taken[m] = m, true
					}
				}
			}
		}
		moveUnread := false
		for n, was := range old {
			if pair[n] < 0 {
				from := TestPosition{s.Path, was.Line, was.Name}
				switch to, ok := bodies[was.Body]; {
				case ok:
					out.Renamed = append(out.Renamed, TestMove{Old: from, New: to})
				case newUnread:
					moveUnread = true
				default:
					out.Removed = append(out.Removed, from)
				}
				continue
			}
			now := news[i][pair[n]]
			at := TestPosition{s.Path, now.Line, now.Name}
			if now.Skipped && !was.Skipped {
				out.Skipped = append(out.Skipped, at)
			}
			if now.Assertions < was.Assertions {
				out.Weakened = append(out.Weakened, TestAssertions{at, was.Assertions, now.Assertions})
			}
		}
		if moveUnread {
			out.Unknown = append(out.Unknown, ReviewSectionUnknown{Path: s.Path, Side: "old", Reason: TestsMoveUnread})
		}
	}
	sortPythonTests(&out)
	return out
}

// unreadTestNames are the test files that pathRole knows by directory only.
var unreadTestNames = regexp.MustCompile(`Tests?\.kt$`)

// unreadTestFile reports a test file of a code language no test reader reads.
func unreadTestFile(name string) bool {
	if !slices.Contains([]string{".kt", ".rb", ".php", ".swift", ".rs"}, path.Ext(name)) {
		return false
	}
	dirs := strings.Split(name, "/")
	role, _ := pathRole(name, dirs[:len(dirs)-1])
	return role == RoleTest || role != RoleFixture && unreadTestNames.MatchString(name)
}

// AddReviewJavaTests adds to the tests section what the change in did to the
// JUnit and C# tests, and an unknown for each changed test file of a language that has
// no test reader.
func AddReviewJavaTests(ctx context.Context, doc *ReviewDoc, in ReviewInput) {
	out := &doc.Tests
	sources := reviewPythonSources(in)
	for _, read := range []TestConservation{ReadJavaTests(ctx, sources), ReadCSharpTests(ctx, sources)} {
		out.Removed = append(out.Removed, read.Removed...)
		out.Renamed = append(out.Renamed, read.Renamed...)
		out.Skipped = append(out.Skipped, read.Skipped...)
		out.Weakened = append(out.Weakened, read.Weakened...)
		out.Unknown = append(out.Unknown, read.Unknown...)
	}
	unread := func(name, side string) {
		if unreadTestFile(name) {
			out.Unknown = append(out.Unknown, ReviewSectionUnknown{Path: name, Side: side, Reason: TestsLanguageUnread})
		}
	}
	for _, e := range in.Delta.Entries {
		if e.New != nil {
			unread(e.Path, "new")
		} else {
			unread(e.Path, "old")
		}
	}
	for _, m := range in.Delta.Moves {
		unread(m.From, "old")
		unread(m.To, "new")
	}
	sortPythonTests(out)
	out.Unknown = slices.Compact(out.Unknown)
}
