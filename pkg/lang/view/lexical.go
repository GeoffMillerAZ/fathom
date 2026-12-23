package view

import (
	"context"
	"go/parser"
	"go/token"
	"slices"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The Class values of a LexicalSpan.
const (
	LexicalCode    = "code"
	LexicalComment = "comment"
	// LexicalString is string and character literal text, quotes and prefixes included.
	LexicalString = "string"
	// LexicalUnknown is a file that was not read. Lexical.Reason says why.
	LexicalUnknown = "unknown"
)

// LexicalSpan is one run of bytes of one class: Start to End, End excluded.
type LexicalSpan struct {
	Class string `json:"class"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

// Lexical partitions one file by lexical class. Spans are in order, touch each other, cover the whole file and
// are never nil. A file that could not be read is one unknown span, and Reason is not empty.
type Lexical struct {
	Reason string        `json:"reason,omitempty"`
	Spans  []LexicalSpan `json:"spans"`
}

// ReadLexicalSpans classes the bytes of src, the bytes r was read from, as code, comment or string, for Go,
// Python and TypeScript. The expressions of f-strings and template literals are code. A file with a syntax
// error, another dialect or a skipped read is unknown, never code. It returns positions only. Provisional.
func ReadLexicalSpans(ctx context.Context, path string, src []byte, r lang.Result) Lexical {
	var comments, strings, holes [][2]int
	reason := ""
	switch {
	case r.Skipped != "":
		reason = "skipped"
	case r.Dialect == "go":
		comments, strings, reason = goLexical(src)
	case r.Dialect == "python":
		var read extractor.PythonLexical
		read, reason = extractor.ScanPythonLexical(ctx, src)
		comments, strings = read.Comments, read.Strings
	case r.Dialect == "typescript":
		var read extractor.ScriptLexical
		read, reason = extractor.ScanScriptLexical(ctx, path, src)
		comments, strings, holes = read.Comments, read.Literals, read.Holes
	default:
		reason = "unadmitted-dialect"
	}
	out := Lexical{Reason: reason, Spans: []LexicalSpan{}}
	if len(src) == 0 {
		return out
	}
	if reason != "" {
		out.Spans = append(out.Spans, LexicalSpan{LexicalUnknown, 0, len(src)})
		return out
	}
	class := make([]string, len(src))
	paint := func(spans [][2]int, value string, trim int) {
		for _, s := range spans {
			for i := s[0] + trim; i < s[1]-min(trim, 1); i++ {
				class[i] = value
			}
		}
	}
	// Outer literals first: a hole clears its expression, and what nests inside it is painted again.
	nested := slices.Concat(strings, holes)
	slices.SortStableFunc(nested, func(a, b [2]int) int { return a[0] - b[0] })
	for _, s := range nested {
		if slices.Contains(holes, s) {
			paint([][2]int{s}, LexicalCode, len("${"))
		} else {
			paint([][2]int{s}, LexicalString, 0)
		}
	}
	paint(comments, LexicalComment, 0)
	for i, c := range class {
		if c == "" {
			c = LexicalCode
		}
		if n := len(out.Spans); n > 0 && out.Spans[n-1].Class == c {
			out.Spans[n-1].End = i + 1
			continue
		}
		out.Spans = append(out.Spans, LexicalSpan{c, i, i + 1})
	}
	return out
}

// goLexical reads the comments and literals with go/scanner once go/parser accepts the file.
func goLexical(src []byte) (comments, strings [][2]int, reason string) {
	if _, err := parser.ParseFile(token.NewFileSet(), "", src, parser.SkipObjectResolution); err != nil {
		return nil, nil, "syntax-error"
	}
	err := scanGoTokens(src, func(kind token.Token, start, end int) {
		switch kind {
		case token.COMMENT:
			comments = append(comments, [2]int{start, end})
		case token.STRING, token.CHAR:
			strings = append(strings, [2]int{start, end})
		}
	})
	if err != nil {
		return nil, nil, "unreadable"
	}
	return comments, strings, ""
}
