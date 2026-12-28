// Copied from app-kit. Return a fix with: slipstock back app-kit

package text

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Clean removes terminal escapes and control characters, including C1 controls
// and OSC, DCS, SOS, PM and APC strings. It also removes the Unicode controls that
// change the direction of writing, with which a name can read as something else
// than it is. Writing that runs from right to left is otherwise kept.
func Clean(s string) string {
	var b strings.Builder
	for len(s) > 0 {
		r, n := utf8.DecodeRuneInString(s)
		part := s[:n]
		s = s[n:]
		// Recognize both UTF-8 and single-byte C1 controls.
		if r == utf8.RuneError && n == 1 && part[0] >= 0x80 && part[0] <= 0x9f {
			r = rune(part[0])
		}
		switch r {
		case 0x1b:
			if len(s) == 0 {
				continue
			}
			switch s[0] {
			case '[':
				s = skipCSI(s[1:])
			case ']', 'P', 'X', '^', '_':
				s = skipString(s[1:], s[0] == ']')
			default:
				for len(s) > 0 && s[0] >= 0x20 && s[0] <= 0x2f {
					s = s[1:]
				}
				if len(s) > 0 && s[0] >= 0x30 && s[0] <= 0x7e {
					s = s[1:]
				}
			}
		case 0x9b:
			s = skipCSI(s)
		case 0x90, 0x98, 0x9d, 0x9e, 0x9f:
			s = skipString(s, r == 0x9d)
		default:
			if !unicode.IsControl(r) && r != '\u2028' && r != '\u2029' && !turns(r) {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

// turns reports whether a character overrides or isolates the direction of the
// writing around it.
func turns(r rune) bool { return r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 }

func skipCSI(s string) string {
	for len(s) > 0 {
		c := s[0]
		switch {
		case c >= 0x40 && c <= 0x7e, c == 0x18, c == 0x1a:
			return s[1:]
		case c == 0x1b || c >= 0x80:
			return s
		}
		s = s[1:]
	}
	return ""
}

func skipString(s string, osc bool) string {
	for len(s) > 0 {
		r, n := utf8.DecodeRuneInString(s)
		switch {
		case r == 0x9c, s[0] == 0x9c, r == 0x18, r == 0x1a, osc && r == 7:
			return s[n:]
		case strings.HasPrefix(s, "\x1b\\"):
			return s[2:]
		}
		s = s[n:]
	}
	return ""
}
