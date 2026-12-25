package extractor

import (
	"bytes"
	"slices"
)

// The pinned TypeScript grammar needs a separator between two members of an
// interface body or type literal when the second starts with "<", and the
// language does not: a generic call signature on its own line ends the member
// before it. Without one the grammar recovers by ending the interface early.

// tsTypeWords are the words that leave a type unfinished at the end of a line.
var tsTypeWords = []string{"abstract", "asserts", "extends", "in", "infer", "is", "keyof", "new", "readonly", "typeof", "unique"}

// tsBeforeType are the tokens after which a word ending a line is a type and
// not a member name, whose "<" could continue on the next line.
var tsBeforeType = []string{":", "|", "&", ".", "=", "=>", "asserts", "extends", "is", "keyof", "typeof"}

// tsSeparateCallSignatures is the pre-parse step of TypeScript and TSX: src
// with ";" over one blank byte before each "<" that starts a line inside an
// interface body or type literal, after a line that ends a member. The text
// keeps its length and its lines. It gives nothing when there is no such line.
func tsSeparateCallSignatures(src []byte) [][]byte {
	var (
		out        []byte
		braces     []byte // 't' type body, 'v' other brace, '$' template hole
		prev, last string // the two newest tokens, a literal as "0"
		lineStart  = true
		newLine    bool // a line ended after last
		header     bool // an interface or type declaration awaits its body
		angles     int  // "<" open in that header
	)
	token := func(t string) {
		prev, last, lineStart, newLine = last, t, false, false
	}
	// template scans template text from i and returns the last byte it took.
	template := func(i int) int {
		for ; i < len(src); i++ {
			switch {
			case src[i] == '\\':
				i++
			case src[i] == '`':
				token("0")
				return i
			case src[i] == '$' && i+1 < len(src) && src[i+1] == '{':
				braces = append(braces, '$')
				token("${")
				return i + 1
			}
		}
		return i
	}
	for i := 0; i < len(src); i++ {
		c := src[i]
		var next byte
		if i+1 < len(src) {
			next = src[i+1]
		}
		switch {
		case c == '\n':
			lineStart, newLine = true, true
		case c == ' ' || c == '\t' || c == '\r':
		case c == '/' && next == '/':
			for i+1 < len(src) && src[i+1] != '\n' {
				i++
			}
		case c == '/' && next == '*':
			end := bytes.Index(src[i+2:], []byte("*/"))
			if end < 0 {
				end = len(src)
			}
			stop := min(i+2+end+2, len(src))
			newLine = newLine || bytes.IndexByte(src[i:stop], '\n') >= 0
			lineStart = false
			i = stop - 1
		case c == '\'' || c == '"':
			for i+1 < len(src) && src[i+1] != '\n' {
				i++
				if src[i] == '\\' {
					i++
				} else if src[i] == c {
					break
				}
			}
			token("0")
		case c == '`':
			i = template(i + 1)
		case c == '/' && tsRegexFollows(last):
			class := false
			for i+1 < len(src) && src[i+1] != '\n' {
				i++
				if src[i] == '\\' {
					i++
				} else if src[i] == '[' || src[i] == ']' {
					class = src[i] == '['
				} else if src[i] == '/' && !class {
					break
				}
			}
			token("0")
		case tsWordByte(c):
			j := i
			for j+1 < len(src) && tsWordByte(src[j+1]) {
				j++
			}
			word := string(src[i : j+1])
			// "interface X" and "type X" declare: the word alone may be a name.
			if last == "interface" || last == "type" {
				header, angles = true, 0
			}
			token(word)
			i = j
		case c == '=' && next == '>':
			token("=>")
			i++
		case c == '{':
			kind := byte('v')
			switch {
			case len(braces) > 0 && braces[len(braces)-1] == 't', slices.Contains([]string{":", "|", "&", "<"}, last):
				kind = 't'
			case header && angles == 0:
				kind, header = 't', false
			}
			braces = append(braces, kind)
			token("{")
		case c == '}':
			var kind byte
			if n := len(braces); n > 0 {
				kind, braces = braces[n-1], braces[:n-1]
			}
			token("}")
			if kind == '$' {
				i = template(i + 1)
			}
		default:
			if c == '<' && lineStart && newLine && len(braces) > 0 && braces[len(braces)-1] == 't' && tsEndsMember(prev, last) {
				at := i - 1
				if at > 0 && src[at] == '\n' {
					at-- // no indent: only the "\r" of CRLF is free
				}
				if at >= 0 && (src[at] == ' ' || src[at] == '\t' || src[at] == '\r') {
					if out == nil {
						out = bytes.Clone(src)
					}
					out[at] = ';'
				}
			}
			switch c {
			case '<':
				angles++
			case '>':
				angles--
			case ';':
				header = false
			}
			token(string(c))
		}
	}
	if out == nil {
		return nil
	}
	return [][]byte{out}
}

func tsWordByte(c byte) bool {
	return c == '_' || c == '$' || c >= 0x80 || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// tsRegexFollows reports whether "/" after last opens a regular expression.
func tsRegexFollows(last string) bool {
	return last == "" || last == "=>" || last == "return" || len(last) == 1 && bytes.IndexByte([]byte("=(,:[!&|?{};+-*%^~"), last[0]) >= 0
}

// tsEndsMember reports whether a line whose two newest tokens are prev and
// last ends an interface member.
func tsEndsMember(prev, last string) bool {
	switch {
	case last == ")" || last == "]" || last == "}" || last == ">" || last == "0":
		return true
	case last == "" || !tsWordByte(last[0]) || slices.Contains(tsTypeWords, last):
		return false
	}
	return slices.Contains(tsBeforeType, prev)
}
