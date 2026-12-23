package extractor

import (
	"context"
	"errors"
	"path"
	"slices"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// ScriptLexical holds the half-open byte spans of the identifiers, comments and
// string literal text of one TypeScript or JavaScript file, in source order.
type ScriptLexical struct {
	Names, Comments, Strings [][2]int
	// Literals are whole string and template literals, quotes included. Holes are the
	// template substitutions inside them, from "${" through "}".
	Literals, Holes [][2]int
}

// Why a script file has no lexical read.
const (
	ScriptSyntaxError = "syntax-error"
	ScriptUnreadable  = "unreadable"
	ScriptReadLimit   = "read-limit"
)

// The captures both grammars share. An identifier is what the TypeScript
// compiler parses as one, so the meta property names are here.
const scriptNamesQuery = `
[(identifier) (property_identifier) (shorthand_property_identifier)
 (shorthand_property_identifier_pattern) (statement_identifier)
 (private_property_identifier) (undefined)] @name
(meta_property ["meta" "target"] @name)
(comment) @comment
(hash_bang_line) @comment
(string_fragment) @string
[(string) (template_string)] @literal
(template_substitution) @hole
(class_body (method_definition name: (property_identifier) @constructor))
(class_body (method_definition ["get" "set" "*"] name: (property_identifier) @member))
`

// The TypeScript grammars have no node for these.
const plainNamesQuery = `
(export_specifier "default" @name)
(import_specifier "default" @name)
(namespace_export "default" @name)
`

// The type forms the JavaScript grammar does not have.
const typedNamesQuery = `
(template_literal_type) @literal
(template_type) @hole
(type_identifier) @name
[(required_parameter pattern: (this) @name) (optional_parameter pattern: (this) @name)]
(as_expression "const" @name)
(ambient_declaration "global" @name)
(literal_type (undefined) @keyword)
(this) @this
(type_query) @query
(type_identifier) @type
(class_body (method_signature name: (property_identifier) @constructor))
(class_body (method_signature ["get" "set" "*"] name: (property_identifier) @member))
`

// The TSX grammar has no type assertion.
const assertionQuery = `
(type_assertion (type_arguments "const" @name))
`

// ScanScriptLexical reads a whole file or returns the reason it could not. The
// file name selects the grammar. Any grammar recovery refuses the file.
func ScanScriptLexical(ctx context.Context, name string, src []byte) (ScriptLexical, string) {
	grammar, entry, text := "javascript", "tree_sitter_javascript", scriptNamesQuery+plainNamesQuery
	switch path.Ext(name) {
	case ".ts", ".mts", ".cts":
		grammar, entry, text = "typescript", "tree_sitter_typescript", scriptNamesQuery+typedNamesQuery+assertionQuery
	case ".tsx":
		grammar, entry, text = "typescript", "tree_sitter_tsx", scriptNamesQuery+typedNamesQuery
	}
	lease, err := tsengine.AcquireParser(ctx, "script-occurrences-"+entry, grammar, entry)
	if err != nil {
		return ScriptLexical{}, ScriptUnreadable
	}
	defer lease.Release()
	parser := lease.Parser()
	query, ok := parser.Cached("script-names").(*tsengine.Query)
	if !ok {
		if query, err = parser.CompileQuery(text); err != nil {
			return ScriptLexical{}, ScriptUnreadable
		}
		query.CaptureNodeTypes()
		parser.SetCached("script-names", query)
	}
	tree, err := parser.Parse(src)
	if err != nil {
		lease.Discard()
		return ScriptLexical{}, scriptFailure(err)
	}
	defer tree.Close()
	flagged, err := tree.RootErrorFlag()
	if err != nil {
		return ScriptLexical{}, scriptFailure(err)
	}
	if flagged {
		return ScriptLexical{}, ScriptSyntaxError
	}
	matches, err := query.Run(tree)
	if err != nil {
		return ScriptLexical{}, scriptFailure(err)
	}
	return scriptSpans(src, matches), ""
}

func scriptFailure(err error) string {
	var budget *tsengine.BudgetError
	if errors.As(err, &budget) {
		return ScriptReadLimit
	}
	return ScriptUnreadable
}

// scriptSpans sorts the captures. A class member named constructor is the
// keyword, not a name, unless it is an accessor or a generator.
func scriptSpans(src []byte, matches []tsengine.Match) ScriptLexical {
	var out ScriptLexical
	constructors, members, keywords := map[[2]int]bool{}, map[[2]int]bool{}, map[[2]int]bool{}
	var selves, queries [][2]int
	for _, match := range matches {
		for _, capture := range match.Captures {
			span := [2]int{int(capture.Node.StartByte), int(capture.Node.EndByte)}
			if span[0] == span[1] {
				continue
			}
			switch capture.Name {
			case "this":
				selves = append(selves, span)
			case "query":
				queries = append(queries, span)
			case "name":
				out.Names = append(out.Names, span)
			case "comment":
				out.Comments = append(out.Comments, span)
			case "string":
				out.Strings = append(out.Strings, span)
			case "literal":
				out.Literals = append(out.Literals, span)
			case "hole":
				out.Holes = append(out.Holes, span)
			case "constructor":
				constructors[span] = string(src[span[0]:span[1]]) == "constructor"
			case "member":
				members[span] = true
			case "keyword":
				keywords[span] = true
			case "type":
				// The grammar reads this keyword type as a type name.
				if string(src[span[0]:span[1]]) == "bigint" && (span[0] == 0 || src[span[0]-1] != '.') {
					keywords[span] = true
				}
			}
		}
	}
	// In a typeof query, at any depth, this is a name.
	for _, span := range selves {
		if slices.ContainsFunc(queries, func(q [2]int) bool { return q[0] <= span[0] && span[1] <= q[1] }) {
			out.Names = append(out.Names, span)
		}
	}
	for _, spans := range [][][2]int{out.Names, out.Comments, out.Strings} {
		slices.SortFunc(spans, func(a, b [2]int) int { return a[0] - b[0] })
	}
	out.Names = slices.DeleteFunc(slices.Compact(out.Names), func(span [2]int) bool {
		return keywords[span] || constructors[span] && !members[span]
	})
	return out
}
