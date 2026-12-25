package view

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// LX-53b fixtures: a file whose grammar could not fit one statement, and its
// twin with the statement written so the grammar fits it.
const (
	lx53bFlaggedTS = "export function kept(a: number) {\n  return a\n}\nexport const broken: = ;\n"
	lx53bCleanTS   = "export function kept(a: number) {\n  return a\n}\nexport const fixed = 1;\n"
	lx53bFlaggedJS = "function kept(a) {\n  return a\n}\nconst broken = ;\n"
	lx53bFlaggedDF = "FROM alpine\nRUN [\"unterminated\n"
)

func lx53bRead(t *testing.T, path, src string) lang.Result {
	t.Helper()
	return reviewTestRead(t, path, src).Result
}

func lx53bLines(src string) int {
	return strings.Count(strings.TrimSuffix(src, "\n"), "\n") + 1
}

// N-D3: the honoured dialects are typescript (TSX is its variant) and
// javascript, and nothing else. A dialect joins by a ruling after its own
// count (LX-53g).
func TestUnfitSyntaxHonouredDialectsArePinned(t *testing.T) {
	for _, d := range []string{"typescript", "javascript", "dockerfile", "cmake", "templ", "python", "go", "markdown", "tsx", "jsx", "x", ""} {
		want := d == "typescript" || d == "javascript"
		if got := UnfitSyntax(lang.Result{Dialect: d, SyntaxErrorCount: 1}); got != want {
			t.Errorf("UnfitSyntax(%q, count 1) = %v, want %v", d, got, want)
		}
		if UnfitSyntax(lang.Result{Dialect: d}) {
			t.Errorf("UnfitSyntax(%q, count 0) = true", d)
		}
	}
	for _, c := range []struct{ path, src string }{{"a.ts", lx53bFlaggedTS}, {"a.tsx", "export const A = () => <div>{</div>;\n"}, {"a.js", lx53bFlaggedJS}} {
		r := lx53bRead(t, c.path, c.src)
		if r.SyntaxErrorCount == 0 || !UnfitSyntax(r) {
			t.Errorf("%s (%s): count %d, UnfitSyntax %v", c.path, r.Dialect, r.SyntaxErrorCount, UnfitSyntax(r))
		}
	}
	if r := lx53bRead(t, "Dockerfile", lx53bFlaggedDF); r.SyntaxErrorCount == 0 || UnfitSyntax(r) {
		t.Errorf("Dockerfile: count %d, UnfitSyntax %v", r.SyntaxErrorCount, UnfitSyntax(r))
	}
}

// N-D4, N-B2: every line of a flagged file answers unknown with the candidate
// as a hint, and Touched is never complete. The unflagged twin, a Dockerfile
// with a count, and a file of another dialect keep their answers.
func TestIndexFlaggedFileAnswersUnknownOnEveryLine(t *testing.T) {
	for _, c := range []struct{ path, src string }{{"a.ts", lx53bFlaggedTS}, {"a.js", lx53bFlaggedJS}} {
		r := lx53bRead(t, c.path, c.src)
		clean := r
		clean.SyntaxErrorCount = 0
		ix, cx := NewIndex(r), NewIndex(clean)
		for line := 1; line <= lx53bLines(c.src); line++ {
			got, st := ix.Enclosing(line)
			hint, cst := cx.Enclosing(line)
			if st != StatusUnknown {
				t.Errorf("%s line %d: status %s, want unknown", c.path, line, st)
			}
			if cst != StatusFound || got.Key != hint.Key {
				t.Errorf("%s line %d: hint %q, the unflagged answer %q (%s)", c.path, line, got.Key, hint.Key, cst)
			}
			syms, complete := ix.Touched(line, line)
			csyms, ccomplete := cx.Touched(line, line)
			if complete || !ccomplete || !slices.EqualFunc(syms, csyms, func(a, b lang.Symbol) bool { return a.Key == b.Key }) {
				t.Errorf("%s line %d: touched %d complete %v, unflagged %d complete %v", c.path, line, len(syms), complete, len(csyms), ccomplete)
			}
		}
		if _, st := ix.EnclosingRange(1, lx53bLines(c.src)); st != StatusUnknown {
			t.Errorf("%s whole range: %s", c.path, st)
		}
	}
	df := lx53bRead(t, "Dockerfile", lx53bFlaggedDF)
	if df.SyntaxErrorCount == 0 {
		t.Fatal("fixture: the Dockerfile carries no count")
	}
	for line := 1; line <= 2; line++ {
		if _, st := NewIndex(df).Enclosing(line); st == StatusUnknown {
			t.Errorf("Dockerfile line %d: unknown; the view does not honour its count", line)
		}
	}
	other := lang.Result{Dialect: "python", SyntaxErrorCount: 3, Symbols: []lang.Symbol{{Key: "m", Name: "m", Line: 1, EndLine: 4}}}
	if _, st := NewIndex(other).Enclosing(2); st != StatusFound {
		t.Errorf("python with a count: %s, want found", st)
	}
}

// N-D4: the at-line status of a window follows the Index; the plan itself
// does not change.
func TestWindowFlaggedFileStatusUnknown(t *testing.T) {
	r := lx53bRead(t, "a.ts", lx53bFlaggedTS)
	clean := r
	clean.SyntaxErrorCount = 0
	for line := 1; line <= lx53bLines(lx53bFlaggedTS); line++ {
		got, want := Window(NewIndex(r), line, 3), Window(NewIndex(clean), line, 3)
		if got.Status != StatusUnknown || want.Status != StatusFound {
			t.Errorf("line %d: status %s, unflagged %s", line, got.Status, want.Status)
		}
		got.Status = want.Status
		a, _ := json.Marshal(got)
		b, _ := json.Marshal(want)
		if string(a) != string(b) {
			t.Errorf("line %d: plan %s, unflagged %s", line, a, b)
		}
	}
}

// N-D6, N-B3a: the outline of a flagged honoured file carries the count, in
// JSON and in the text header. An unflagged file, and a Dockerfile with a
// count, read as before.
func TestOutlineCarriesUnfitCountForHonouredDialects(t *testing.T) {
	r := lx53bRead(t, "a.ts", lx53bFlaggedTS)
	d := Outline("a.ts", r, OutlineOptions{})
	if d.SyntaxErrorCount != r.SyntaxErrorCount || d.SyntaxErrorCount == 0 {
		t.Fatalf("outline count %d, Result count %d", d.SyntaxErrorCount, r.SyntaxErrorCount)
	}
	b, _ := json.Marshal(d)
	if !strings.Contains(string(b), `"incomplete":false,"syntax_error_count":`) {
		t.Errorf("JSON lacks the count beside incomplete: %s", b)
	}
	head, _, _ := strings.Cut(d.Text(), "\n")
	if want := "# a.ts dialect=typescript level=" + r.Level + " syntax_error_count=" + itoa(r.SyntaxErrorCount); head != want {
		t.Errorf("text header %q, want %q", head, want)
	}
	if head, _, _ := strings.Cut(d.SkeletonText(), "\n"); !strings.Contains(head, " syntax_error_count="+itoa(r.SyntaxErrorCount)+" docspan=") {
		t.Errorf("skeleton header %q", head)
	}
	if d.Incomplete {
		t.Error("the outline of a flagged file reads incomplete")
	}

	clean := r
	clean.SyntaxErrorCount = 0
	cd := Outline("a.ts", clean, OutlineOptions{})
	cb, _ := json.Marshal(cd)
	if cd.SyntaxErrorCount != 0 || strings.Contains(string(cb), "syntax_error_count") || strings.Contains(cd.Text(), "syntax_error_count") {
		t.Errorf("unflagged outline carries a count: %s", cb)
	}
	cd.SyntaxErrorCount = d.SyntaxErrorCount
	cd.Path = d.Path
	if !slices.Equal(strings.Split(cd.Text(), "\n")[1:], strings.Split(d.Text(), "\n")[1:]) {
		t.Error("the flagged outline's nodes and footer differ from the unflagged twin's")
	}

	df := lx53bRead(t, "Dockerfile", lx53bFlaggedDF)
	dd := Outline("Dockerfile", df, OutlineOptions{})
	db, _ := json.Marshal(dd)
	if df.SyntaxErrorCount == 0 || dd.SyntaxErrorCount != 0 || strings.Contains(string(db), "syntax_error_count") || strings.Contains(dd.Text(), "syntax_error_count") {
		t.Errorf("Dockerfile count %d: outline %s", df.SyntaxErrorCount, db)
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// N-D7 (LX-53s): Delta compares no TypeScript symbol, flagged or not. It
// compares JavaScript since LP2-29 and carries the file rule of LX-53s: a
// flagged side withholds every symbol. A row that makes Delta compare
// TypeScript meets this test first.
func TestDeltaComparesNoTypeScriptOrJavaScriptSymbol(t *testing.T) {
	for _, c := range []struct{ path, before, after string }{
		{"a.ts", lx53bCleanTS, lx53bFlaggedTS},
		{"a.ts", lx53bFlaggedTS, lx53bFlaggedTS + "export function added() {}\n"},
		{"a.js", lx53bFlaggedJS, "function kept(a) {\n  return a + 1\n}\n"},
	} {
		before, after := lx53bRead(t, c.path, c.before), lx53bRead(t, c.path, c.after)
		doc := Delta(c.path, before, after, Sources{Before: []byte(c.before), After: []byte(c.after)})
		if len(doc.Entries) != 0 {
			t.Errorf("%s: Delta compared symbols: %+v", c.path, doc.Entries)
		}
		var symbols *DeltaDocResidual
		for i := range doc.Residuals {
			if doc.Residuals[i].Record == "symbol" {
				symbols = &doc.Residuals[i]
			}
		}
		want := "no-fingerprint"
		if c.path == "a.js" {
			want = "syntax-errors"
		}
		if symbols == nil || symbols.Reason != want || doc.Partial {
			t.Errorf("%s: residuals %+v partial %v, want every symbol %s", c.path, doc.Residuals, doc.Partial, want)
		}
	}
}

// N-D7 (LX-53s): a review side of a TypeScript or JavaScript file is not
// covered, flagged or not. Review compares JavaScript since LP2-141 through
// Delta, which carries the file rule of LX-53s. A row that makes review
// compare TypeScript meets this test first.
func TestReviewSideOfTypeScriptOrJavaScriptIsNotCovered(t *testing.T) {
	for _, c := range []struct{ path, before, after string }{
		{"a.ts", lx53bCleanTS, lx53bFlaggedTS},
		{"a.js", "function kept(a) {\n  return a\n}\n", lx53bFlaggedJS},
	} {
		doc := Review(reviewChangedInput(c.path, reviewTestRead(t, c.path, c.before), reviewTestRead(t, c.path, c.after)))
		want := []ReviewUnknownFile{{c.path, ReviewDialectUnmeasured}}
		if c.path == "a.js" {
			want[0].Reason = ReviewAbsenceUnmeasured
		}
		if !slices.Equal(doc.Symbols.Unknown, want) || len(doc.Symbols.Files) != 0 {
			t.Errorf("%s: symbols unknown %+v files %+v, want %+v", c.path, doc.Symbols.Unknown, doc.Symbols.Files, want)
		}
	}
}
