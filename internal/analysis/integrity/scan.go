package integrity

// scan.go — the one Go-source scanner GuardedTests, Check and
// NormalizedBodyHash all share: parse a file once through
// view.ReadGoTests, then extract, per top-level Test* function, exactly the facts
// design §1.2/§1.3 need (certifies marker text, assertion-call count, skip/
// build-tag guards, testdata/ paths referenced, and the *ast.FuncDecl
// itself for NormalizedBodyHash). One scan serves every caller so a file is
// never re-parsed per question asked of it.

import (
	"go/ast"
	"go/token"
	"sort"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// scannedTest is everything scan.go's walk recovers about one top-level
// Test* function.
type scannedTest struct {
	Name string
	File string
	Line int
	// Decl is the parsed function — NormalizedBodyHash's own input (via
	// normalizedBodyHashOfDecl), kept here so Check need not re-parse the
	// file a second time to hash a body it already found.
	Decl *ast.FuncDecl
	// CertifiesMarker is the trimmed text following "// certifies:" in the
	// function's doc comment, "" when absent.
	CertifiesMarker string
	// AssertCount is the number of assertion-shaped calls in the body
	// (design §1.3's "t.Error*, t.Fatal*, t.Fail*, and assert.*,
	// require.*, cmp.*, is.* selectors").
	AssertCount int
	// HasSkip is true when the body calls t.Skip*/t.SkipNow or
	// testing.Short() (design §1.3's skipped check; the "//go:build line
	// added to the file" half of that check is file-level, see
	// scanGoFile's buildTagAdded return).
	HasSkip bool
	// GoldenPaths is every distinct "testdata/…" substring found inside a
	// string literal in the body, sorted.
	GoldenPaths []string
}

// scanGoFile parses src (path is used only for scannedTest.File and error
// messages — it need not exist on disk) and returns every top-level Test*
// function it finds, plus whether the file's leading comment carries a
// "//go:build" (or the legacy "// +build") constraint line — design §1.3's
// "a //go:build line was added to the file" half of the skipped check. ok
// is false when src does not parse as Go at all (never a fatal error to a
// caller scanning many files, one of which might be malformed mid-edit).
func scanGoFile(path string, src []byte) (tests []scannedTest, hasBuildTag bool, ok bool) {
	file, ok := view.ReadGoTests(path, src)
	if !ok {
		return nil, false, false
	}
	for _, t := range file.Tests {
		st := scannedTest{Name: t.Name, File: path, Line: t.Line, Decl: t.Decl,
			AssertCount: t.Assertions, HasSkip: t.Skips, GoldenPaths: goldenPaths(t.Decl.Body)}
		if t.Decl.Doc != nil {
			st.CertifiesMarker = certifiesMarkerText(t.Decl.Doc)
		}
		tests = append(tests, st)
	}
	return tests, file.BuildTag, true
}

// certifiesMarkerRe-equivalent: a doc-comment line of the form
// "// certifies: <rest>" (design §1.2's own marker convention — the same
// vocabulary internal/certify's declarations use, TC-5). Matched by hand
// (TrimPrefix, not regexp) since the shape is a single fixed literal
// prefix, case-sensitive, exactly as every other marker/annotation
// convention in this repo reads its own fixed keyword prefixes.
func certifiesMarkerText(doc *ast.CommentGroup) string {
	for _, c := range doc.List {
		t := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
		if rest, ok := strings.CutPrefix(t, "certifies:"); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

// goldenPaths returns every distinct "testdata/…" path named by a string
// literal of body, sorted.
func goldenPaths(body *ast.BlockStmt) (paths []string) {
	golden := map[string]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		if v, ok := n.(*ast.BasicLit); ok && v.Kind == token.STRING {
			if s, err := strconv.Unquote(v.Value); err == nil {
				if p := goldenPathIn(s); p != "" {
					golden[p] = true
				}
			}
		}
		return true
	})
	for p := range golden {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths
}

// goldenPathIn returns the "testdata/…" substring of s starting at its
// first occurrence of "testdata/", trimmed of anything js/format-verb-like
// trailing a %s or similar that would make it an unusable literal path —
// deliberately simple (a whole-token match on the literal as written): a
// dynamically-built path (fmt.Sprintf("testdata/%s.golden", name)) still
// contributes its static "testdata/" prefix, which is enough to detect
// that SOME golden fixture under that directory is referenced; a body that
// changes which file within an unchanged directory it opens is a
// deliberately accepted false negative rather than a heavier per-call
// data-flow analysis this package refuses to build (ADR-044 §8: "a
// transformation engine" and heavier inference are out of scope; the
// finding stays honestly narrower rather than fabricating certainty).
func goldenPathIn(s string) string {
	const marker = "testdata/"
	i := strings.Index(s, marker)
	if i < 0 {
		return ""
	}
	return s[i:]
}
