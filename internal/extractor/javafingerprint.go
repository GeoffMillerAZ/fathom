package extractor

import (
	"bytes"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// Java fingerprints: the pinned grammar gives the declaration boundaries and
// scanJavaTokens gives the token stream, by javac's lexical rules (JLS 3).
// Equal values mean equal javac token streams over the span. Every doubt
// withholds: a parse error, a byte the scanner does not admit, or a Unicode
// escape that would change what javac lexes.
const javaFingerprintQuery = `
(class_declaration name: (identifier) @name body: (_) @body) @type
(interface_declaration name: (identifier) @name body: (_) @body) @type
(enum_declaration name: (identifier) @name body: (_) @body) @type
(record_declaration name: (identifier) @name body: (_) @body) @type
(annotation_type_declaration name: (identifier) @name body: (_) @body) @type
(method_declaration name: (identifier) @name) @method
(method_declaration body: (block) @body) @method
(constructor_declaration name: (identifier) @name body: (_) @body) @method
(compact_constructor_declaration name: (identifier) @name body: (_) @body) @compact
(field_declaration declarator: (variable_declarator) @declarator) @field
(constant_declaration declarator: (variable_declarator) @declarator) @field
(annotation_type_element_declaration name: (identifier) @name) @method
(annotation_type_element_declaration value: (_) @body) @method
(object_creation_expression (class_body) @body) @anonymous
(enum_constant body: (class_body) @body) @anonymous
(static_initializer (block) @body) @initializer
(class_body (block) @body) @initializer
(enum_body_declarations (block) @body) @initializer
`

type javaToken struct {
	start, end int
	// doc is the text, as written, of each doc comment before the token that
	// may deprecate a declaration: it says "@deprecated" or holds a Unicode
	// escape that could spell it. javac reads the tag into the declaration,
	// so the comment is context. The whole text is kept: which comments javac
	// honours depends on the line the tag stands on and on the JDK.
	doc string
}

type javaRegion struct {
	start, end  int
	nameEnd     int
	bodyStart   int
	bodyEnd     int
	kind        string
	declarators [][2]int
	outer       *javaRegion // the nearest scope around this one
	chain       string      // digest of this header and every one around it
}

type javaFacts struct {
	src     []byte
	ranges  core.SourceIndex
	tokens  []javaToken
	regions map[int]*javaRegion // field, method and type declarations by start
	scopes  []*javaRegion       // every region a declaration can sit inside
	// Adjacent members usually have the same enclosing headers. Keep just
	// one result per parse, and only when no comment can change a context.
	noDocs                 bool
	lastOuter, lastContext string
}

func readJavaFacts(p *tsengine.Parser, tree *tsengine.Tree, src []byte, errCount func() (int, bool)) *javaFacts {
	if n, ok := errCount(); n != 0 || !ok {
		return nil
	}
	tokens, ok := scanJavaTokens(src)
	if !ok {
		return nil
	}
	q, ok := p.Cached("java-fingerprints").(*tsengine.Query)
	if !ok {
		var err error
		q, err = p.CompileQuery(javaFingerprintQuery)
		if err != nil {
			return nil
		}
		p.SetCached("java-fingerprints", q)
	}
	matches, err := q.Run(tree)
	if err != nil {
		return nil
	}
	f := &javaFacts{src: src, ranges: core.NewSourceIndex(src), tokens: tokens, regions: map[int]*javaRegion{}}
	f.noDocs = !slices.ContainsFunc(tokens, func(t javaToken) bool { return t.doc != "" })
	byKey := map[string]*javaRegion{}
	for _, m := range matches {
		var owner, name, body, declarator tsengine.Node
		var kind string
		for _, c := range m.Captures {
			switch c.Name {
			case "name":
				name = c.Node
			case "body":
				body = c.Node
			case "declarator":
				declarator = c.Node
			default:
				owner, kind = c.Node, c.Name
			}
		}
		if kind == "initializer" && owner.StartByte == body.StartByte {
			kind = "instance-initializer"
		}
		key := kind + ":" + strconv.Itoa(int(owner.StartByte)) + ":" + strconv.Itoa(int(owner.EndByte))
		r := byKey[key]
		if r == nil {
			r = &javaRegion{start: int(owner.StartByte), end: int(owner.EndByte), kind: kind}
			byKey[key] = r
			switch kind {
			case "type", "method", "field":
				f.regions[r.start] = r
			}
			f.scopes = append(f.scopes, r)
		}
		if name.EndByte != 0 {
			r.nameEnd = int(name.EndByte)
		}
		if body.EndByte != 0 {
			r.bodyStart, r.bodyEnd = int(body.StartByte), int(body.EndByte)
		}
		if declarator.EndByte != 0 {
			r.declarators = append(r.declarators, [2]int{int(declarator.StartByte), int(declarator.EndByte)})
		}
	}
	slices.SortFunc(f.scopes, func(a, b *javaRegion) int {
		if a.start != b.start {
			return a.start - b.start
		}
		return b.end - a.end
	})
	var open *javaRegion
	for _, s := range f.scopes {
		for open != nil && open.end < s.end {
			open = open.outer
		}
		s.outer, open = open, s
	}
	return f
}

func (f *javaFacts) inRegion(start, end int) []javaToken {
	a := sort.Search(len(f.tokens), func(i int) bool { return f.tokens[i].start >= start })
	b := sort.Search(len(f.tokens), func(i int) bool { return f.tokens[i].start >= end })
	if a > b {
		return nil
	}
	return f.tokens[a:b]
}

func (f *javaFacts) tokensIn(start, end int) []goToken {
	var out []goToken
	for _, t := range f.inRegion(start, end) {
		out = append(out, goToken{kind: "token", text: string(f.src[t.start:t.end])})
	}
	return out
}

func (f *javaFacts) fingerprint(def *tsDef) NodeFingerprint {
	none := NodeFingerprint{Withheld: WithheldNoExactNode}
	if f == nil {
		return none
	}
	r, ok := f.regions[int(def.start)]
	if !ok || r.end != int(def.end) {
		return none
	}
	sigEnd, bodyStart, bodyEnd := r.end, 0, 0
	switch def.kind {
	case "JavaClass", "JavaInterface", "JavaEnum", "JavaRecord", "JavaAnnotation":
		if r.kind != "type" || r.bodyEnd == 0 {
			return none
		}
		sigEnd, bodyStart, bodyEnd = r.bodyStart, r.bodyStart, r.bodyEnd
	case "JavaMethod":
		if r.kind != "method" {
			return none
		}
		if r.bodyEnd != 0 {
			sigEnd, bodyStart, bodyEnd = r.bodyStart, r.bodyStart, r.bodyEnd
		}
	case "JavaField":
		if r.kind != "field" {
			return none
		}
		if len(r.declarators) != 1 {
			return NodeFingerprint{Withheld: WithheldSharedSpec}
		}
		// The initializer is the body; "=" cannot occur in a declarator id.
		// An "=" inside parentheses is an annotation's, on an array dimension.
		depth := 0
	split:
		for _, t := range f.inRegion(r.declarators[0][0], r.declarators[0][1]) {
			switch string(f.src[t.start:t.end]) {
			case "(":
				depth++
			case ")":
				depth--
			case "=":
				if depth == 0 {
					sigEnd, bodyStart, bodyEnd = t.start, t.end, r.declarators[0][1]
					break split
				}
			}
		}
	default:
		return none
	}
	rng, ok := f.ranges.Range(r.start, r.end)
	sig := f.tokensIn(r.start, sigEnd)
	if !ok || len(sig) == 0 {
		return none
	}
	fp := NodeFingerprint{Signature: encodeTokens(sig), Node: &rng}
	if body := f.tokensIn(bodyStart, bodyEnd); len(body) != 0 {
		fp.Body = encodeTokens(body)
	}
	fp.Context = f.context(r, sigEnd)
	return fp
}

// context is the chain of declarations around r, outermost first: a type or
// method by its header up to the body, a field or an anonymous body by its
// head, an initializer block by its kind. Each doc comment that may deprecate
// r or one of them is in it.
func (f *javaFacts) context(r *javaRegion, sigEnd int) string {
	outer := f.chain(r.outer, r.start)
	if f.noDocs && f.lastContext != "" && outer == f.lastOuter {
		return f.lastContext
	}
	out := []goToken{{kind: "java-context-v2"}}
	if !f.noDocs {
		out = f.docs(out, r.start, sigEnd)
	}
	digest := encodeTokens(append(out, goToken{kind: "outer", text: outer}))
	if f.noDocs {
		f.lastOuter, f.lastContext = outer, digest
	}
	return digest
}

func (f *javaFacts) docs(out []goToken, start, end int) []goToken {
	for _, t := range f.inRegion(start, end) {
		if t.doc != "" {
			out = append(out, goToken{kind: "doc", text: t.doc})
		}
	}
	return out
}

// chain digests the headers of s and the scopes around it, as seen from a
// declaration at offset at inside s. Each scope is digested once, so the file
// is read in linear time.
func (f *javaFacts) chain(s *javaRegion, at int) string {
	if s == nil {
		return ""
	}
	head := s.bodyStart
	switch s.kind {
	case "field":
		head = s.declarators[0][0]
	case "initializer":
	case "instance-initializer":
		head = s.start
	default:
		if head == 0 { // no body
			head = s.end
		}
	}
	// Only what stands inside the body or an initializer is in these two.
	if (s.kind == "anonymous" || s.kind == "field") && at < head {
		return f.chain(s.outer, at)
	}
	if s.chain == "" {
		out := []goToken{{kind: "outer", text: f.chain(s.outer, s.start)}, {kind: s.kind}}
		out = append(out, f.tokensIn(s.start, head)...)
		s.chain = encodeTokens(f.docs(out, s.start, head))
	}
	return s.chain
}

// javaOperators are the separators and operators, longest first (JLS 3.11,
// 3.12). javac lexes ">>" as one token and splits it in its parser; the value
// keeps the scanner's token.
var javaOperators = []string{
	">>>=", "<<=", ">>=", ">>>", "...", "->", "::", "++", "--", "&&", "||", "==", "!=", "<=", ">=",
	"+=", "-=", "*=", "/=", "&=", "|=", "^=", "%=", "<<", ">>",
	"(", ")", "{", "}", "[", "]", ";", ",", ".", "@", "=", ">", "<", "!", "~", "?", ":",
	"+", "-", "*", "/", "&", "|", "^", "%",
}

func javaIdentifierRune(r rune, first bool) bool {
	if r == '_' || r == '$' || unicode.IsLetter(r) || unicode.In(r, unicode.Nl, unicode.Sc, unicode.Pc) {
		return true
	}
	return !first && unicode.In(r, unicode.Nd, unicode.Mn, unicode.Mc)
}

// javaEscape reads a Unicode escape at src[i] (JLS 3.3): its value and length,
// or length 0 when src[i] does not start one.
func javaEscape(src []byte, i int) (rune, int) {
	if src[i] != '\\' || i+1 >= len(src) || src[i+1] != 'u' {
		return 0, 0
	}
	j := i + 1
	for j < len(src) && src[j] == 'u' {
		j++
	}
	if j+4 > len(src) {
		return 0, 0
	}
	v, err := strconv.ParseUint(string(src[j:j+4]), 16, 32)
	if err != nil {
		return 0, 0
	}
	return rune(v), j + 4 - i
}

// javaPlain reports that no Unicode escape in span spells one of bad, the
// characters that would end or reshape the literal or comment around it.
func javaPlain(span []byte, bad string) bool {
	for i := 0; i < len(span); i++ {
		if span[i] != '\\' {
			continue
		}
		if v, n := javaEscape(span, i); n != 0 {
			if strings.ContainsRune(bad, v) {
				return false
			}
			i += n - 1
			continue
		}
		i++ // a backslash pair: the second starts no escape
	}
	return true
}

// javaQuoted returns the end of the literal opened at i by quote, or -1.
func javaQuoted(src []byte, i int, quote string) int {
	for j := i + len(quote); j < len(src); j++ {
		switch {
		case src[j] == '\\':
			j++
		case len(quote) == 1 && (src[j] == '\n' || src[j] == '\r'):
			return -1
		case bytes.HasPrefix(src[j:], []byte(quote)):
			return j + len(quote)
		}
	}
	return -1
}

// javaNumber returns the end of the numeric literal at i (JLS 3.10): a sign
// belongs to it only after an exponent mark, which in a hex literal is p.
func javaNumber(src []byte, i int) int {
	exponent := byte('e')
	if src[i] == '0' && i+1 < len(src) && src[i+1]|0x20 == 'x' {
		exponent = 'p'
	}
	j := i
	for ; j < len(src); j++ {
		c := src[j]
		if c == '.' || c == '_' || (c >= '0' && c <= '9') || (c|0x20 >= 'a' && c|0x20 <= 'z') {
			continue
		}
		if (c == '+' || c == '-') && j > i && src[j-1]|0x20 == exponent {
			continue
		}
		break
	}
	return j
}

// scanJavaTokens reads src into javac's token boundaries; ok is false for
// anything it does not admit.
func scanJavaTokens(src []byte) ([]javaToken, bool) {
	if !utf8.Valid(src) || bytes.HasPrefix(src, []byte{0xef, 0xbb, 0xbf}) {
		return nil, false
	}
	var out []javaToken
	doc := ""
	// noteDoc keeps a doc comment that may carry a deprecation.
	noteDoc := func(comment []byte) {
		if bytes.Contains(comment, []byte("@deprecated")) || bytes.Contains(comment, []byte(`\u`)) {
			doc += string(comment)
		}
	}
	for i := 0; i < len(src); {
		c := src[i]
		end := i + 1
		switch {
		case c == ' ' || c == '\t' || c == '\f' || c == '\n':
			i++
			continue
		case c == '\r':
			// A bare CR ends a line for javac and not for the source index.
			if i+1 >= len(src) || src[i+1] != '\n' {
				return nil, false
			}
			i++
			continue
		case bytes.HasPrefix(src[i:], []byte("//")):
			if n := bytes.IndexAny(src[i:], "\r\n"); n >= 0 {
				end = i + n
			} else {
				end = len(src)
			}
			if !javaPlain(src[i:end], "\r\n") {
				return nil, false
			}
			if bytes.HasPrefix(src[i:], []byte("///")) { // JDK 23 doc comments
				noteDoc(src[i:end])
			}
			i = end
			continue
		case bytes.HasPrefix(src[i:], []byte("/*")):
			n := bytes.Index(src[i+2:], []byte("*/"))
			if n < 0 {
				return nil, false
			}
			end = i + 2 + n + 2
			// A backslash is not an escape in a comment, so pairs are not skipped.
			if !javaPlain(src[i:end], "*/\\") {
				return nil, false
			}
			if bytes.HasPrefix(src[i:], []byte("/**")) || bytes.HasPrefix(src[i:], []byte(`/*\u`)) {
				noteDoc(src[i:end])
			}
			i = end
			continue
		case c == '"' || c == '\'':
			quote := string(c)
			if bytes.HasPrefix(src[i:], []byte(`"""`)) {
				quote = `"""`
			}
			end = javaQuoted(src, i, quote)
			if end < 0 || !javaPlain(src[i:end], "\"'\\\r\n") {
				return nil, false
			}
		case (c >= '0' && c <= '9') || (c == '.' && i+1 < len(src) && src[i+1] >= '0' && src[i+1] <= '9'):
			end = javaNumber(src, i)
		default:
			r, size := utf8.DecodeRune(src[i:])
			if javaIdentifierRune(r, true) {
				end = i + size
				for end < len(src) {
					r, size = utf8.DecodeRune(src[end:])
					if !javaIdentifierRune(r, false) {
						break
					}
					end += size
				}
				break
			}
			end = 0
			for _, op := range javaOperators {
				if bytes.HasPrefix(src[i:], []byte(op)) {
					end = i + len(op)
					break
				}
			}
			if end == 0 {
				return nil, false
			}
		}
		out = append(out, javaToken{i, end, doc})
		doc = ""
		i = end
	}
	return out, true
}
