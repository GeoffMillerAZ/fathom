package extractor

import (
	"bytes"
	"context"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// JavaLexical holds the half-open byte spans of the identifiers, comments and
// string literal text of one Java file, in source order.
type JavaLexical struct {
	Names, Comments, Strings [][2]int
}

// JavaUnicodeEscape refuses a file whose written bytes are not what Java reads.
const JavaUnicodeEscape = "unicode-escape"

// An underscore that declares nothing is a name to the compiler too.
const javaNamesQuery = `
[(identifier) (type_identifier) (underscore_pattern)] @name
[(line_comment) (block_comment)] @comment
[(string_fragment) (multiline_string_fragment)] @string
`

// ScanJavaLexical reads a whole file or returns the reason it could not. Any
// grammar recovery refuses the file. The reasons are those of
// ScanScriptLexical and JavaUnicodeEscape.
func ScanJavaLexical(ctx context.Context, src []byte) (JavaLexical, string) {
	if javaEscapedCode(src) {
		return JavaLexical{}, JavaUnicodeEscape
	}
	lease, err := tsengine.AcquireParser(ctx, "java-occurrences", "java", "tree_sitter_java")
	if err != nil {
		return JavaLexical{}, ScriptUnreadable
	}
	defer lease.Release()
	parser := lease.Parser()
	query, ok := parser.Cached("java-names").(*tsengine.Query)
	if !ok {
		if query, err = parser.CompileQuery(javaNamesQuery); err != nil {
			return JavaLexical{}, ScriptUnreadable
		}
		query.CaptureNodeTypes()
		parser.SetCached("java-names", query)
	}
	tree, err := parser.Parse(src)
	if err != nil {
		lease.Discard()
		return JavaLexical{}, scriptFailure(err)
	}
	defer tree.Close()
	flagged, err := tree.RootErrorFlag()
	if err != nil {
		return JavaLexical{}, scriptFailure(err)
	}
	if flagged {
		return JavaLexical{}, ScriptSyntaxError
	}
	matches, err := query.Run(tree)
	if err != nil {
		return JavaLexical{}, scriptFailure(err)
	}
	var out JavaLexical
	for _, match := range matches {
		for _, capture := range match.Captures {
			span := [2]int{int(capture.Node.StartByte), int(capture.Node.EndByte)}
			if span[0] == span[1] {
				continue
			}
			switch capture.Name {
			case "name":
				// The grammar reads the inferred type as a type name.
				if string(src[span[0]:span[1]]) != "var" || capture.Type != "type_identifier" {
					out.Names = append(out.Names, span)
				}
			case "comment":
				out.Comments = append(out.Comments, span)
			case "string":
				out.Strings = append(out.Strings, span)
			}
		}
	}
	for _, spans := range [][][2]int{out.Names, out.Comments, out.Strings} {
		slices.SortFunc(spans, func(a, b [2]int) int { return a[0] - b[0] })
	}
	out.Names = slices.Compact(out.Names)
	return out, ""
}

// javaEscapedCode reports a Unicode escape outside comments and literals, and
// one anywhere that stands for a character that ends a comment or a literal.
func javaEscapedCode(src []byte) bool {
	var quote string // the closer of the open comment or literal
	for i := 0; i < len(src); i++ {
		rest := src[i:]
		switch {
		case src[i] == '\\':
			digits := 1
			for digits < len(rest) && rest[digits] == 'u' {
				digits++
			}
			if digits == 1 {
				if quote != "\n" && quote != "*/" {
					i++ // an ordinary escape
				}
				continue
			}
			if quote == "" || digits+4 > len(rest) {
				return true
			}
			switch strings.ToLower(string(rest[digits : digits+4])) {
			case "000a", "000d", "0022", "0027", "002a", "002f", "005c":
				return true
			}
			i += digits + 3
		case quote != "":
			if bytes.HasPrefix(rest, []byte(quote)) || quote != "*/" && quote != `"""` && (src[i] == '\n' || src[i] == '\r') {
				i += len(quote) - 1
				quote = ""
			}
		case bytes.HasPrefix(rest, []byte("//")):
			quote, i = "\n", i+1
		case bytes.HasPrefix(rest, []byte("/*")):
			quote, i = "*/", i+1
		case bytes.HasPrefix(rest, []byte(`"""`)):
			quote, i = `"""`, i+2
		case src[i] == '"' || src[i] == '\'':
			quote = string(src[i])
		}
	}
	return false
}
