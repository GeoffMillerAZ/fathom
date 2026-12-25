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

// withheldExtensionBlock names a file holding a C# 14 extension block. The
// grammar does not know the block, so no declaration of the file is valued.
const withheldExtensionBlock = "extension-block"

// csharpExtensionHead is the head of an extension block: the word after a line
// start or punctuation, parameters, any constraints and a brace, with comments
// anywhere between. A match in a string or a comment only makes the file read
// unknown.
var csharpExtensionHead = regexp.MustCompile(`(?m)(?:^|[{};\]]|\*/)[\t\v\f\p{Zs}]*extension` + csharpGap +
	`(?:<[^()]*>)?` + csharpGap + `\([^;{}]*\)` + csharpGap + `(?:where\b(?:` + csharpComment + `|[^{};])*)?\{`)

// csharpComment is a comment, and csharpGap the space and comments between two tokens.
const (
	csharpComment = `//[^\r\n]*|/\*(?s:.*?)\*/`
	csharpGap     = `(?:[\s\v\p{Zs}]|` + csharpComment + `)*`
)

// isCSharpExtensionBlock reports a def the grammar made of an extension block,
// which is no method.
func isCSharpExtensionBlock(src []byte, d *tsDef) bool {
	if d.kind != "CSharpMethod" || d.qualName[strings.LastIndex(d.qualName, ".")+1:] != "extension" {
		return false
	}
	at := csharpExtensionHead.FindIndex(src[d.start:d.end])
	return at != nil && at[0] == 0
}

type csharpFingerprintFile struct {
	extension  bool
	syntax     *tsFingerprintFile
	defs       map[tsFingerprintSpan]*tsFingerprintSyntax
	context    []goToken // the file's part of every context value
	namespace  []goToken // the file-scoped namespace, the outermost owner
	directives []csharpDirectiveAt
	hazards    []tsFingerprintSpan
}

// csharpRegionText is src with the slashes and backslashes that end a #region,
// #endregion, #error or #warning line blanked, offsets unchanged, src itself
// when there are none. The pinned grammar runs such a line's text on into the
// next line, which takes an attribute list from the declaration after it.
// Only the parse reads the result.
func csharpRegionText(src []byte) []byte {
	out, copied := src, false
	var lex csharpLexState
	for at := 0; at < len(src); {
		end := len(src)
		if i := bytes.IndexByte(src[at:], '\n'); i >= 0 {
			end = at + i + 1
		}
		line := bytes.TrimPrefix(src[at:end], []byte("\ufeff"))
		directive := ""
		if !lex.open() {
			directive = csharpDirective(line)
		}
		switch directive {
		case "region", "endregion", "error", "warning":
			last := at + len(bytes.TrimRight(src[at:end], "\r\n"))
			for i := last - 1; i >= at && (src[i] == '/' || src[i] == '\\'); i-- {
				if !copied {
					out, copied = bytes.Clone(src), true
				}
				out[i] = ' '
			}
		case "":
			lex.scan(line)
		}
		at = end
	}
	return out
}

// csharpPreprocessTexts is csharpConditionalTexts, each with its region lines
// read as the first parse reads them.
func csharpPreprocessTexts(src []byte) [][]byte {
	texts := csharpConditionalTexts(src)
	for i := range texts {
		texts[i] = csharpRegionText(texts[i])
	}
	return texts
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
	if csharpExtensionHead.Match(src) {
		return &csharpFingerprintFile{extension: true}
	}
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
			f.context = append(f.context, f.namespace...)
			f.context = append(f.context, f.owners(n)...)
			f.context = f.appendTokens(f.context, n, nil)
		case "file_scoped_namespace_declaration":
			// Written as a block namespace is, ahead of what follows it.
			f.namespace = f.appendTokens([]goToken{{kind: "namespace"}}, n.name, nil)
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
	if f != nil && f.extension {
		return NodeFingerprint{Withheld: withheldExtensionBlock}
	}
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
	context = append(context, f.namespace...)
	fp := NodeFingerprint{Signature: encodeTokens(splitCSharpClosers(signature)), Node: &rng,
		Context: encodeTokens(splitCSharpClosers(append(context, f.owners(n)...)))}
	if len(body) != 0 {
		fp.Body = encodeTokens(splitCSharpClosers(body))
	}
	return fp
}

// splitCSharpClosers splits a ">>" or ">>>" that closes type argument lists
// into single ">" tokens, as the compiler reads it. The grammar reads some such
// closers as a shift, known by a next token that can start no shift operand.
func splitCSharpClosers(toks []goToken) []goToken {
	var out []goToken
	done := 0
	for i, t := range toks {
		if t.text != ">>" && t.text != ">>>" || i+1 == len(toks) {
			continue
		}
		switch toks[i+1].text {
		case "{", ")", "]", "}", ":", ";", ",", ".", "?", "[":
		case "(":
			if i+2 == len(toks) || toks[i+2].text != ")" {
				continue
			}
		default:
			continue
		}
		out = append(out, toks[done:i]...)
		for range len(t.text) {
			out = append(out, goToken{kind: ">", text: ">"})
		}
		done = i + 1
	}
	if done == 0 {
		return toks
	}
	return append(out, toks[done:]...)
}
