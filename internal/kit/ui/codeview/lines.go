// Copied from app-kit. Return a fix with: slipstock back app-kit

package codeview

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/kit/internal/markup"
)

// words are what Go keeps for itself.
var words = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`break case chan const continue default defer else fallthrough for func go goto if
		import interface map package range return select struct switch type var nil true false iota`) {
		words[w] = true
	}
}

// Lines marks up lines of a program: is-word for the words of the language, is-text
// for quoted text and is-note for comments. The class akx on an element around them
// gives them their colors.
func Lines(source string) []string {
	var lines []string
	var line markup.Page
	put := func(class, s string) {
		for i, part := range strings.Split(s, "\n") {
			if i > 0 {
				lines = append(lines, line.String())
				line.Reset()
			}
			switch {
			case part == "":
			case class == "":
				line.F(`%s`, part)
			default:
				line.F(`<span class="%s">%s</span>`, markup.Raw(class), part)
			}
		}
	}
	for s := source; s != ""; {
		class, n := "", 0
		r, size := utf8.DecodeRuneInString(s)
		switch {
		case strings.HasPrefix(s, "//"):
			class, n = "is-note", until(s, "\n", 0)
		case strings.HasPrefix(s, "/*"):
			class, n = "is-note", until(s, "*/", 2)
		case r == '`':
			class, n = "is-text", 1+until(s[1:], "`", 1)
		case r == '"' || r == '\'':
			class, n = "is-text", quoted(s)
		case unicode.IsLetter(r) || r == '_':
			n = len(s)
			if i := strings.IndexFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' }); i >= 0 {
				n = i
			}
			if words[s[:n]] {
				class = "is-word"
			}
		default:
			n = size
		}
		put(class, s[:n])
		s = s[n:]
	}
	return append(lines, line.String())
}

// until is the length of s up to end, and past it by keep.
func until(s, end string, keep int) int {
	if i := strings.Index(s, end); i >= 0 {
		return i + keep
	}
	return len(s)
}

// quoted is the length of the quoted text s begins with. A quote that is not closed
// on its line, such as an apostrophe, is only itself.
func quoted(s string) int {
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '\n':
			return 1
		case s[0]:
			return i + 1
		}
	}
	return 1
}
