package extractor

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

const csharpFingerprintDomain = "csharp-context-v1"

// The written tree, anonymous punctuation included. As for the script
// dialects, it runs only on the library door.
const csharpFingerprintQuery = `
(_ _ @child) @parent
(_ name: (_) @name) @owner
(_ body: (_) @body) @owner
`

// csharpFingerprintDirective is a preprocessor line. #region and #endregion are layout.
// The other lines are context, and a file with a conditional one is withheld:
// which of its branches compiles is the build's choice, not the file's.
var csharpFingerprintDirective = regexp.MustCompile(`(?m)^[\t\v\f\p{Zs}]*#[\t\p{Zs}]*([a-z]+)[^\r\n]*`)

type csharpFingerprintFile struct {
	syntax     *tsFingerprintFile
	defs       map[tsFingerprintSpan]*tsFingerprintSyntax
	context    []goToken // the file's part of every context value
	directives []csharpDirectiveAt
	hazards    []tsFingerprintSpan
}

// csharpDirectiveAt is one directive line that is not layout: it governs what
// is written after it.
type csharpDirectiveAt struct {
	at    uint32
	token goToken
}

// plainCSharpSource reports whether the file's line breaks and encoding are
// ones the grammar and the compiler read alike: C# also ends a line, and so a
// comment, at a lone CR, U+0085, U+2028 and U+2029.
func plainCSharpSource(src []byte) bool {
	return validTypeScriptFingerprintSource(src) && utf8.Valid(src) && !bytes.Contains(src, []byte{0xc2, 0x85})
}

// readCSharpFingerprints reads the file's fingerprint syntax, nil when no
// symbol of the file may carry one. errCount is as in
// readTypeScriptFingerprints.
func readCSharpFingerprints(p *tsengine.Parser, tree *tsengine.Tree, src []byte, errCount func() (int, bool)) *csharpFingerprintFile {
	if !plainCSharpSource(src) {
		return nil
	}
	var directives []csharpDirectiveAt
	text := bytes.TrimPrefix(src, []byte("\ufeff"))
	for _, m := range csharpFingerprintDirective.FindAllSubmatchIndex(text, -1) {
		switch string(text[m[2]:m[3]]) {
		case "if", "elif", "else", "endif":
			return nil
		case "region", "endregion":
		default:
			directives = append(directives, csharpDirectiveAt{uint32(len(src) - len(text) + m[0]),
				goToken{kind: "directive", text: strings.TrimSpace(string(text[m[0]:m[1]]))}})
		}
	}
	if n, ok := errCount(); n != 0 || !ok {
		return nil
	}
	q, ok := p.Cached(csharpFingerprintQuery).(*tsengine.Query)
	if !ok {
		var err error
		if q, err = p.CompileQuery(csharpFingerprintQuery); err != nil {
			return nil
		}
		q.CaptureNodeTypes()
		p.SetCached(csharpFingerprintQuery, q)
	}
	matches, err := q.Run(tree)
	if err != nil {
		return nil
	}
	syntax := &tsFingerprintFile{src: src, ranges: core.NewSourceIndex(src)}
	syntax.collectSyntax(matches)
	f := &csharpFingerprintFile{syntax: syntax, directives: directives, defs: make(map[tsFingerprintSpan]*tsFingerprintSyntax)}
	f.context = []goToken{{kind: csharpFingerprintDomain}}
	// Source order, so the context does not follow the query's match order.
	slices.SortStableFunc(syntax.nodes, func(a, b *tsFingerprintSyntax) int { return int(a.start) - int(b.start) })
	for _, n := range syntax.nodes {
		f.checkGaps(n)
		switch n.kind {
		case "preproc_if", "preproc_elif", "preproc_else":
			// appendTokens leaves directive nodes out, so a conditional the
			// line scan did not see must not reach it.
			return nil
		case "class_declaration", "record_declaration", "struct_declaration", "interface_declaration",
			"enum_declaration", "method_declaration", "constructor_declaration", "conversion_operator_declaration",
			"property_declaration", "delegate_declaration", "indexer_declaration", "event_declaration":
			f.defs[n.tsFingerprintSpan] = n
		case "using_directive", "extern_alias_directive", "global_attribute", "global_attribute_list":
			f.context = append(f.context, goToken{kind: "file-directive"})
			f.context = append(f.context, f.owners(n)...)
			f.context = f.appendTokens(f.context, n, nil)
		case "file_scoped_namespace_declaration":
			f.context = append(f.context, goToken{kind: "file-namespace"})
			f.context = f.appendTokens(f.context, n.name, nil)
		}
	}
	return f
}

// csharpAtomic is a node whose whole text is one token: the text between the
// children of a literal is part of its value.
func csharpAtomic(kind string) bool {
	switch kind {
	case "string_literal", "verbatim_string_literal", "raw_string_literal", "interpolated_string_expression", "character_literal":
		return true
	}
	return false
}

// checkGaps notes a node with source between its children that no child holds:
// a token stream read from the leaves would lose it.
func (f *csharpFingerprintFile) checkGaps(n *tsFingerprintSyntax) {
	if len(n.children) == 0 || csharpAtomic(n.kind) || strings.HasPrefix(n.kind, "preproc") {
		return
	}
	at := n.start
	for _, child := range n.children {
		if child.start > at && len(bytes.Trim(f.syntax.src[at:child.start], " \t\r\n\v\f")) != 0 {
			f.hazards = append(f.hazards, tsFingerprintSpan{at, child.start})
		}
		at = max(at, child.end)
	}
	if n.end > at && len(bytes.Trim(f.syntax.src[at:n.end], " \t\r\n\v\f")) != 0 {
		f.hazards = append(f.hazards, tsFingerprintSpan{at, n.end})
	}
}

// appendTokens appends n's written tokens in source order, without comments,
// directives and the subtree skip.
func (f *csharpFingerprintFile) appendTokens(out []goToken, n, skip *tsFingerprintSyntax) []goToken {
	switch {
	case n == nil || n == skip || n.kind == "comment" || strings.HasPrefix(n.kind, "preproc"):
	case csharpAtomic(n.kind) || len(n.children) == 0:
		if n.start < n.end {
			out = append(out, goToken{n.kind, n.text(f.syntax.src)})
		}
	default:
		for _, child := range n.children {
			out = f.appendTokens(out, child, skip)
		}
	}
	return out
}

// owners is the enclosing namespaces and types, outermost first: a
// namespace's name, and a type's whole header, its body left out.
func (f *csharpFingerprintFile) owners(n *tsFingerprintSyntax) []goToken {
	var ancestors []*tsFingerprintSyntax
	for p := n.parent; p != nil; p = p.parent {
		ancestors = append(ancestors, p)
	}
	var out []goToken
	for _, p := range slices.Backward(ancestors) {
		switch p.kind {
		case "namespace_declaration":
			out = append(out, goToken{kind: "namespace"})
			out = f.appendTokens(out, p.name, nil)
		case "class_declaration", "record_declaration", "struct_declaration", "interface_declaration":
			out = append(out, goToken{kind: "owner"})
			out = f.appendTokens(out, p, p.body)
		}
	}
	return out
}

// bodyStart is where n's body begins: a constructor's initializer or block, a
// member's block, accessor list, arrow clause or initializer, a type's member
// list. It is n.end for a declaration with none.
func csharpBodyStart(n *tsFingerprintSyntax) uint32 {
	for _, child := range n.children {
		switch child.kind {
		case "block", "arrow_expression_clause", "accessor_list", "declaration_list",
			"enum_member_declaration_list", "constructor_initializer", "=":
			return child.start
		}
	}
	return n.end
}

func (f *csharpFingerprintFile) fingerprint(def *tsDef) NodeFingerprint {
	unknown := NodeFingerprint{Withheld: WithheldNoExactNode}
	switch def.kind {
	case "CSharpField", "CSharpEnumMember":
		return NodeFingerprint{Withheld: WithheldField}
	}
	if f == nil {
		return unknown
	}
	n := f.defs[tsFingerprintSpan{def.start, def.end}]
	if n == nil {
		return unknown
	}
	for _, hazard := range f.hazards {
		if n.start <= hazard.start && hazard.end <= n.end {
			return unknown
		}
	}
	bodyStart := csharpBodyStart(n)
	var signature, body []goToken
	for _, child := range n.children {
		if child.start < bodyStart {
			signature = f.appendTokens(signature, child, nil)
		} else {
			body = f.appendTokens(body, child, nil)
		}
	}
	rng, ok := f.syntax.ranges.Range(int(n.start), int(n.end))
	if !ok || len(signature) == 0 {
		return unknown
	}
	context := slices.Clone(f.context)
	for _, d := range f.directives {
		// One written inside the declaration governs part of it only, which
		// no value here says.
		if d.at >= n.start && d.at < n.end {
			return unknown
		}
		if d.at < n.start {
			context = append(context, d.token)
		}
	}
	context = append(context, goToken{kind: "owners"})
	fp := NodeFingerprint{Signature: encodeTokens(signature), Node: &rng,
		Context: encodeTokens(append(context, f.owners(n)...))}
	if len(body) != 0 {
		fp.Body = encodeTokens(body)
	}
	return fp
}
