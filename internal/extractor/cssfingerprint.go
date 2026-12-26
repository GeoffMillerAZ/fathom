package extractor

import (
	"bytes"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// The grammar supplies the symbols and their offsets. The tokens are read here
// from the authored bytes: comments are dropped, a whitespace run is one space
// and only where CSS may read it, and a construct this reader cannot tokenise
// withholds the rules that hold it.
const (
	// WithheldUnreadCSS: the rule holds a construct the CSS token reader cannot
	// tokenise, or the grammar and the reader bound it differently.
	WithheldUnreadCSS = "unread-css-construct"
	// WithheldUnreadCSSFile: no rule of the file is read, because a comment,
	// string or block does not close.
	WithheldUnreadCSSFile = "unread-css-file"
	// withheldCSSReset is on the module symbol of a file with a Tailwind
	// namespace reset, which has no symbol, so delta says it is not compared.
	withheldCSSReset = "css-namespace-reset"
)

const cssMaxDepth = 64

type cssToken struct {
	kind, text string // "word", "string", "url", "punct", "bad"
	space      bool   // whitespace that CSS may read comes before it
	start, end int
}

type cssRule struct {
	end           int
	prelude, body []cssToken
	chain         [][]cssToken // the preludes around it, outermost first
}

type cssDecl struct {
	valueEnd, termEnd int
	value             []cssToken
	chain             [][]cssToken
	reset             bool // a namespace reset: `--name-*`
}

type cssFacts struct {
	ranges core.SourceIndex
	rules  map[int]cssRule
	decls  map[int]cssDecl
	toks   []cssToken
	held   [][2]int // the rules that hold a parse error, start and end
	reset  bool     // the file holds a Tailwind namespace reset
	ok     bool
}

func readCSSFacts(src []byte) *cssFacts {
	f := &cssFacts{ranges: core.NewSourceIndex(src), rules: map[int]cssRule{}, decls: map[int]cssDecl{}}
	if !utf8.Valid(src) || bytes.IndexByte(src, 0) >= 0 {
		return f
	}
	if f.toks, f.ok = scanCSSTokens(src); !f.ok {
		return f
	}
	next, ok := f.block(0, nil)
	f.ok = ok && next == len(f.toks)
	return f
}

// scanCSSTokens reads the whole file. It fails where a comment or a string does
// not close, as the text after it cannot be told apart.
func scanCSSTokens(src []byte) ([]cssToken, bool) {
	var out []cssToken
	space := false
	add := func(kind string, start, end int) {
		out = append(out, cssToken{kind, string(src[start:end]), space, start, end})
		space = false
	}
	if bytes.HasPrefix(src, []byte("\ufeff")) {
		src = append([]byte("   "), src[3:]...)
	}
	for i := 0; i < len(src); {
		switch c := src[i]; {
		case isCSSSpace(c):
			space = true
			i++
		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			end := bytes.Index(src[i+2:], []byte("*/"))
			if end < 0 {
				return nil, false
			}
			i += end + 4
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			add("bad", i, i+2)
			i += 2
		case c == '"' || c == '\'':
			end, ok := cssStringEnd(src, i)
			if !ok {
				return nil, false
			}
			add("string", i, end)
			i = end
		case strings.IndexByte("{};:,()[]>+~!=", c) >= 0:
			add("punct", i, i+1)
			i++
		default:
			start := i
			for i < len(src) && !isCSSSpace(src[i]) && strings.IndexByte("{};:,()[]>+~!=\"'", src[i]) < 0 &&
				(src[i] != '/' || i+1 >= len(src) || src[i+1] != '*' && src[i+1] != '/') {
				if src[i] != '\\' {
					i++
					continue
				}
				n := cssEscape(src[i:])
				if n == 0 {
					return nil, false
				}
				i += n
			}
			add("word", start, i)
			if i < len(src) && src[i] == '(' && strings.EqualFold(string(src[start:i]), "url") {
				arg := i + 1
				for arg < len(src) && isCSSSpace(src[arg]) {
					arg++
				}
				if arg < len(src) && src[arg] != '"' && src[arg] != '\'' {
					end, ok := cssURLEnd(src, arg)
					if !ok {
						return nil, false
					}
					value := bytes.TrimRight(src[arg:end], " \t\r\n\f")
					kind := "url"
					if bytes.ContainsAny(value, " \t\r\n\f\"'(") {
						kind = "bad"
					}
					add("punct", i, i+1)
					out = append(out, cssToken{kind, string(value), false, arg, end})
					add("punct", end, end+1)
					i = end + 1
				}
			}
		}
	}
	return out, true
}

func isCSSSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\f' }

// cssEscape is the length of the escape that opens src, 0 when it is none. The
// one blank after a hexadecimal escape belongs to it.
func cssEscape(src []byte) int {
	if len(src) < 2 || src[1] == '\n' || src[1] == '\r' || src[1] == '\f' {
		return 0
	}
	n := 1
	for n < len(src) && n <= 6 && strings.IndexByte("0123456789abcdefABCDEF", src[n]) >= 0 {
		n++
	}
	switch {
	case n == 1:
		return 2
	case n < len(src) && isCSSSpace(src[n]):
		return n + 1
	}
	return n
}

func cssStringEnd(src []byte, i int) (int, bool) {
	for j := i + 1; j < len(src); j++ {
		switch src[j] {
		case '\\':
			if j+2 < len(src) && src[j+1] == '\r' && src[j+2] == '\n' {
				j++
			}
			j++
		case '\n', '\r', '\f':
			return 0, false
		case src[i]:
			return j + 1, true
		}
	}
	return 0, false
}

func cssURLEnd(src []byte, i int) (int, bool) {
	for j := i; j < len(src); j++ {
		switch src[j] {
		case '\\':
			j++
		case ')':
			return j, true
		}
	}
	return 0, false
}

// block reads statements from token i to the "}" that closes the block, or to
// the end of the file, and returns where it stopped.
func (f *cssFacts) block(i int, chain [][]cssToken) (int, bool) {
	for i < len(f.toks) && !f.is(i, "}") {
		start, depth := i, 0
		custom := strings.HasPrefix(f.toks[i].text, "--") && f.is(i+1, ":")
		for ; i < len(f.toks); i++ {
			if f.is(i, "(") || f.is(i, "[") || custom && f.is(i, "{") {
				depth++
			} else if f.is(i, ")") || f.is(i, "]") || custom && depth > 0 && f.is(i, "}") {
				if depth--; depth < 0 {
					return 0, false
				}
			} else if depth == 0 && (f.is(i, ";") || f.is(i, "{") || f.is(i, "}")) {
				break
			}
		}
		if depth != 0 {
			return 0, false
		}
		stmt := f.toks[start:i]
		if f.is(i, "{") {
			if len(chain) >= cssMaxDepth {
				return 0, false
			}
			cssPreludeSpaces(stmt)
			open := i
			end, ok := f.block(i+1, append(slices.Clip(chain), stmt))
			if !ok || !f.is(end, "}") {
				return 0, false
			}
			if len(stmt) > 0 {
				f.rules[stmt[0].start] = cssRule{f.toks[end].end, stmt, f.toks[open : end+1], chain}
			}
			i = end + 1
			continue
		}
		cssDeclSpaces(stmt)
		if custom {
			d := cssDecl{valueEnd: stmt[len(stmt)-1].end, value: stmt[2:], chain: chain,
				reset: strings.HasSuffix(stmt[0].text, "*") && len(chain) > 0 && chain[len(chain)-1][0].text == "@theme"}
			d.termEnd = d.valueEnd
			if f.is(i, ";") {
				d.termEnd = f.toks[i].end
			}
			f.decls[stmt[0].start] = d
		}
		if f.is(i, ";") {
			i++
		}
	}
	return i, true
}

func (f *cssFacts) is(i int, punct string) bool {
	return i < len(f.toks) && f.toks[i].kind == "punct" && f.toks[i].text == punct
}

// cssCommonSpaces clears the whitespace CSS never reads: around a comma, inside
// brackets and next to the inside of a parenthesis.
func cssCommonSpaces(stmt []cssToken) {
	square := 0
	for i := range stmt {
		text := stmt[i].text
		if i == 0 || text == "," || text == ")" || text == "]" || square > 0 {
			stmt[i].space = false
		}
		if i > 0 && (stmt[i-1].text == "," || stmt[i-1].text == "(" || stmt[i-1].text == "[") {
			stmt[i].space = false
		}
		switch text {
		case "[":
			square++
		case "]":
			square--
		}
	}
}

func cssDeclSpaces(stmt []cssToken) {
	cssCommonSpaces(stmt)
	colon := false
	for i := range stmt {
		if t := stmt[i].text; t == "!" || t == ":" && !colon {
			colon = colon || t == ":"
			stmt[i].space = false
			if i+1 < len(stmt) {
				stmt[i+1].space = false
			}
		}
	}
}

// cssPreludeSpaces also clears, in a selector, the whitespace around a
// combinator and, in an at-rule, the whitespace after a colon in parentheses.
// The blank before a selector's ":" is a descendant combinator and stays.
func cssPreludeSpaces(stmt []cssToken) {
	cssCommonSpaces(stmt)
	at := len(stmt) > 0 && strings.HasPrefix(stmt[0].text, "@")
	depth := 0
	for i := range stmt {
		switch t := stmt[i].text; {
		case t == "(":
			depth++
		case t == ")":
			depth--
		case at && depth > 0 && t == ":" && i+1 < len(stmt):
			// "selector(a: hover)" is not CSS, so the blank after is layout.
			stmt[i+1].space = false
		case !at && (t == ">" || t == "+" || t == "~"):
			stmt[i].space = false
			if i+1 < len(stmt) {
				stmt[i+1].space = false
			}
		}
	}
}

// cssTokens drops each ";" that separates nothing. ok is false where a token
// cannot be read, or a brace pair that only a template writes is found.
func cssTokens(out []goToken, toks []cssToken) ([]goToken, bool) {
	for i, t := range toks {
		if t.kind == "bad" {
			return nil, false
		}
		if t.text == "{" && i > 0 && (toks[i-1].text == "{" || strings.HasSuffix(toks[i-1].text, "#") && toks[i-1].end == t.start) {
			return nil, false
		}
		if t.text == ";" && t.kind == "punct" {
			prev := ""
			if i > 0 {
				prev = toks[i-1].text
			}
			if prev == "{" || prev == "}" || prev == ";" || i+1 < len(toks) && (toks[i+1].text == "}" || toks[i+1].text == ";") {
				continue
			}
		}
		if t.space && t.text != "{" && t.text != "}" && t.text != ";" &&
			(i == 0 || toks[i-1].text != "{" && toks[i-1].text != "}" && toks[i-1].text != ";") {
			out = append(out, goToken{kind: "space"})
		}
		out = append(out, goToken{t.kind, t.text})
	}
	return out, true
}

// claim marks the file unread when a style rule or a custom property that the
// token reader finds has no symbol, as delta would list it as removed. The
// module symbol then carries the signal, also where no rule has a symbol.
// errs are the grammar's parse errors. The file is then read only where every
// error lies in a block and the two readers bound every other rule alike.
func (f *cssFacts) claim(defs []*tsDef, errs []tsengine.Node) {
	held := map[int]bool{}
	for _, e := range errs {
		if !f.hold(held, int(e.StartByte), int(e.EndByte)) {
			f.ok = false
		}
	}
	for start := range held {
		f.held = append(f.held, [2]int{start, f.rules[start].end})
	}
	at := map[int]bool{}
	for _, d := range defs {
		if d.kind == "CSSModule" {
			continue
		}
		start := int(d.start)
		at[start] = true
		if len(errs) == 0 {
			continue
		}
		switch d.kind {
		case "CSSSelector", "CSSKeyframes":
			if rule, ok := f.rules[start]; !ok || !held[start] && rule.end != int(d.end) {
				f.ok = false
			}
		case "CSSCustomProperty", "TailwindTheme":
			decl, ok := f.decls[start]
			if !f.holds(start) && (!ok || int(d.end) < decl.valueEnd || int(d.end) > decl.termEnd) {
				f.ok = false
			}
		}
	}
	for start, rule := range f.rules {
		styled := !strings.HasPrefix(rule.prelude[0].text, "@") && !slices.ContainsFunc(rule.chain, cssKeyframes)
		if (styled || len(errs) != 0 && cssKeyframes(rule.prelude)) && !at[start] {
			f.ok = false
		}
	}
	for start, decl := range f.decls {
		switch {
		case at[start]:
		case decl.reset:
			f.reset = true
		default:
			f.ok = false
		}
	}
}

// hold adds to held every rule whose block has the error at [from, to). It is
// false where the error is in no block, or reaches a prelude.
func (f *cssFacts) hold(held map[int]bool, from, to int) bool {
	inside := false
	for start, rule := range f.rules {
		open, closing := rule.body[0], rule.body[len(rule.body)-1]
		switch {
		case from < open.end && to > start:
			return false
		case from >= open.end && to <= closing.start:
			held[start], inside = true, true
		}
	}
	return inside
}

// holds reports whether the innermost rule around offset at has a parse error.
func (f *cssFacts) holds(at int) bool {
	if len(f.held) == 0 {
		return false
	}
	inner, end := -1, 0
	for start, rule := range f.rules {
		if start <= at && at < rule.end && start > inner {
			inner, end = start, rule.end
		}
	}
	return slices.Contains(f.held, [2]int{inner, end})
}

func cssKeyframes(prelude []cssToken) bool {
	return len(prelude) > 0 && strings.HasPrefix(prelude[0].text, "@") && strings.HasSuffix(prelude[0].text, "keyframes")
}

// cssFingerprint is the exact-node fingerprint of a selector's rule, of a
// keyframes block, or of the declaration of a custom property or theme name.
// Its context is the preludes around it.
func cssFingerprint(f *cssFacts, def *tsDef) NodeFingerprint {
	module := def.kind == "CSSModule"
	rule := def.kind == "CSSSelector" || def.kind == "CSSKeyframes"
	declared := def.kind == "CSSCustomProperty" || def.kind == "TailwindTheme"
	switch {
	case f == nil || !module && !rule && !declared:
		return NodeFingerprint{Withheld: WithheldNoExactNode}
	case !f.ok:
		return NodeFingerprint{Withheld: WithheldUnreadCSSFile}
	case module && f.reset:
		return NodeFingerprint{Withheld: withheldCSSReset}
	case module:
		return NodeFingerprint{Withheld: WithheldNoExactNode}
	}
	unread := NodeFingerprint{Withheld: WithheldUnreadCSS}
	var sig, body []cssToken
	var chain [][]cssToken
	start, end := int(def.start), int(def.end)
	if rule {
		r, ok := f.rules[start]
		if !ok || r.end != end || slices.Contains(f.held, [2]int{start, end}) {
			return unread
		}
		sig, body, chain = r.prelude, r.body, r.chain
		if def.kind == "CSSSelector" {
			sig = cssSelector(r.prelude, int(def.nameStart))
		}
	} else {
		decl, ok := f.decls[start]
		if !ok || end < decl.valueEnd || end > decl.termEnd || f.holds(start) {
			return unread
		}
		sig, body, chain = []cssToken{{kind: "word", text: def.name}}, decl.value, decl.chain
	}
	signature, sigOK := cssTokens(nil, sig)
	tokens, bodyOK := cssTokens(nil, body)
	context := []goToken{{kind: "css-context-v1"}}
	contextOK := true
	for _, prelude := range chain {
		var ok bool
		context, ok = cssTokens(append(context, goToken{kind: "enclose"}), prelude)
		if !ok {
			contextOK = false
			break
		}
	}
	rng, ranged := f.ranges.Range(start, end)
	if sig == nil || !sigOK || !bodyOK || !contextOK || !ranged {
		return unread
	}
	return NodeFingerprint{
		Body: encodeTokens(tokens), BodyTokenCount: len(tokens),
		Signature: encodeTokens(signature), Context: encodeTokens(context), Node: &rng,
	}
}

// cssSelector is the member of a selector list that holds offset at.
func cssSelector(prelude []cssToken, at int) []cssToken {
	depth, from := 0, 0
	for i := 0; i <= len(prelude); i++ {
		if i < len(prelude) {
			switch prelude[i].text {
			case "(", "[":
				depth++
			case ")", "]":
				depth--
			}
			if depth != 0 || prelude[i].text != "," {
				continue
			}
		}
		if from < i && prelude[from].start <= at && at < prelude[i-1].end {
			part := slices.Clone(prelude[from:i])
			part[0].space = false
			return part
		}
		from = i + 1
	}
	return nil
}
