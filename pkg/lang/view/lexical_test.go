package view_test

import (
	"context"
	"encoding/json"
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// nativeGo classes src with go/scanner alone.
func nativeGo(src []byte) []view.LexicalSpan {
	set := token.NewFileSet()
	file := set.AddFile("", -1, len(src))
	var lex scanner.Scanner
	lex.Init(file, src, nil, scanner.ScanComments)
	var out []view.LexicalSpan
	add := func(class string, start, end int) {
		if end <= start {
			return
		}
		if n := len(out); n > 0 && out[n-1].Class == class {
			out[n-1].End = end
			return
		}
		out = append(out, view.LexicalSpan{Class: class, Start: start, End: end})
	}
	at := 0
	for {
		pos, kind, lit := lex.Scan()
		if kind == token.EOF {
			add(view.LexicalCode, at, len(src))
			return out
		}
		class := ""
		switch kind {
		case token.COMMENT:
			class = view.LexicalComment
		case token.STRING, token.CHAR:
			class = view.LexicalString
		default:
			continue
		}
		start := file.Offset(pos)
		add(view.LexicalCode, at, start)
		at = start + len(lit)
		add(class, start, at)
	}
}

// The sample is every .go file of pkg/lang and pkg/lang/view, read by go/scanner here, and the .py, .ts and
// .tsx files of testdata/lexical, read by Python tokenize and the TypeScript compiler and recorded by
// record.py and record.js.
func TestLexicalSpansAgreeWithNativeScanners(t *testing.T) {
	ctx := context.Background()
	read := func(path, dialect string, src []byte) []view.LexicalSpan {
		got := view.ReadLexicalSpans(ctx, path, src, lang.Result{Dialect: dialect})
		if got.Reason != "" {
			t.Errorf("%s: unknown: %s", path, got.Reason)
		}
		return got.Spans
	}
	goFiles := 0
	for _, pattern := range []string{"*.go", filepath.Join("..", "*.go")} {
		paths, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range paths {
			src, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			goFiles++
			if !reflect.DeepEqual(read(p, "go", src), nativeGo(src)) {
				t.Errorf("%s: spans differ from go/scanner", p)
			}
		}
	}
	if goFiles < 50 {
		t.Errorf("only %d Go files sampled", goFiles)
	}
	for record, dialect := range map[string]string{"python.json": "python", "typescript.json": "typescript"} {
		b, err := os.ReadFile(filepath.Join("testdata", "lexical", record))
		if err != nil {
			t.Fatal(err)
		}
		var files map[string][][3]any
		if err := json.Unmarshal(b, &files); err != nil || len(files) == 0 {
			t.Fatalf("%s: %d files: %v", record, len(files), err)
		}
		for name, spans := range files {
			src, err := os.ReadFile(filepath.Join("testdata", "lexical", name))
			if err != nil {
				t.Fatal(err)
			}
			var want []view.LexicalSpan
			for _, s := range spans {
				want = append(want, view.LexicalSpan{Class: s[0].(string), Start: int(s[1].(float64)), End: int(s[2].(float64))})
			}
			if got := read(name, dialect, src); !reflect.DeepEqual(got, want) {
				t.Errorf("%s: got %v\nwant %v", name, got, want)
			}
		}
	}
}

func TestLexicalSpansUnknownIsNotCode(t *testing.T) {
	for _, c := range []struct{ path, dialect, src, reason string }{
		{"a.go", "go", "package a\nfunc (", "syntax-error"},
		{"a.py", "python", "def (:\n", "syntax-error"},
		{"a.ts", "typescript", "const = `", "syntax-error"},
		{"a.md", "markdown", "# t\n", "unadmitted-dialect"},
	} {
		got := view.ReadLexicalSpans(context.Background(), c.path, []byte(c.src), lang.Result{Dialect: c.dialect})
		want := view.Lexical{Reason: c.reason, Spans: []view.LexicalSpan{{Class: view.LexicalUnknown, Start: 0, End: len(c.src)}}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v", c.path, got)
		}
	}
	got := view.ReadLexicalSpans(context.Background(), "e.go", nil, lang.Result{Dialect: "go", Skipped: "x"})
	if got.Reason != "skipped" || got.Spans == nil || len(got.Spans) != 0 {
		t.Errorf("skipped: %+v", got)
	}
}
