package extractor

// rustfingerprint.go — LX-54's exact core for Rust. The pinned grammar gives a
// symbol's node; the values hash rustc-style tokens scanned from the authored
// bytes, so equality does not depend on how the grammar splits an expression.

import (
	"bytes"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/core"
)

type rustToken struct {
	kind, text string // kind: ident, lit, lifetime, punct, doc, inner-doc
	start, end int
}

type rustFile struct {
	ranges core.SourceIndex
	tokens []rustToken
	parent []int        // the enclosing opener's index, -1 at file level
	match  []int        // an opener's closer and a closer's opener
	seg    []int        // the first token of the statement or header holding this one
	drop   map[int]bool // trailing commas that are layout
	inner  map[int][]goToken
}

// Longest spellings first, as rustc glues them.
var rustPunct = []string{
	"<<=", ">>=", "...", "..=", "==", "!=", "<=", ">=", "&&", "||", "->", "=>", "::",
	"..", "<<", ">>", "+=", "-=", "*=", "/=", "%=", "^=", "&=", "|=", "<-",
}

func rustIdentStart(r rune) bool { return r == '_' || unicode.IsLetter(r) }

func rustIdentRune(r rune) bool {
	return rustIdentStart(r) || unicode.In(r, unicode.Nd, unicode.Mn, unicode.Mc, unicode.Pc)
}

// rustIdentEnd is the end of the identifier characters at i.
func rustIdentEnd(src []byte, i int) int {
	for i < len(src) {
		r, n := utf8.DecodeRune(src[i:])
		if !rustIdentRune(r) {
			break
		}
		i += n
	}
	return i
}

// rustQuoted is the end of an escaped literal whose opening quote is at i.
func rustQuoted(src []byte, i int) (int, bool) {
	quote := src[i]
	for j := i + 1; j < len(src); j++ {
		switch src[j] {
		case '\\':
			j++
		case quote:
			return j + 1, true
		}
	}
	return 0, false
}

// rustRawQuoted is the end of a raw string whose hashes or quote start at i.
func rustRawQuoted(src []byte, i int) (int, bool) {
	hashes := 0
	for i+hashes < len(src) && src[i+hashes] == '#' {
		hashes++
	}
	if i+hashes >= len(src) || src[i+hashes] != '"' {
		return 0, false
	}
	closer := append([]byte{'"'}, bytes.Repeat([]byte{'#'}, hashes)...)
	body := i + hashes + 1
	at := bytes.Index(src[body:], closer)
	if at < 0 {
		return 0, false
	}
	return body + at + len(closer), true
}

func rustBlockComment(src []byte, i int) (int, bool) {
	depth := 0
	for j := i; j+1 < len(src); j++ {
		switch {
		case src[j] == '/' && src[j+1] == '*':
			depth++
			j++
		case src[j] == '*' && src[j+1] == '/':
			depth--
			j++
			if depth == 0 {
				return j + 1, true
			}
		}
	}
	return 0, false
}

func rustNumber(src []byte, i int) int {
	j := rustIdentEnd(src, i)
	hex := j > i+1 && src[i] == '0' && (src[i+1] == 'x' || src[i+1] == 'X')
	exponent := func() {
		if !hex && j < len(src) && (src[j] == '+' || src[j] == '-') && (src[j-1] == 'e' || src[j-1] == 'E') {
			j = rustIdentEnd(src, j+1)
		}
	}
	exponent()
	if j < len(src) && src[j] == '.' {
		switch {
		case j+1 < len(src) && src[j+1] >= '0' && src[j+1] <= '9':
			j = rustIdentEnd(src, j+1)
			exponent()
		case j+1 >= len(src):
			j++
		default:
			if r, _ := utf8.DecodeRune(src[j+1:]); r != '.' && !rustIdentStart(r) {
				j++
			}
		}
	}
	return j
}

// rustOpensAttribute says whether "[" is next after whitespace and comments,
// which makes a leading "#!" an inner attribute and not a shebang.
func rustOpensAttribute(src []byte) bool {
	for {
		src = bytes.TrimLeft(src, " \t\r\n")
		switch {
		case bytes.HasPrefix(src, []byte("//")):
			_, src, _ = bytes.Cut(src, []byte("\n"))
		case bytes.HasPrefix(src, []byte("/*")):
			end, ok := rustBlockComment(src, 0)
			if !ok {
				return false
			}
			src = src[end:]
		default:
			return bytes.HasPrefix(src, []byte("["))
		}
	}
}

// scanRust splits src into tokens, dropping whitespace and plain comments.
// ok is false for anything it cannot place.
func scanRust(src []byte) (out []rustToken, ok bool) {
	i := 0
	if bytes.HasPrefix(src, []byte("#!")) && !rustOpensAttribute(src[2:]) {
		if i = bytes.IndexByte(src, '\n'); i < 0 {
			return nil, true
		}
	}
	for i < len(src) {
		r, n := utf8.DecodeRune(src[i:])
		rest := src[i:]
		kind, end, good := "punct", i+n, true
		switch {
		case strings.ContainsRune(" \t\n\v\f\r\u0085\u200e\u200f\u2028\u2029", r):
			i += n
			continue
		case bytes.HasPrefix(rest, []byte("//")):
			if end = bytes.IndexByte(rest, '\n'); end < 0 {
				end = len(rest)
			}
			end += i
			text := strings.TrimSuffix(string(src[i:end]), "\r")
			switch {
			case strings.HasPrefix(text, "//!"):
				out = append(out, rustToken{"inner-doc", text, i, end})
			case strings.HasPrefix(text, "///") && !strings.HasPrefix(text, "////"):
				out = append(out, rustToken{"doc", text, i, end})
			}
			i = end
			continue
		case bytes.HasPrefix(rest, []byte("/*")):
			if end, good = rustBlockComment(src, i); !good {
				return nil, false
			}
			text := string(src[i:end])
			switch {
			case strings.HasPrefix(text, "/*!"):
				out = append(out, rustToken{"inner-doc", text, i, end})
			case strings.HasPrefix(text, "/**") && !strings.HasPrefix(text, "/***") && len(text) > 4:
				out = append(out, rustToken{"doc", text, i, end})
			}
			i = end
			continue
		case r == '"':
			kind = "lit"
			end, good = rustQuoted(src, i)
		case r == '\'':
			kind = "lit"
			next, size := utf8.DecodeRune(src[i+1:])
			switch {
			case next == '\\' || (i+1+size < len(src) && src[i+1+size] == '\''):
				end, good = rustQuoted(src, i)
			case rustIdentRune(next):
				kind, end = "lifetime", rustIdentEnd(src, i+1)
				if string(src[i+1:end]) == "r" && end < len(src) && src[end] == '#' {
					end = rustIdentEnd(src, end+1)
				}
			default:
				good = false
			}
		case r >= '0' && r <= '9':
			kind, end = "lit", rustNumber(src, i)
		case rustIdentStart(r):
			kind, end = "ident", rustIdentEnd(src, i)
			word := string(src[i:end])
			var next byte
			if end < len(src) {
				next = src[end]
			}
			switch {
			case (word == "b" || word == "c") && next == '"', word == "b" && next == '\'':
				kind = "lit"
				end, good = rustQuoted(src, end)
			case (word == "r" || word == "br" || word == "cr") && (next == '"' || next == '#'):
				if to, raw := rustRawQuoted(src, end); raw {
					kind, end = "lit", to
				} else if word == "r" && next == '#' {
					end = rustIdentEnd(src, end+1)
				} else {
					good = false
				}
			}
		case strings.ContainsRune("()[]{}", r):
		case strings.ContainsRune("~!@#$%^&*-=+|;:,<.>/?", r):
			for _, p := range rustPunct {
				if bytes.HasPrefix(rest, []byte(p)) {
					end = i + len(p)
					break
				}
			}
		default:
			return nil, false
		}
		if !good {
			return nil, false
		}
		if kind == "lit" {
			end = rustIdentEnd(src, end) // a literal suffix
		}
		out = append(out, rustToken{kind, string(src[i:end]), i, end})
		i = end
	}
	return out, true
}

func (f *rustFile) is(i int, text string) bool {
	return i >= 0 && i < len(f.tokens) && f.tokens[i].kind == "punct" && f.tokens[i].text == text
}

func (f *rustFile) opener(i int) bool { return f.is(i, "{") || f.is(i, "(") || f.is(i, "[") }

// angles is how a token moves the generic depth.
func (f *rustFile) angles(i int) int {
	if f.tokens[i].kind != "punct" {
		return 0
	}
	switch f.tokens[i].text {
	case "<":
		return 1
	case "<<":
		return 2
	case ">":
		return -1
	case ">>":
		return -2
	}
	return 0
}

var rustKeywords = strings.Fields("as async await break const continue dyn else enum extern fn for if impl in let loop match mod move mut pub ref return static struct trait type unsafe use where while yield")

var rustItemStarts = strings.Fields("async const enum extern fn impl let macro_rules mod pub static struct trait type union unsafe use")

// rustStartsItem says whether the token at i can only begin something new.
func rustStartsItem(tokens []rustToken, i int) bool {
	if i >= len(tokens) {
		return true
	}
	switch t := tokens[i]; t.kind {
	case "doc", "inner-doc":
		return true
	case "ident":
		return slices.Contains(rustItemStarts, t.text)
	default:
		return t.text == "#"
	}
}

// macroGroup says whether a macro or an attribute reads the group at i, which
// makes every token in it visible as written.
func (f *rustFile) macroGroup(i int) bool {
	word := func(j int) bool { return j >= 0 && f.tokens[j].kind == "ident" }
	switch {
	case f.is(i-1, "!") && (word(i-2) || f.is(i-2, "#")):
		return true
	case word(i-1) && f.is(i-2, "!") && word(i-3): // macro_rules! name { }
		return true
	}
	return f.is(i-1, "#")
}

// oneTupleSafe says whether a trailing comma before the ")" of the group at
// open cannot be a one-element tuple: a call, or a function's parameters.
func (f *rustFile) oneTupleSafe(open int) bool {
	p := open - 1
	if p >= 0 && f.tokens[p].kind == "ident" && !slices.Contains(rustKeywords, f.tokens[p].text) {
		return true
	}
	// "fn name<...>(": walk the generics back to the name.
	depth := 0
	for ; p >= f.seg[open]; p-- {
		depth -= f.angles(p)
		if depth <= 0 {
			break
		}
	}
	return depth == 0 && f.angles(max(p, 0)) > 0 && p >= 2 &&
		f.tokens[p-1].kind == "ident" && f.tokens[p-2].kind == "ident" && f.tokens[p-2].text == "fn"
}

// readRustFingerprints indexes one file, or returns nil when its tokens or
// delimiters cannot be placed, or the grammar reported a syntax error.
func readRustFingerprints(src []byte, errCount func() (int, bool)) *rustFile {
	if n, ok := errCount(); n != 0 || !ok || !utf8.Valid(src) {
		return nil
	}
	tokens, ok := scanRust(bytes.TrimPrefix(src, []byte("\ufeff")))
	if !ok || bytes.HasPrefix(src, []byte("\ufeff")) {
		return nil
	}
	f := &rustFile{
		ranges: core.NewSourceIndex(src), tokens: tokens, parent: make([]int, len(tokens)),
		match: make([]int, len(tokens)), seg: make([]int, len(tokens)),
		drop: map[int]bool{}, inner: map[int][]goToken{},
	}
	type level struct{ open, seg, angle int }
	stack := []level{{open: -1}}
	for i := range tokens {
		f.match[i] = -1
		top := &stack[len(stack)-1]
		switch {
		case f.is(i, "}") || f.is(i, ")") || f.is(i, "]"):
			open := top.open
			if open < 0 || "([{"[strings.Index(")]}", tokens[i].text)] != tokens[open].text[0] {
				return nil
			}
			f.match[i], f.match[open] = open, i
			stack = stack[:len(stack)-1]
			top = &stack[len(stack)-1]
			f.parent[i], f.seg[i] = top.open, top.seg
			// A closed block ends a header only where an item can start
			// next: "m!{u8} {", "} else {" and "}.map(" go on.
			if f.is(i, "}") && top.angle == 0 && rustStartsItem(tokens, i+1) {
				top.seg = i + 1
			}
			continue
		}
		f.parent[i], f.seg[i] = top.open, top.seg
		switch {
		case f.opener(i):
			stack = append(stack, level{open: i, seg: i + 1})
		case f.is(i, ";"):
			top.seg, top.angle = i+1, 0
		default:
			top.angle = max(0, top.angle+f.angles(i))
		}
	}
	if len(stack) != 1 {
		return nil
	}
	macro := make([]bool, len(tokens))
	for i := range tokens {
		if f.opener(i) {
			p := f.parent[i]
			macro[i] = (p >= 0 && macro[p]) || f.macroGroup(i)
		}
		if tokens[i].kind == "inner-doc" {
			f.inner[f.parent[i]] = append(f.inner[f.parent[i]], f.stream(i, i+1)...)
		}
		if f.is(i, "#") && f.is(i+1, "!") && f.is(i+2, "[") && f.match[i+2] > 0 {
			f.inner[f.parent[i]] = append(f.inner[f.parent[i]], f.stream(i, f.match[i+2]+1)...)
		}
	}
	for i := range tokens {
		p := f.parent[i]
		if !f.is(i, ",") || i+1 >= len(tokens) || (p >= 0 && macro[p]) {
			continue
		}
		switch {
		case f.is(i+1, "}"), f.is(i+1, "]"), f.is(i+1, ">"), f.is(i+1, ">>"):
			f.drop[i] = true
		case f.is(i+1, ")") && f.oneTupleSafe(f.match[i+1]):
			f.drop[i] = true
		}
	}
	return f
}

// stream is the hashed form of tokens [a, b).
func (f *rustFile) stream(a, b int) []goToken {
	var out []goToken
	for i := a; i < b; i++ {
		if !f.drop[i] {
			out = append(out, goToken{kind: f.tokens[i].kind, text: f.tokens[i].text})
		}
	}
	return out
}

// header is the authored lead of the node starting at i: its attributes and
// doc comments, or an enclosing block's whole header.
func (f *rustFile) header(i int) []goToken {
	var out []goToken
	for j := f.seg[i]; j < i; j++ {
		switch {
		case f.tokens[j].kind == "inner-doc":
		case f.is(j, "#") && f.is(j+1, "!") && f.is(j+2, "["):
			j = f.match[j+2]
		default:
			out = append(out, f.stream(j, j+1)...)
		}
	}
	return out
}

// split finds where the body starts and ends in the node's tokens [a, b).
// An empty body is one the declaration does not have.
func (f *rustFile) split(def *tsDef, a, b int) (sigEnd, bodyStart, bodyEnd int, known bool) {
	first := func(want ...string) int {
		angle := 0
		for i := a; i < b; i++ {
			if angle == 0 && f.tokens[i].kind == "punct" && slices.Contains(want, f.tokens[i].text) {
				return i
			}
			if f.opener(i) {
				i = f.match[i]
				continue
			}
			angle = max(0, angle+f.angles(i))
		}
		return -1
	}
	at := -1
	switch def.kind {
	case "RustFn":
		if def.hasBody {
			i := sort.Search(len(f.tokens), func(i int) bool { return f.tokens[i].start >= int(def.bodyStart) })
			if f.is(i, "{") {
				at = i
			}
		}
	case "RustConst", "RustStatic", "RustAssocConst", "RustTypeAlias", "RustAssocType":
		if eq := first("="); eq >= 0 {
			end := b
			if f.is(b-1, ";") {
				end--
			}
			return eq, eq + 1, end, true
		}
	case "RustStruct":
		if at = first("{"); at < 0 {
			at = first("(")
		}
	case "RustEnum", "RustUnion", "RustTrait", "RustImpl", "RustMod":
		at = first("{")
	case "RustMacro":
		at = first("{", "(", "[")
	default:
		return 0, 0, 0, false
	}
	if at < 0 {
		return b, b, b, true
	}
	return at, at, b, true
}

func (f *rustFile) fingerprint(def *tsDef) NodeFingerprint {
	unknown := NodeFingerprint{Withheld: WithheldNoExactNode}
	if def.kind == "RustField" || def.kind == "RustVariant" {
		return NodeFingerprint{Withheld: WithheldField}
	}
	if f == nil {
		return unknown
	}
	a := sort.Search(len(f.tokens), func(i int) bool { return f.tokens[i].start >= int(def.start) })
	b := sort.Search(len(f.tokens), func(i int) bool { return f.tokens[i].start >= int(def.end) })
	if a >= b || f.tokens[a].start != int(def.start) || f.tokens[b-1].end > int(def.end) {
		return unknown
	}
	sigEnd, bodyStart, bodyEnd, known := f.split(def, a, b)
	rng, ok := f.ranges.Range(int(def.start), int(def.end))
	if !known || !ok || sigEnd <= a {
		return unknown
	}
	context := []goToken{{kind: "rust-context-v1"}}
	context = append(context, f.inner[-1]...)
	var owners []int
	for p := f.parent[a]; p >= 0; p = f.parent[p] {
		owners = append(owners, p)
	}
	for _, p := range slices.Backward(owners) {
		context = append(context, f.header(p)...)
		context = append(context, goToken{kind: "block"})
		context = append(context, f.inner[p]...)
	}
	context = append(context, f.header(a)...)
	fp := NodeFingerprint{Signature: encodeTokens(f.stream(a, sigEnd)), Context: encodeTokens(context), Node: &rng}
	if body := f.stream(bodyStart, bodyEnd); len(body) > 0 {
		fp.Body, fp.BodyTokenCount = encodeTokens(body), len(body)
	}
	return fp
}
