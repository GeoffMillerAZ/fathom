package main

import (
	"context"
	"encoding/json"
	"errors"
	"go/parser"
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sync"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const (
	syntaxPyClean  = "def f(a):\n    return a\n"
	syntaxPyDirty  = "def f(a:\n    return a\n"
	syntaxPyDirty2 = "def f(a):\n    return (a\n"
	syntaxJSClean  = "export function f(a) {\n  return a;\n}\n"
	syntaxJSDirty  = "export function f(a) {\n  return (a;\n}\n"
	syntaxJSDirty2 = "export function f(a {\n  return a;\n}\n"
	syntaxGoClean  = "package p\n\nfunc F() {}\n"
	syntaxGoDirty  = "package p\n\nfunc F() {\n"
)

// syntaxFixture is one N43e-B4 pair through the public command, with the E3
// list and the property it must give.
type syntaxFixture struct {
	name     string
	old, new map[string]string
	want     []view.ReviewSyntaxEntry
	failures []view.ReviewFailure
}

func syntaxFixtures() []syntaxFixture {
	changed := func(path, dialect string, n int) []view.ReviewSyntaxEntry {
		return []view.ReviewSyntaxEntry{{Path: path, Dialect: dialect, Case: view.ReviewSyntaxChanged, SyntaxErrorCount: n}}
	}
	return []syntaxFixture{
		{name: "an original then its mutant", old: map[string]string{"a.js": syntaxJSClean}, new: map[string]string{"a.js": syntaxJSDirty},
			want: changed("a.js", "javascript", 1)},
		{name: "a mutant then its original", old: map[string]string{"a.js": syntaxJSDirty}, new: map[string]string{"a.js": syntaxJSClean}},
		{name: "two mutants", old: map[string]string{"a.js": syntaxJSDirty}, new: map[string]string{"a.js": syntaxJSDirty2}},
		{name: "an added clean file", old: map[string]string{"keep.txt": "k\n"}, new: map[string]string{"keep.txt": "k\n", "b.js": syntaxJSClean}},
		{name: "an added file with an error", old: map[string]string{"keep.txt": "k\n"}, new: map[string]string{"keep.txt": "k\n", "b.js": syntaxJSDirty},
			want: []view.ReviewSyntaxEntry{{Path: "b.js", Dialect: "javascript", Case: view.ReviewSyntaxAdded, SyntaxErrorCount: 1}}},
		{name: "an added copy of a broken file", old: map[string]string{"broken.js": syntaxJSDirty},
			new: map[string]string{"broken.js": syntaxJSDirty, "copy.js": syntaxJSDirty}},
		{name: "a moved file", old: map[string]string{"a.js": syntaxJSDirty, "keep.txt": "k\n"}, new: map[string]string{"b.js": syntaxJSDirty, "keep.txt": "k\n"}},
		{name: "a Java file with an error", old: map[string]string{"A.java": "class A {}\n"}, new: map[string]string{"A.java": "class A {\n"}},
		{name: "a TypeScript file with an error", old: map[string]string{"a.ts": "export const a: number = 1;\n"},
			new: map[string]string{"a.ts": "export const a: number = (1;\n", "b.ts": "let b = (;\n"}},
		{name: "a Python file with an error (not admitted, F213-R3)", old: map[string]string{"a.py": syntaxPyClean},
			new: map[string]string{"a.py": syntaxPyDirty, "b.py": syntaxPyDirty2}},
		{name: "an old side that is incomplete", old: map[string]string{"a.js": "// fault-incomplete\n" + syntaxJSClean}, new: map[string]string{"a.js": syntaxJSDirty},
			failures: []view.ReviewFailure{{Source: view.ReviewSourceSyntax, Side: "old", Path: "a.js", Reason: view.ReviewSecondReadingAbandoned}}},
		{name: "a Go old side that counts zero and is incomplete", old: map[string]string{"a.go": "// fault-incomplete\n" + syntaxGoClean},
			new:      map[string]string{"a.go": syntaxGoDirty},
			failures: []view.ReviewFailure{{Source: view.ReviewSourceSyntax, Side: "old", Path: "a.go", Reason: view.ReviewSecondReadingAbandoned}}},
		{name: "a side the check reads as unobserved", old: map[string]string{"a.js": syntaxJSClean}, new: map[string]string{"a.js": "// fault-tree\n" + syntaxJSDirty}},
		{name: "a file whose dialect differs between sides", old: map[string]string{"tool": "#!/usr/bin/env python3\nx = 1\n"},
			new: map[string]string{"tool": "#!/usr/bin/env node\nconst a = (1;\n"}},
		{name: "a second reading that fails", old: map[string]string{"a.js": syntaxJSClean}, new: map[string]string{"a.js": "// fault-reread-error\n" + syntaxJSDirty},
			failures: []view.ReviewFailure{{Source: view.ReviewSourceSyntax, Side: "new", Path: "a.js", Reason: view.ReviewSecondReadingFailed}}},
		{name: "a Go second reading that fails on a counted side", old: map[string]string{"a.go": syntaxGoClean},
			new:      map[string]string{"a.go": "// fault-reread-error\n" + syntaxGoDirty},
			failures: []view.ReviewFailure{{Source: view.ReviewSourceSyntax, Side: "new", Path: "a.go", Reason: view.ReviewSecondReadingFailed}}},
		{name: "a Go original then its mutant", old: map[string]string{"a.go": syntaxGoClean}, new: map[string]string{"a.go": syntaxGoDirty},
			want: changed("a.go", "go", goParserCount(syntaxGoDirty))},
		{name: "an added Go file with an error", old: map[string]string{"keep.txt": "k\n"}, new: map[string]string{"keep.txt": "k\n", "b.go": syntaxGoDirty},
			want: []view.ReviewSyntaxEntry{{Path: "b.go", Dialect: "go", Case: view.ReviewSyntaxAdded, SyntaxErrorCount: goParserCount(syntaxGoDirty)}}},
		// The second reading runs only for a side of a file the first readings list (N43e-D6): a failing second
		// reading on any other side would show in the header.
		{name: "no second reading off the list", old: map[string]string{"a.js": "// fault-reread-error\n" + syntaxJSDirty, "c.js": "// fault-reread-error\n" + syntaxJSClean,
			"p.py": "# fault-reread-error\n" + syntaxPyClean},
			new: map[string]string{"a.js": "// fault-reread-error\n" + syntaxJSDirty2, "c.js": "// fault-reread-error\nconst x = 2;\n", "d.js": "// fault-reread-error\n" + syntaxJSClean,
				"p.py": "# fault-reread-error\n" + syntaxPyDirty}},
	}
}

// TestReviewSyntaxFixtures runs the N43e-B4 fixtures through the public command. The incomplete, unobserved and
// failing second readings come from the test seam of the second reading (injectSecondRead), in the real child.
func TestReviewSyntaxFixtures(t *testing.T) {
	for _, fx := range syntaxFixtures() {
		t.Run(fx.name, func(t *testing.T) {
			rep, raw, _ := runReview(t, fx.old, fx.new)
			want := fx.want
			if want == nil {
				want = []view.ReviewSyntaxEntry{}
			}
			if !slices.Equal(rep.Syntax, want) {
				t.Errorf("syntax %+v, want %+v", rep.Syntax, want)
			}
			prop := view.ReviewUnknown
			if len(want) != 0 {
				prop = view.ReviewYes
			}
			if rep.Properties.NewSyntaxError != prop {
				t.Errorf("new_syntax_error %q, want %q", rep.Properties.NewSyntaxError, prop)
			}
			var got []view.ReviewFailure
			for _, f := range rep.Header.Failures {
				if f.Source == view.ReviewSourceSyntax {
					got = append(got, f)
				}
			}
			if !slices.Equal(got, fx.failures) {
				t.Errorf("syntax failures %+v, want %+v", got, fx.failures)
			}
			// The section is always present, positions are never carried.
			var doc map[string]json.RawMessage
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
			if s, ok := doc["syntax"]; !ok || regexp.MustCompile(`"(line|column)"`).Match(s) {
				t.Errorf("syntax section %s, want present and with no position", s)
			}
		})
	}
}

// goParserCount is the native tool's error count for Go source: go/parser with every error.
func goParserCount(src string) int {
	var list scanner.ErrorList
	_, err := parser.ParseFile(token.NewFileSet(), "", src, parser.AllErrors)
	if err == nil || !errors.As(err, &list) {
		return 0
	}
	return len(list)
}

// syntaxGoRich carries a site for each edit class of the LX-3 replay.
const syntaxGoRich = `package p

import "strings"

// Sum adds the lengths of the names that are not empty.
func Sum(names []string, limit int) (total int) {
	for i := 0; i < len(names) && i < limit; i++ {
		if n := strings.TrimSpace(names[i]); n != "" || i%2 == 0 {
			total += len(n) * 2 / 1
		}
	}
	return total - 0
}

type Pair struct{ Left, Right *Pair }

func (p *Pair) Depth() int {
	if p == nil {
		return 0
	}
	return 1 + max(p.Left.Depth(), p.Right.Depth())
}
`

// TestReviewSyntaxGoVerdictIsTheGoParser is N43e-B1g: the Go check is go/parser, the native tool, so a false yes
// cannot occur. Over a Go source and edits of the LX-3 replay's four classes, E3 lists the file exactly when
// go/parser rejects the new side, with go/parser's full error count.
func TestReviewSyntaxGoVerdictIsTheGoParser(t *testing.T) {
	src := []byte(syntaxGoRich)
	edits := []struct {
		name    string
		pattern string
		apply   func(m []byte) []byte
	}{
		{"delete-delimiter", `[\])}"']`, func(m []byte) []byte { return nil }},
		{"truncate-token", `[A-Za-z_][A-Za-z_0-9]{3,}`, func(m []byte) []byte { return m[:len(m)/2] }},
		{"insert-stray", `[^\n]+`, func(m []byte) []byte { return append([]byte("@@ "), m...) }},
		{"duplicate-operator", `[=+*:/&|!<>%-]`, func(m []byte) []byte { return append(slices.Clone(m), m...) }},
	}
	listed, accepted := 0, 0
	for _, e := range edits {
		locs := regexp.MustCompile(e.pattern).FindAllIndex(src, -1)
		if len(locs) == 0 {
			t.Fatalf("%s: no site in the source", e.name)
		}
		for _, at := range []int{0, len(locs) / 3, len(locs) / 2, len(locs) - 1} {
			loc := locs[at]
			mutant := slices.Concat(src[:loc[0]], e.apply(slices.Clone(src[loc[0]:loc[1]])), src[loc[1]:])
			var list scanner.ErrorList
			_, perr := parser.ParseFile(token.NewFileSet(), "", mutant, parser.AllErrors)
			native := 0
			if perr != nil {
				if !errors.As(perr, &list) {
					t.Fatalf("%s@%d: go/parser error %v is not a list", e.name, at, perr)
				}
				native = len(list)
			}
			rep, _, _ := runReview(t, map[string]string{"a.go": string(src)}, map[string]string{"a.go": string(mutant)})
			var want []view.ReviewSyntaxEntry
			if native > 0 {
				listed++
				want = []view.ReviewSyntaxEntry{{Path: "a.go", Dialect: "go", Case: view.ReviewSyntaxChanged, SyntaxErrorCount: native}}
			} else {
				accepted++
				want = []view.ReviewSyntaxEntry{}
			}
			if !slices.Equal(rep.Syntax, want) {
				t.Errorf("%s@%d: syntax %+v, go/parser counts %d", e.name, at, rep.Syntax, native)
			}
		}
	}
	if listed == 0 || accepted == 0 {
		t.Fatalf("listed %d, accepted %d: the edits must give both verdicts", listed, accepted)
	}
}

// TestReviewAloneKeepsTheVerdict: the first reading the parent sends back for a second reading gives the child the
// same syntax verdict and observation as the reading itself, an empty error list included.
func TestReviewAloneKeepsTheVerdict(t *testing.T) {
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	checks := checkCapabilities(r)
	for path, src := range map[string]string{"a.py": syntaxPyClean, "b.py": syntaxPyDirty, "c.js": syntaxJSClean,
		"d.go": "package p\n", "e.txt": "plain\n", "f.ts": "let a = (;\n"} {
		res, err := r.Extract(t.Context(), lang.File{Path: path, Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		wire, err := json.Marshal(reviewChildResult{Result: res, SyntaxRead: res.SyntaxErrors != nil})
		if err != nil {
			t.Fatal(err)
		}
		var back reviewChildResult
		if err := json.Unmarshal(wire, &back); err != nil {
			t.Fatal(err)
		}
		trimmed := reviewAlone(back.Result, false)
		sent, err := json.Marshal(reviewRequest{Path: path, Alone: &trimmed, SyntaxRead: back.SyntaxRead})
		if err != nil {
			t.Fatal(err)
		}
		var req reviewRequest
		if err := json.Unmarshal(sent, &req); err != nil {
			t.Fatal(err)
		}
		alone := reviewAlone(*req.Alone, req.SyntaxRead)
		if syntaxVerdict(alone) != syntaxVerdict(res) {
			t.Errorf("%s: verdict %+v after the round trip, %+v read", path, syntaxVerdict(alone), syntaxVerdict(res))
		}
		a, b := observeSyntax(alone, checks[alone.Dialect]), observeSyntax(res, checks[res.Dialect])
		if a.Checked != b.Checked || a.CheckState != b.CheckState || a.Incomplete != b.Incomplete || a.SyntaxErrorCount != b.SyntaxErrorCount {
			t.Errorf("%s: observation %+v after the round trip, %+v read", path, a, b)
		}
	}
}

// expiringContext is a context whose deadline passes when expire is called:
// the review's parent deadline reached at a chosen point of the run.
type expiringContext struct {
	context.Context
	once sync.Once
	done chan struct{}
}

func newExpiringContext() *expiringContext {
	return &expiringContext{Context: context.Background(), done: make(chan struct{})}
}

func (c *expiringContext) expire()               { c.once.Do(func() { close(c.done) }) }
func (c *expiringContext) Done() <-chan struct{} { return c.done }
func (c *expiringContext) Err() error {
	select {
	case <-c.done:
		return context.DeadlineExceeded
	default:
		return nil
	}
}

// reviewWithoutE3 is a review document with E3's own parts removed: the
// section, its property, its header failures and the limits they name.
func reviewWithoutE3(doc view.ReviewDoc) view.ReviewDoc {
	doc.Syntax = nil
	doc.Properties.NewSyntaxError = ""
	doc.Header.Failures = slices.DeleteFunc(slices.Clone(doc.Header.Failures), func(f view.ReviewFailure) bool {
		return f.Source == view.ReviewSourceSyntax
	})
	doc.Header.LimitsHit = nil
	return doc
}

// TestReviewSyntaxDeadlineStopsE3Alone (r1 F2, N43e-D6): the review's deadline
// reached when E3's optional second readings start stops E3 alone. Every
// incumbent read, the dependency reads included, has run by then, so the
// other sections equal those of a run with time to spare, and E3 reports its
// stop as a header failure with source syntax.
func TestReviewSyntaxDeadlineStopsE3Alone(t *testing.T) {
	base := t.TempDir()
	oldDir, newDir := filepath.Join(base, "old"), filepath.Join(base, "new")
	for _, d := range []string{oldDir, newDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeReviewTree(t, oldDir, map[string]string{"a.go": "package a\n\nimport \"fmt\"\n\nvar _ = fmt.Sprint\n", "b.js": syntaxJSClean})
	writeReviewTree(t, newDir, map[string]string{"a.go": "package a\n\nimport (\n\t\"fmt\"\n\t\"strings\"\n)\n\nvar _ = fmt.Sprint\nvar _ = strings.ToUpper\n",
		"b.js": syntaxJSDirty})
	spare, err := review(context.Background(), oldDir, newDir, "old", "new", 0)
	if err != nil {
		t.Fatal(err)
	}
	if want := []view.ReviewSyntaxEntry{{Path: "b.js", Dialect: "javascript", Case: view.ReviewSyntaxChanged, SyntaxErrorCount: 1}}; !slices.Equal(spare.Syntax, want) {
		t.Fatalf("with time to spare: E3 %+v, want %+v", spare.Syntax, want)
	}
	ctx := newExpiringContext()
	reviewBeforeSecond = ctx.expire
	defer func() { reviewBeforeSecond = nil }()
	late, err := review(ctx, oldDir, newDir, "old", "new", 0)
	if err != nil {
		t.Fatal(err)
	}
	want := view.ReviewFailure{Source: view.ReviewSourceSyntax, Side: "old", Path: "b.js", Reason: "time-limit"}
	if len(late.Syntax) != 0 || late.Properties.NewSyntaxError != view.ReviewUnknown || !slices.Contains(late.Header.Failures, want) {
		t.Fatalf("deadline at E3: syntax %+v new_syntax_error %q failures %+v, want none, unknown and %+v",
			late.Syntax, late.Properties.NewSyntaxError, late.Header.Failures, want)
	}
	for _, f := range late.Header.Failures {
		if f.Source != view.ReviewSourceSyntax {
			t.Errorf("deadline at E3 failed an incumbent read: %+v", f)
		}
	}
	if a, b := reviewWithoutE3(late), reviewWithoutE3(spare); !reflect.DeepEqual(a, b) {
		t.Errorf("deadline at E3 changed another section:\n%+v\nwant\n%+v", a, b)
	}
}

// TestReviewSyntaxReadsAreBound (r1 F1): on a stable tree every side the
// review reads for E3 is the bytes the delta hashed, so binding withholds
// nothing and no header failure says source-not-delta.
func TestReviewSyntaxReadsAreBound(t *testing.T) {
	rep, _, _ := runReview(t, map[string]string{"a.js": syntaxJSClean, "a.go": syntaxGoClean},
		map[string]string{"a.js": syntaxJSDirty, "a.go": syntaxGoDirty, "b.js": syntaxJSDirty2})
	if len(rep.Syntax) != 3 {
		t.Errorf("E3 %+v, want a.go, a.js and b.js", rep.Syntax)
	}
	for _, f := range rep.Header.Failures {
		if f.Reason == view.ReviewSourceNotDelta {
			t.Errorf("a stable tree withheld a side: %+v", f)
		}
	}
}
