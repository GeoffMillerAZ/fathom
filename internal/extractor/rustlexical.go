package extractor

import (
	"bytes"
	"strings"
	"unicode"
	"unicode/utf8"
)

// RustLexical holds the byte spans of one whole Rust file. Names are
// identifiers that are neither keywords nor lifetimes. A raw identifier's span
// covers its r#. Strings are string literals, byte and C strings included.
type RustLexical struct {
	Names, Comments, Strings [][2]int
}

// rustLexicalKeywords are the strict and reserved words of edition 2021. A word a
// later edition reserves, such as gen, is still read as a name.
var rustLexicalKeywords = func() map[string]bool {
	words := map[string]bool{}
	for _, word := range strings.Fields("_ abstract as async await become box break const continue crate do dyn else " +
		"enum extern false final fn for if impl in let loop macro match mod move mut override priv pub ref return " +
		"self Self static struct super trait true try type typeof unsafe unsized use virtual where while yield") {
		words[word] = true
	}
	return words
}()

type rustScanner struct {
	src  []byte
	at   int
	open []byte
	read RustLexical
}

// ScanRustLexical reads the tokens of one whole Rust file, or gives the reason
// it does not lex. Macro bodies are tokens like any other.
func ScanRustLexical(src []byte) (RustLexical, string) {
	if !utf8.Valid(src) {
		return RustLexical{}, ScriptSyntaxError
	}
	s := &rustScanner{src: src}
	if bytes.HasPrefix(src, []byte("\ufeff")) {
		s.at = 3
	}
	s.shebang()
	for s.at < len(s.src) {
		if !s.token() {
			return RustLexical{}, ScriptSyntaxError
		}
	}
	if len(s.open) != 0 {
		return RustLexical{}, ScriptSyntaxError
	}
	return s.read, ""
}

// shebang passes a first line that starts #! and does not open an attribute.
func (s *rustScanner) shebang() {
	rest, ok := bytes.CutPrefix(s.src[s.at:], []byte("#!"))
	if ok && !bytes.HasPrefix(bytes.TrimLeftFunc(rest, rustSpace), []byte("[")) {
		s.line()
	}
}

func rustSpace(r rune) bool { return unicode.Is(unicode.Pattern_White_Space, r) }

func rustNameStart(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.In(r, unicode.Nl, unicode.Other_ID_Start)
}

func rustNamePart(r rune) bool {
	return rustNameStart(r) || unicode.In(r, unicode.Mn, unicode.Mc, unicode.Nd, unicode.Pc, unicode.Other_ID_Continue)
}

// peek is the byte n places ahead, or 0 past the end.
func (s *rustScanner) peek(n int) byte {
	if s.at+n < len(s.src) {
		return s.src[s.at+n]
	}
	return 0
}

func (s *rustScanner) runeAt(at int) (rune, int) {
	if at >= len(s.src) {
		return 0, 0
	}
	return utf8.DecodeRune(s.src[at:])
}

// word passes the identifier characters at the cursor.
func (s *rustScanner) word() {
	for {
		r, width := s.runeAt(s.at)
		if width == 0 || !rustNamePart(r) {
			return
		}
		s.at += width
	}
}

func (s *rustScanner) line() {
	start := s.at
	if end := bytes.IndexByte(s.src[s.at:], '\n'); end >= 0 {
		s.at += end
	} else {
		s.at = len(s.src)
	}
	s.read.Comments = append(s.read.Comments, [2]int{start, s.at})
}

// block passes a block comment and the comments nested in it.
func (s *rustScanner) block() bool {
	start, depth := s.at, 0
	for s.at < len(s.src) {
		switch {
		case s.peek(0) == '/' && s.peek(1) == '*':
			depth++
			s.at += 2
		case s.peek(0) == '*' && s.peek(1) == '/':
			depth--
			s.at += 2
			if depth == 0 {
				s.read.Comments = append(s.read.Comments, [2]int{start, s.at})
				return true
			}
		default:
			s.at++
		}
	}
	return false
}

// quoted passes a literal from its opening quote through the closing one, with
// backslash escapes, and then its suffix.
func (s *rustScanner) quoted(quote byte) bool {
	for s.at++; s.at < len(s.src); s.at++ {
		switch s.src[s.at] {
		case '\\':
			s.at++
		case quote:
			s.at++
			s.word()
			return true
		}
	}
	return false
}

// raw passes a raw string from its first # or quote. No escape is read in it.
func (s *rustScanner) raw() bool {
	hashes := 0
	for s.peek(0) == '#' {
		hashes++
		s.at++
	}
	if s.peek(0) != '"' {
		return false
	}
	s.at++
	closing := []byte(`"` + strings.Repeat("#", hashes))
	end := bytes.Index(s.src[s.at:], closing)
	if end < 0 {
		return false
	}
	s.at += end + len(closing)
	s.word()
	return true
}

func (s *rustScanner) literal(start int, ok bool) bool {
	s.read.Strings = append(s.read.Strings, [2]int{start, s.at})
	return ok
}

// quote reads a character literal or a lifetime. A lifetime is not a name.
func (s *rustScanner) quote() bool {
	if s.peek(1) == '\\' {
		return s.quoted('\'')
	}
	r, width := s.runeAt(s.at + 1)
	if width == 0 || r == '\'' {
		return false
	}
	if s.peek(1+width) == '\'' {
		s.at += width + 2
		s.word()
		return true
	}
	if !rustNamePart(r) {
		return false
	}
	s.at++
	if next, _ := s.runeAt(s.at + 2); s.peek(0) == 'r' && s.peek(1) == '#' && rustNameStart(next) {
		s.at += 2
	}
	s.word()
	return s.peek(0) != '\''
}

// number passes a numeric literal with its fraction, exponent and suffix.
func (s *rustScanner) number() {
	start := s.at
	s.word()
	if s.peek(0) == '.' && s.peek(1) != '.' {
		if next, _ := s.runeAt(s.at + 1); !rustNameStart(next) {
			s.at++
			if next >= '0' && next <= '9' {
				s.word()
			}
		}
	}
	// A sign belongs to the number only after a decimal mantissa and e.
	text := s.src[start:s.at]
	last := len(text) - 1
	if (s.peek(0) == '+' || s.peek(0) == '-') && (text[last] == 'e' || text[last] == 'E') &&
		len(bytes.Trim(text[:last], "0123456789_.")) == 0 {
		s.at++
		s.word()
	}
}

// name reads an identifier, or the literal that its first letters open.
func (s *rustScanner) name() bool {
	start := s.at
	s.word()
	word, next := string(s.src[start:s.at]), s.peek(0)
	switch {
	case (word == "b" || word == "c") && next == '"':
		return s.literal(start, s.quoted('"'))
	case word == "b" && next == '\'':
		return s.quoted('\'')
	case (word == "br" || word == "cr") && (next == '"' || next == '#'):
		return s.literal(start, s.raw())
	case word == "r" && next == '#':
		if first, _ := s.runeAt(s.at + 1); rustNameStart(first) {
			s.at++
			s.word()
			s.read.Names = append(s.read.Names, [2]int{start, s.at})
			return true
		}
		return s.literal(start, s.raw())
	case word == "r" && next == '"':
		return s.literal(start, s.raw())
	}
	if !rustLexicalKeywords[word] {
		s.read.Names = append(s.read.Names, [2]int{start, s.at})
	}
	return true
}

func (s *rustScanner) token() bool {
	r, width := s.runeAt(s.at)
	c := s.src[s.at]
	switch {
	case rustSpace(r):
		s.at += width
	case c == '/' && s.peek(1) == '/':
		s.line()
	case c == '/' && s.peek(1) == '*':
		return s.block()
	case c == '"':
		start := s.at
		return s.literal(start, s.quoted('"'))
	case c == '\'':
		return s.quote()
	case c >= '0' && c <= '9':
		s.number()
	case rustNameStart(r):
		return s.name()
	case c == '(' || c == '[' || c == '{':
		s.open = append(s.open, c)
		s.at++
	case c == ')' || c == ']' || c == '}':
		want := map[byte]byte{')': '(', ']': '[', '}': '{'}[c]
		if len(s.open) == 0 || s.open[len(s.open)-1] != want {
			return false
		}
		s.open = s.open[:len(s.open)-1]
		s.at++
	case strings.IndexByte("~!@#$%^&*-=+|;:,<.>/?", c) >= 0:
		s.at++
	default:
		return false
	}
	return true
}
