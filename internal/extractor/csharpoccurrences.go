package extractor

import (
	"bytes"
	"context"
	"slices"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// CSharpLexical holds the half-open byte spans of the identifiers, comments and
// string literal text of one C# file, in source order.
type CSharpLexical struct {
	Names, Comments, Strings [][2]int
}

// The refusals of ScanCSharpLexical that are its own.
const (
	CSharpUnicodeEscape        = "unicode-escape"
	CSharpConditionalDirective = "conditional-directive"
)

// The grammar gives some words the C# compiler reads as identifiers their own
// node types.
const csharpNamesQuery = `
[(identifier) (implicit_parameter) (implicit_type) (predefined_type) (type_parameter_constraint)] @name
["Cdecl" "Stdcall" "Thiscall" "Fastcall"] @name
(switch_section (discard) @name)
(is_pattern_expression (discard) @name)
(declaration_expression (identifier) @discard)
(declaration_pattern (implicit_type) @keyword)
(collection_expression . (collection_element (expression_element (invocation_expression . (identifier) @with))))
(property_declaration (accessor_list (accessor_declaration) @accessor))
(property_declaration (arrow_expression_clause) @accessor)
(comment) @comment
[(string_literal_content) (string_content) (raw_string_content) (verbatim_string_literal)] @string
`

// ScanCSharpLexical reads a whole file or returns the reason it could not. Any
// grammar recovery, a Unicode escape in a name and an #if, #elif or #else
// refuse the file. The other reasons are those of ScanScriptLexical.
func ScanCSharpLexical(ctx context.Context, src []byte) (CSharpLexical, string) {
	directives, conditional := csharpDirectiveSpans(src)
	if conditional {
		return CSharpLexical{}, CSharpConditionalDirective
	}
	lease, err := tsengine.AcquireParser(ctx, "csharp-occurrences", "csharp", "tree_sitter_c_sharp")
	if err != nil {
		return CSharpLexical{}, ScriptUnreadable
	}
	defer lease.Release()
	parser := lease.Parser()
	query, ok := parser.Cached("csharp-names").(*tsengine.Query)
	if !ok {
		if query, err = parser.CompileQuery(csharpNamesQuery); err != nil {
			return CSharpLexical{}, ScriptUnreadable
		}
		query.CaptureNodeTypes()
		parser.SetCached("csharp-names", query)
	}
	tree, err := parser.Parse(src)
	if err != nil {
		lease.Discard()
		return CSharpLexical{}, scriptFailure(err)
	}
	defer tree.Close()
	flagged, err := tree.RootErrorFlag()
	if err != nil {
		return CSharpLexical{}, scriptFailure(err)
	}
	if flagged {
		return CSharpLexical{}, ScriptSyntaxError
	}
	matches, err := query.Run(tree)
	if err != nil {
		return CSharpLexical{}, scriptFailure(err)
	}
	var out CSharpLexical
	var keywords, accessors, fields [][2]int
	for _, match := range matches {
		for _, capture := range match.Captures {
			span := [2]int{int(capture.Node.StartByte), int(capture.Node.EndByte)}
			if span[0] == span[1] {
				continue
			}
			switch capture.Name {
			case "name":
				text := src[span[0]:span[1]]
				switch {
				case slices.ContainsFunc(directives, func(d [2]int) bool { return d[0] <= span[0] && span[0] < d[1] }):
				case bytes.IndexByte(text, '\\') >= 0:
					return CSharpLexical{}, CSharpUnicodeEscape
				case csharpNameToken(string(text), capture.Type):
					out.Names = append(out.Names, span)
					if string(text) == "field" {
						fields = append(fields, span)
					}
					if string(text) == "global" && bytes.HasPrefix(bytes.TrimSpace(src[span[1]:]), []byte("::")) {
						keywords = append(keywords, span)
					}
				}
			case "with":
				// A first element with(...) gives collection arguments.
				if string(src[span[0]:span[1]]) == "with" {
					keywords = append(keywords, span)
				}
			case "discard":
				if string(src[span[0]:span[1]]) == "_" {
					keywords = append(keywords, span)
				}
			case "keyword":
				keywords = append(keywords, span)
			case "accessor":
				accessors = append(accessors, span)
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
	// In a property accessor, field as a primary expression is the keyword for
	// the backing field.
	fields = slices.DeleteFunc(fields, func(f [2]int) bool {
		return !slices.ContainsFunc(accessors, func(a [2]int) bool { return a[0] <= f[0] && f[1] <= a[1] })
	})
	if len(fields) > 0 {
		primary, err := csharpPrimaryNames(parser, tree, src, fields)
		if err != nil {
			return CSharpLexical{}, scriptFailure(err)
		}
		keywords = append(keywords, primary...)
	}
	out.Names = slices.DeleteFunc(slices.Compact(out.Names), func(n [2]int) bool { return slices.Contains(keywords, n) })
	return out, ""
}

// The first pattern gives each identifier its parent. The others give member
// names that look like expressions: the left side of an object initializer and
// the path of a property pattern.
const csharpParentsQuery = `
(_ (identifier) @name) @parent
(initializer_expression (assignment_expression . (identifier) @member))
(subpattern . (member_access_expression) @member)
`

// csharpPrimaryNames returns those of the identifiers that stand where the
// compiler reads a primary expression. A position it does not list keeps its
// identifier.
func csharpPrimaryNames(parser *tsengine.Parser, tree *tsengine.Tree, src []byte, names [][2]int) ([][2]int, error) {
	query, ok := parser.Cached("csharp-parents").(*tsengine.Query)
	if !ok {
		var err error
		if query, err = parser.CompileQuery(csharpParentsQuery); err != nil {
			return nil, err
		}
		query.CaptureNodeTypes()
		parser.SetCached("csharp-parents", query)
	}
	matches, err := query.Run(tree)
	if err != nil {
		return nil, err
	}
	var primary, members [][2]int
	for _, match := range matches {
		var name, parent [2]int
		var node string
		for _, capture := range match.Captures {
			span := [2]int{int(capture.Node.StartByte), int(capture.Node.EndByte)}
			switch capture.Name {
			case "name":
				name = span
			case "parent":
				parent, node = span, capture.Type
			case "member":
				members = append(members, span)
			}
		}
		if slices.Contains(names, name) && csharpPrimary(node, name[0] == parent[0], src[:name[0]], src[name[1]:]) {
			primary = append(primary, name)
		}
	}
	return slices.DeleteFunc(primary, func(n [2]int) bool {
		return slices.ContainsFunc(members, func(m [2]int) bool { return m[0] == n[0] })
	}), nil
}

// csharpPrimary judges an identifier by its parent node, whether it starts
// that node and the text around it.
func csharpPrimary(parent string, first bool, before, after []byte) bool {
	before, after = bytes.TrimSpace(before), bytes.TrimSpace(after)
	follows := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return bytes.HasSuffix(before, []byte(w)) })
	}
	single := func(c byte) bool {
		return len(after) > 0 && after[0] == c && (len(after) == 1 || after[1] != c)
	}
	switch parent {
	case "arrow_expression_clause", "return_statement", "yield_statement", "throw_statement", "throw_expression",
		"expression_statement", "parenthesized_expression", "conditional_expression", "assignment_expression",
		"prefix_unary_expression", "postfix_unary_expression", "await_expression", "range_expression",
		"interpolation", "initializer_expression", "with_initializer", "expression_element", "spread_element",
		"if_statement", "while_statement", "do_statement", "lock_statement", "switch_statement",
		"let_clause", "where_clause", "select_clause", "group_clause", "order_by_clause":
		return true
	case "member_access_expression", "element_access_expression", "conditional_access_expression",
		"invocation_expression", "switch_expression", "with_expression", "is_pattern_expression":
		return first
	case "variable_declarator", "lambda_expression", "switch_expression_arm":
		return !first
	case "binary_expression":
		return !follows("is", "as")
	case "argument":
		return !single(':')
	case "anonymous_object_creation_expression":
		return !single('=')
	case "from_clause", "foreach_statement":
		return follows("in")
	case "cast_expression":
		// The grammar reads (field) + x as a cast.
		rest, closed := bytes.CutPrefix(after, []byte(")"))
		rest = bytes.TrimSpace(rest)
		return follows(")") || closed && len(rest) > 0 && bytes.IndexByte([]byte("+-&*"), rest[0]) >= 0
	}
	return false
}

// csharpNameToken reports whether the compiler reads a captured word as an
// identifier token.
func csharpNameToken(text, node string) bool {
	switch node {
	case "predefined_type":
		return text == "nint" || text == "nuint"
	case "type_parameter_constraint":
		return text == "unmanaged" || text == "notnull"
	case "identifier":
		return text != "__arglist"
	}
	return true
}

// csharpDirectiveSpans returns the lines that are preprocessing directives and
// whether one of them opens or switches a conditional branch. It stops there.
func csharpDirectiveSpans(src []byte) (spans [][2]int, conditional bool) {
	var lex csharpLexState
	start := 0
	if bytes.HasPrefix(src, []byte("\ufeff")) {
		start = 3
	}
	for start < len(src) {
		end := len(src)
		if i := bytes.IndexAny(src[start:], "\r\n"); i >= 0 {
			end = start + i
		}
		line := src[start:end]
		directive := ""
		if !lex.open() {
			directive = csharpDirective(line)
		}
		switch directive {
		case "":
			lex.scan(line)
		case "if", "elif", "else":
			return spans, true
		default:
			spans = append(spans, [2]int{start, end})
		}
		start = end + 1
	}
	return spans, false
}
