package main

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

var windowSrc = filepath.Join("testdata", "outline", "src")

func runWindow(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errw bytes.Buffer
	code = run(context.Background(), append([]string{"window"}, args...), strings.NewReader(""), &out, &errw)
	return out.String(), errw.String(), code
}

type windowPlanDoc struct {
	Line, Size, Start, End int
	Snap                   string
	Snapped                *struct{ Key string }
	Status                 string
	Breadcrumb             []struct{ Key string }
}

type windowQuery struct {
	Path  string         `json:"path"`
	Line  int            `json:"line"`
	Size  int            `json:"size"`
	Lines int            `json:"lines"`
	Plan  *windowPlanDoc `json:"plan"`
	Error string         `json:"error"`
}

type windowDoc struct {
	SchemaVersion int           `json:"schema_version"`
	Queries       []windowQuery `json:"queries"`
}

// LX-6: the shape of window is pinned by a binary golden over the outline -skeleton fixture (doc.go, 20 lines):
// a symbol with a doc block, a line inside a doc block that does not fit, a field, a detached comment (centered)
// and a centered plan cut at the end of the file.
// Regenerate deliberately: go test ./cmd/fathom-lang -run TestWindowGolden -args -update-golden
func TestWindowGolden(t *testing.T) {
	args := []string{"-root", windowSrc, "-size", "5", "doc.go:14", "doc.go:5", "doc.go:8", "doc.go:17", "doc.go:20", "doc.go:19", "doc.go:1"}
	out, errw, code := runWindow(t, args...)
	if code != 0 {
		t.Fatalf("window exit %d: %s", code, errw)
	}
	checkGolden(t, "window.json", []byte(out))
	if err := validator(t, "window")([]byte(out)); err != nil {
		t.Errorf("the golden does not validate against the window schema: %v", err)
	}
	var doc windowDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	q := doc.Queries
	if len(q) != 7 || q[0].Lines != 20 {
		t.Fatalf("%+v", q)
	}
	if p := q[0].Plan; p == nil || p.Snap != "symbol" || p.Snapped == nil || p.Snapped.Key != "Greeter.Greeter.Hello" || p.Start != 13 || p.End != 14 {
		t.Errorf("doc.go:14 should snap to Hello with its doc line: %+v", q[0].Plan)
	}
	if p := q[1].Plan; p == nil || p.Snap != "centered" || p.Start != 3 || p.End != 7 {
		t.Errorf("doc.go:5, inside a doc block that does not fit: %+v", q[1].Plan)
	}
	if p := q[5].Plan; p == nil || p.Snap != "centered" || p.End != 20 || p.Start != 16 {
		t.Errorf("doc.go:19 centered and cut at the end of the file: %+v", q[5].Plan)
	}
	for i, x := range q {
		if x.Error != "" || x.Plan == nil {
			t.Errorf("query %d: %+v", i, x)
		}
	}

	// The supervised child is the default; in process prints the same bytes.
	inProc, errw, code := runWindow(t, append([]string{"-in-process"}, args...)...)
	if code != 0 || inProc != out {
		t.Errorf("supervised and -in-process output differ (exit %d %s)\n--- supervised\n%s\n--- in process\n%s", code, errw, out, inProc)
	}
	if again, _, _ := runWindow(t, args...); again != out {
		t.Error("equal inputs gave different bytes")
	}
}

func TestWindowInProcessEqualsSupervised(t *testing.T) {
	args := []string{"-root", windowSrc, "-size", "9", "doc.go:6", "multi.go:3", "nest.py:2", "doc.go:12", "doc.go:18"}
	sup, errw, code := runWindow(t, args...)
	if code != 0 {
		t.Fatalf("supervised exit %d: %s", code, errw)
	}
	inp, errw, code := runWindow(t, append([]string{"-in-process"}, args...)...)
	if code != 0 {
		t.Fatalf("in-process exit %d: %s", code, errw)
	}
	if sup != inp {
		t.Errorf("supervised and in-process output differ\n--- supervised\n%s\n--- in process\n%s", sup, inp)
	}
}

func TestWindowDefaultSizeAndBreadcrumb(t *testing.T) {
	out, errw, code := runWindow(t, "-in-process", "-root", windowSrc, "doc.go:8")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	var doc windowDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	q := doc.Queries[0]
	if q.Size != 100 || q.Plan == nil || q.Plan.Size != 100 {
		t.Errorf("-size defaults to 100: %+v", q)
	}
	// With the whole file under 100 lines, the largest extent holding line 8 is Greeter with its doc block.
	if p := q.Plan; p.Snap != "symbol" || p.Start != 4 || p.End != 11 || len(p.Breadcrumb) != 2 {
		t.Errorf("line 8: %+v", p)
	}
}

func TestWindowUsageErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"no query", []string{"-root", windowSrc}},
		{"no colon", []string{"-root", windowSrc, "doc.go"}},
		{"line is not a number", []string{"-root", windowSrc, "doc.go:x"}},
		{"line is zero", []string{"-root", windowSrc, "doc.go:0"}},
		{"line is negative", []string{"-root", windowSrc, "doc.go:-1"}},
		{"a range", []string{"-root", windowSrc, "doc.go:2-5"}},
		{"a range with equal ends", []string{"-root", windowSrc, "doc.go:5-5"}},
		{"size 0", []string{"-root", windowSrc, "-size", "0", "doc.go:2"}},
		{"size negative", []string{"-root", windowSrc, "-size", "-3", "doc.go:2"}},
		{"size not a number", []string{"-root", windowSrc, "-size", "big", "doc.go:2"}},
		{"deadline 0", []string{"-root", windowSrc, "-deadline", "0s", "doc.go:2"}},
		{"bad max-memory", []string{"-root", windowSrc, "-max-memory", "lots", "doc.go:2"}},
		{"unknown flag", []string{"-nope", "doc.go:2"}},
		{"one bad of two", []string{"-root", windowSrc, "doc.go:2", "doc.go:0"}},
	}
	for _, c := range cases {
		if o, e, code := runWindow(t, c.args...); code != 2 || o != "" {
			t.Errorf("%s: exit %d, want 2 with no stdout (stdout %q stderr %q)", c.name, code, o, e)
		}
	}
}

// A line past the end of the file, or an unreadable file, is an entry with an error and a null plan; the run
// exits 1 and the batch goes on.
func TestWindowPastEOF(t *testing.T) {
	out, _, code := runWindow(t, "-in-process", "-root", windowSrc, "doc.go:21", "doc.go:20", "nope.go:1", "doc.go:999")
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	var doc windowDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("a failed query still prints JSON: %v\n%s", err, out)
	}
	q := doc.Queries
	if len(q) != 4 {
		t.Fatalf("%+v", q)
	}
	if q[0].Plan != nil || q[0].Lines != 20 || q[0].Error != "line 21 is past the end of the file (20 lines)" {
		t.Errorf("line 21: %+v", q[0])
	}
	if q[1].Plan == nil || q[1].Error != "" || q[1].Plan.End != 20 {
		t.Errorf("the last line is inside the file: %+v", q[1])
	}
	if q[2].Plan != nil || q[2].Error == "" || q[2].Lines != 0 {
		t.Errorf("unreadable file: %+v", q[2])
	}
	if q[3].Plan != nil || !strings.Contains(q[3].Error, "line 999 is past the end of the file (20 lines)") {
		t.Errorf("line 999: %+v", q[3])
	}
	if err := validator(t, "window")([]byte(out)); err != nil {
		t.Errorf("an output with errors does not validate: %v", err)
	}
	// Supervised gives the same bytes.
	sup, _, scode := runWindow(t, "-root", windowSrc, "doc.go:21", "doc.go:20", "nope.go:1", "doc.go:999")
	if scode != 1 || sup != out {
		t.Errorf("supervised differs (exit %d)\n%s\n%s", scode, sup, out)
	}
}

// A file with no trailing newline counts its last line; an empty file has no line to ask for.
func TestWindowCountsLines(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.go", "package a\n\nfunc F() {}")
	write(t, root, "empty.go", "")
	out, _, code := runWindow(t, "-in-process", "-root", root, "-size", "3", "a.go:3", "a.go:4", "empty.go:1")
	if code != 1 {
		t.Errorf("exit %d, want 1 (line past the end)", code)
	}
	var doc windowDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	q := doc.Queries
	if q[0].Lines != 3 || q[0].Plan == nil || q[0].Plan.Snapped == nil || q[0].Plan.Snapped.Key != "a.F" {
		t.Errorf("a.go:3: %+v", q[0])
	}
	if q[1].Plan != nil || q[1].Error != "line 4 is past the end of the file (3 lines)" {
		t.Errorf("a.go:4: %+v", q[1])
	}
	if q[2].Lines != 0 || q[2].Plan != nil || q[2].Error != "line 1 is past the end of the file (0 lines)" {
		t.Errorf("empty file: %+v", q[2])
	}
}

// CH-D4: window withholds source text and fingerprints while retaining positions.
func TestWindowPrintsNoSourceText(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.go", "package a\n\n// zzq-sentinel-comment\nfunc F() {\n\tprintln(\"zzq-sentinel-literal\")\n}\n")
	extracted, errw, code := runCmd(t, "extract", "-in-process", "-root", root, "a.go")
	if code != 0 || !strings.Contains(extracted, `"body_fingerprint"`) {
		t.Fatalf("extract did not emit a body fingerprint, exit %d: %s\n%s", code, errw, extracted)
	}
	for _, mode := range []string{"in-process", "supervised"} {
		t.Run(mode, func(t *testing.T) {
			args := []string{"-root", root, "a.go:5", "a.go:3"}
			if mode == "in-process" {
				args = append([]string{"-in-process"}, args...)
			}
			out, errw, code := runWindow(t, args...)
			if code != 0 {
				t.Fatalf("exit %d: %s", code, errw)
			}
			if strings.Contains(out, "zzq-sentinel") {
				t.Errorf("window printed source text:\n%s", out)
			}
			for tag := range lx54Optional {
				if strings.Contains(out, `"`+tag+`"`) {
					t.Errorf("window printed %s:\n%s", tag, out)
				}
			}
		})
	}
}

func TestWindowUsageMarksProvisional(t *testing.T) {
	out, _, _ := runCmd(t, "help", "-all")
	if !strings.Contains(out, "fathom-lang window [-root DIR] [-size N]") {
		t.Errorf("usage does not list window:\n%s", out)
	}
	i := strings.Index(out, "fathom-lang window (provisional")
	if i < 0 {
		t.Fatal("usage has no window paragraph marked provisional")
	}
}

// LX-6 Phase 2 (K492): on the eight tree-sitter doc-span dialects window widens a symbol's extent to its bound
// doc comment, as it does for Go: a line inside a doc block now snaps to the symbol it documents where it used
// to centre (c/shapes.c:3, inside licensed's license block, and :19, inside line_run's run), and a symbol's own
// line snaps with its doc line (:12). Pinned on the frozen C fixture, read in place.
// Regenerate deliberately: go test ./cmd/fathom-lang -run TestWindowDocSpanTreeSitterGolden -args -update-golden
func TestWindowDocSpanTreeSitterGolden(t *testing.T) {
	args := []string{"-root", filepath.Join("..", "..", "pkg", "lang", "testdata", "lx6"), "-size", "5", "c/shapes.c:3", "c/shapes.c:19", "c/shapes.c:12"}
	out, errw, code := runWindow(t, args...)
	if code != 0 {
		t.Fatalf("window exit %d: %s", code, errw)
	}
	checkGolden(t, "window-docspan-c.json", []byte(out))
	var doc windowDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	for i, want := range []struct {
		key        string
		start, end int
	}{{"shapes.licensed", 1, 5}, {"shapes.line_run", 18, 20}, {"shapes.plain_block", 11, 12}} {
		if p := doc.Queries[i].Plan; p == nil || p.Snap != "symbol" || p.Snapped == nil || p.Snapped.Key != want.key || p.Start != want.start || p.End != want.end {
			t.Errorf("query %d should snap to %s over %d-%d with its doc block: %+v", i, want.key, want.start, want.end, doc.Queries[i].Plan)
		}
	}
	if inProc, _, code := runWindow(t, append([]string{"-in-process"}, args...)...); code != 0 || inProc != out {
		t.Errorf("supervised and -in-process output differ (exit %d)", code)
	}
}
