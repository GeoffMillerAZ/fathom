// Copied from app-kit. Return a fix with: slipstock back app-kit

package words

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Find is the first place at or after from where the words stand as words of their own, or -1. "2 services" is not in
// "12 services", and "480" is not in "480.5".
func Find(text, words string, from int) int {
	for from <= len(text) && words != "" {
		i := strings.Index(text[from:], words)
		if i < 0 {
			return -1
		}
		at := from + i
		if whole(text[:at], words, text[at+len(words):]) {
			return at
		}
		from = at + 1
	}
	return -1
}

// whole reports whether the words begin and end where a word or a number does.
func whole(before, words, after string) bool {
	last := func(s string) (rune, string) { r, n := utf8.DecodeLastRuneInString(s); return r, s[:len(s)-n] }
	first := func(s string) (rune, string) { r, n := utf8.DecodeRuneInString(s); return r, s[n:] }
	p, more := last(before)
	begins, _ := first(words)
	ends, _ := last(words)
	n, then := first(after)
	pp, _ := last(more)
	nn, _ := first(then)
	return !joined(p, begins) && !joined(ends, n) && !(number(pp) && point(p) && number(begins)) && !(number(ends) && point(n) && number(nn))
}

func point(r rune) bool  { return r == '.' || r == ',' }
func number(r rune) bool { return unicode.IsDigit(r) }

// joined reports whether two letters or digits side by side belong to one word. Chinese, Japanese, Thai and some others
// are written without spaces, so there nothing tells.
func joined(a, b rune) bool {
	const joiner = '\u200d'
	in := func(r rune) bool {
		return number(r) || unicode.IsLetter(r) && !unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar)
	}
	mark := func(r rune) bool { return unicode.IsMark(r) }
	return mark(b) || a == joiner || b == joiner || in(a) && in(b) || mark(a) && in(b)
}
