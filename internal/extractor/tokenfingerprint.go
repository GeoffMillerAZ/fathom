package extractor

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// Token fingerprints (LP2-209): body, signature and context values from the
// leaves of the syntax tree, with no lexer of their own. Equal signature and
// body values mean equal token sequences. Every doubt withholds: a syntax
// error, or a byte of the declaration outside every leaf and comment.

// tokenDialect is what one dialect adds to the walk over its tree's leaves.
type tokenDialect struct {
	// atoms are kinds read as one token with their whole text.
	atoms map[string]bool
	// spaced are kinds whose whitespace between children is text.
	spaced map[string]bool
	// restricted are tokens after which a line break changes the reading, and
	// prefixed are tokens before which it does.
	restricted, prefixed map[string]bool
	// ends reports a node that a line break can end without a token.
	ends func(*tsFingerprintSyntax) bool
	// query reads the tree. Empty is the query of the script grammars.
	query string
	// comments are the kinds that are dropped.
	comments map[string]bool
	// lines marks every line break between two tokens, and two operators
	// written with nothing between them.
	lines bool
	// hidden are the words the grammar keeps in no leaf. They are read as
	// tokens where they stand, and a comment that is no node is dropped.
	hidden []string
	// space is the only bytes dropped between tokens. Empty is every space.
	space string
	// fingerprint reads one declaration where the walk of a script does not.
	fingerprint func(*tokenFile, *tsDef) NodeFingerprint
}

var tokenDialects = map[string]tokenDialect{
	"typescript": {
		atoms:      map[string]bool{"string": true, "template_string": true, "regex": true},
		spaced:     map[string]bool{"jsx_element": true, "jsx_fragment": true},
		restricted: map[string]bool{"return": true, "throw": true, "break": true, "continue": true, "yield": true, "async": true},
		prefixed:   map[string]bool{"++": true, "--": true},
		ends:       typeScriptSemicolonGrammar,
		comments:   map[string]bool{"comment": true, "hash_bang_line": true},
	},
	"kotlin": kotlinTokenDialect,
	"php":    phpTokenDialect,
}

type tokenFile struct {
	src     []byte
	ranges  core.SourceIndex
	dialect tokenDialect
	nodes   map[tsFingerprintSpan][]*tsFingerprintSyntax
	// shared counts the definitions on one span: a pattern binds several names.
	shared map[tsFingerprintSpan]int
	// blanked are the parts a repair overwrote before the parse (LP2-241).
	blanked [][2]int
	// last is where the token before the next one ends.
	last uint32
	// head is what every declaration of the file has in its context.
	head     []goToken
	headRead bool
}

// readTokenFingerprints reads the tree of one file of a token dialect. It is
// nil, so every value is withheld, when the dialect or the tree cannot be read.
func readTokenFingerprints(p *tsengine.Parser, tree *tsengine.Tree, dialect string, src []byte, defs []*tsDef, blanked [][2]int, errCount func() (int, bool)) *tokenFile {
	spec, ok := tokenDialects[dialect]
	if !ok || !validTypeScriptFingerprintSource(src) {
		return nil
	}
	syntax := readTokenSyntax(p, tree, src, cmp.Or(spec.query, tsFingerprintQuery), errCount)
	if syntax == nil {
		return nil
	}
	f := &tokenFile{src: src, ranges: core.NewSourceIndex(src), dialect: spec, blanked: blanked,
		nodes: map[tsFingerprintSpan][]*tsFingerprintSyntax{}, shared: map[tsFingerprintSpan]int{}}
	for _, n := range syntax.nodes {
		f.nodes[n.tsFingerprintSpan] = append(f.nodes[n.tsFingerprintSpan], n)
	}
	for _, d := range defs {
		// The module symbol is the file, whose span one declaration can fill.
		if d.kind == "JSModule" {
			continue
		}
		f.shared[tsFingerprintSpan{d.start, d.end}]++
	}
	return f
}

func readTokenSyntax(p *tsengine.Parser, tree *tsengine.Tree, src []byte, query string, errCount func() (int, bool)) *tsFingerprintFile {
	if n, ok := errCount(); n != 0 || !ok {
		return nil
	}
	q, ok := p.Cached(query).(*tsengine.Query)
	if !ok {
		var err error
		if q, err = p.CompileQuery(query); err != nil {
			return nil
		}
		q.CaptureNodeTypes()
		p.SetCached(query, q)
	}
	matches, err := q.Run(tree)
	if err != nil {
		return nil
	}
	f := &tsFingerprintFile{src: src}
	f.collectSyntax(matches)
	if len(f.nodes) == 0 {
		return nil
	}
	return f
}

// declaration is the node of a definition's span, through the statements that
// only wrap it.
func (f *tokenFile) declaration(span tsFingerprintSpan) *tsFingerprintSyntax {
	at := slices.DeleteFunc(slices.Clone(f.nodes[span]), func(n *tsFingerprintSyntax) bool { return n.kind == "program" })
	if len(at) == 0 {
		return nil
	}
	depth := func(n *tsFingerprintSyntax) (d int) {
		for ; n.parent != nil; n = n.parent {
			d++
		}
		return d
	}
	slices.SortStableFunc(at, func(a, b *tsFingerprintSyntax) int { return depth(a) - depth(b) })
	n := at[0]
	for _, c := range at {
		if c.name != nil || c.body != nil {
			n = c
			break
		}
	}
	for {
		switch {
		case n.kind == "export_statement" && n.declaration != nil:
			n = n.declaration
		case n.kind == "lexical_declaration" || n.kind == "variable_declaration":
			i := slices.IndexFunc(n.children, func(c *tsFingerprintSyntax) bool { return c.kind == "variable_declarator" })
			if i < 0 {
				return n
			}
			n = n.children[i]
		default:
			return n
		}
	}
}

func tokenBody(n *tsFingerprintSyntax) *tsFingerprintSyntax {
	if n.body != nil {
		return n.body
	}
	v := n.value
	if v != nil && v.body != nil {
		switch v.kind {
		case "arrow_function", "function_expression", "generator_function":
			return v.body
		}
	}
	return v
}

// walk appends the tokens under n, leaving out the subtree skip. It reports
// false when a byte of n is in no leaf and no comment.
func (f *tokenFile) walk(out *[]goToken, n, skip *tsFingerprintSyntax) bool {
	switch {
	case n == skip:
		return true
	case f.dialect.comments[n.kind]:
		return true
	case f.dialect.atoms[n.kind] || len(n.children) == 0:
		if n.start == n.end {
			return true
		}
		if last := len(*out) - 1; last >= 0 && (f.dialect.restricted[(*out)[last].text] && f.brokenBefore(n.start) ||
			f.dialect.prefixed[n.text(f.src)] && f.brokenBefore(n.start)) {
			*out = append(*out, goToken{kind: "line-break"})
		}
		if f.dialect.lines {
			f.mark(out, n)
		}
		*out = append(*out, goToken{kind: n.kind, text: n.text(f.src)})
		return true
	}
	at := n.start
	gap := func(to uint32) bool {
		if to <= at {
			return true
		}
		from := at
		for _, b := range f.blanked {
			start, end := uint32(b[0]), uint32(b[1])
			if start < from || end > to {
				continue
			}
			if strings.TrimFunc(string(f.src[from:start]), isTokenSpace) != "" {
				return false
			}
			*out = append(*out, goToken{kind: "blanked", text: strings.Join(strings.Fields(string(f.src[start:end])), " ")})
			from = end
		}
		text := string(f.src[from:to])
		if !f.between(out, text) {
			return false
		}
		if f.dialect.spaced[n.kind] {
			*out = append(*out, goToken{kind: "space", text: text})
		}
		return true
	}
	for _, c := range n.children {
		if !gap(c.start) || !f.walk(out, c, skip) {
			return false
		}
		at = max(at, c.end)
	}
	if !gap(n.end) {
		return false
	}
	if f.dialect.ends != nil && f.dialect.ends(n) {
		if last := len(*out) - 1; last >= 0 && (*out)[last].text != ";" {
			*out = append(*out, goToken{kind: "statement-end"})
		}
	}
	return true
}

func (f *tokenFile) brokenBefore(at uint32) bool {
	for at > 0 {
		r, size := utf8.DecodeLastRune(f.src[:at])
		if r == '\n' {
			return true
		}
		if !isTokenSpace(r) {
			return false
		}
		at -= uint32(size)
	}
	return false
}

func isTokenSpace(r rune) bool { return r == '\ufeff' || r != '\u0085' && unicode.IsSpace(r) }

// context is what surrounds n: each owner's name, the export and
// declare wrappers, the declaring keyword and the decorators written before n.
func (f *tokenFile) context(n *tsFingerprintSyntax) ([]goToken, bool) {
	out := []goToken{{kind: "token-context-v1"}}
	var chain []*tsFingerprintSyntax
	for p := n; p != nil; p = p.parent {
		chain = append(chain, p)
	}
	for i := len(chain) - 1; i >= 0; i-- {
		p := chain[i]
		if p != n {
			switch {
			case p.kind == "export_statement":
				for _, c := range p.children {
					if c == p.declaration || c == p.value {
						break
					}
					if !f.walk(&out, c, chain[i-1]) {
						return nil, false
					}
				}
			case p.kind == "ambient_declaration":
				out = append(out, goToken{kind: "declare"})
			case p.kind == "lexical_declaration" || p.kind == "variable_declaration":
				if len(p.children) != 0 {
					out = append(out, goToken{kind: "binding", text: p.children[0].text(f.src)})
				}
			case p.name != nil:
				out = append(out, goToken{kind: "owner", text: p.name.text(f.src)})
			}
		}
		if i > 0 && p.kind == "class_body" {
			at := slices.Index(p.children, chain[i-1])
			for j := at - 1; j >= 0 && (p.children[j].kind == "decorator" || p.children[j].kind == "comment"); j-- {
				if !f.walk(&out, p.children[j], nil) {
					return nil, false
				}
			}
		}
	}
	return out, true
}

func (f *tokenFile) fingerprint(def *tsDef) NodeFingerprint {
	unknown := NodeFingerprint{Withheld: WithheldNoExactNode}
	if f == nil {
		return unknown
	}
	if f.dialect.fingerprint != nil {
		return f.dialect.fingerprint(f, def)
	}
	span := tsFingerprintSpan{def.start, def.end}
	if f.shared[span] > 1 {
		return NodeFingerprint{Withheld: WithheldSharedSpec}
	}
	n := f.declaration(span)
	if n == nil {
		return unknown
	}
	// A name in a pattern is not its own declaration: its value is elsewhere.
	for p := n; p != nil && p.kind != "statement_block" && p.kind != "program"; p = p.parent {
		if p.kind == "variable_declarator" && p.name != nil && (p.name.kind == "object_pattern" || p.name.kind == "array_pattern") {
			return NodeFingerprint{Withheld: WithheldSharedSpec}
		}
	}
	// A blanked part right after the declaration may be its end.
	for _, b := range f.blanked {
		if start := uint32(b[0]); start >= n.end && strings.TrimFunc(string(f.src[n.end:start]), isTokenSpace) == "" {
			return unknown
		}
	}
	body := tokenBody(n)
	var signature, inner []goToken
	if !f.walk(&signature, n, body) || body != nil && !f.walk(&inner, body, nil) {
		return unknown
	}
	context, ok := f.context(n)
	rng, ranged := f.ranges.Range(int(n.start), int(n.end))
	if !ok || !ranged || len(signature) == 0 {
		return unknown
	}
	fp := NodeFingerprint{Signature: encodeTokens(signature), Context: encodeTokens(context), Node: &rng}
	if len(inner) != 0 {
		fp.Body = encodeTokens(inner)
	}
	return fp
}
