package lang_test

import (
	"strings"
	"testing"
)

func TestCSharpFileScopedNamespaceSpan(t *testing.T) {
	r := newReader(t)
	const src = `namespace Example.Tools;

using System;

class Example
{
    public static int Value() => 5;
}

#region Other types
class Other {}
#endregion

// Trailing trivia is outside the namespace.
// This line is outside it too.
`
	res := extract(t, r, "example.cs", src)
	want := map[string][2]int{
		"CSharpNamespace": {1, 11},
		"CSharpClass":     {5, 8},
		"CSharpMethod":    {7, 7},
	}
	for _, symbol := range res.Symbols {
		if symbol.Name == "Other" {
			continue
		}
		if span, ok := want[symbol.Kind]; ok {
			if got := [2]int{symbol.Line, symbol.EndLine}; got != span {
				t.Errorf("%s span = %v, want %v", symbol.Kind, got, span)
			}
			delete(want, symbol.Kind)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing symbols: %v", want)
	}
}

func TestCPPContinuedMacroSpan(t *testing.T) {
	r := newReader(t)
	const src = `int before() { return 1; }
#define SUPPLY(x) \
    do { \
        /* comment */ \
        (x); \
    } while (false)
`
	for _, newline := range []struct{ name, value string }{{"LF", "\n"}, {"CRLF", "\r\n"}} {
		t.Run(newline.name, func(t *testing.T) {
			res := extract(t, r, "example.cpp", strings.ReplaceAll(src, "\n", newline.value))
			want := map[string][2]int{"before": {1, 1}, "SUPPLY": {2, 6}}
			for _, symbol := range res.Symbols {
				if span, ok := want[symbol.Name]; ok {
					if got := [2]int{symbol.Line, symbol.EndLine}; got != span {
						t.Errorf("%s span = %v, want %v", symbol.Name, got, span)
					}
					delete(want, symbol.Name)
				}
			}
			if len(want) != 0 {
				t.Fatalf("missing symbols: %v", want)
			}
		})
	}
}

func TestCSharpFileScopedNamespaceConditionalSpan(t *testing.T) {
	r := newReader(t)
	for _, tc := range []struct {
		name, src string
		end       int
	}{
		{"inactive class", "namespace N;\n#if false\nclass Hidden {}\n#endif\n", 1},
		{"parenthesized false", "namespace N;\n#if (false)\nclass Hidden {}\n#endif\n", 1},
		{"recovery", "namespace N;\nclass Live {\n int F(int b) => Sum(\n#if true\n b,\n#endif\n b);\n}\n#if false\nclass Hidden {}\n#endif\n", 8},
		{"active using", "namespace N;\n#if true\nusing System;\n#endif\n", 3},
		{"active nested extern", "namespace N;\n#if true\n#if true\nextern alias X;\n#endif\n#endif\n", 4},
		{"inactive outer group", "namespace N;\n#if false\n#if true\nusing System;\n#endif\n#endif\n", 1},
		{"active else", "namespace N;\n#if false\nclass Hidden {}\n#else\nclass Visible {}\n#endif\n", 5},
		{"unknown symbol", "namespace N;\n#if FEATURE\nclass Potential {}\n#endif\n", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := extract(t, r, "example.cs", tc.src)
			for _, symbol := range res.Symbols {
				if symbol.Kind == "CSharpNamespace" {
					if symbol.EndLine != tc.end {
						t.Errorf("namespace end = %d, want %d", symbol.EndLine, tc.end)
					}
					return
				}
			}
			t.Fatal("missing namespace")
		})
	}
}

func TestCPPMultilineMacroCommentSpan(t *testing.T) {
	r := newReader(t)
	const src = `#define SUPPLY(x) (x) /* a comment
    still a comment */ \
    + 3 \
    + 4
;
int after() { return 0; }
`
	for _, newline := range []struct{ name, value string }{{"LF", "\n"}, {"CRLF", "\r\n"}} {
		t.Run(newline.name, func(t *testing.T) {
			res := extract(t, r, "example.cpp", strings.ReplaceAll(src, "\n", newline.value))
			want := map[string][2]int{"SUPPLY": {1, 4}, "after": {6, 6}}
			for _, symbol := range res.Symbols {
				if span, ok := want[symbol.Name]; ok {
					if got := [2]int{symbol.Line, symbol.EndLine}; got != span {
						t.Errorf("%s span = %v, want %v", symbol.Name, got, span)
					}
					delete(want, symbol.Name)
				}
			}
			if len(want) != 0 {
				t.Fatalf("missing symbols: %v", want)
			}
		})
	}
}
