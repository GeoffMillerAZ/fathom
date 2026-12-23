package pathrules

import "strings"

// A glob is matched as a set of positions in the text, so the work is at most
// the tokens times the text. It works on bytes, as git does.
type globToken struct {
	kind  byte
	lit   byte
	class *[256]bool
}

const (
	tokByte  byte = iota
	tokAny        // ?
	tokClass      // [...]
	tokStar       // * : a run without a slash
	tokRest       // ** that may cross slashes
	tokDirs       // **/ : nothing, or any run ending in a slash
)

// compileGlob reads a pattern in which a slash is matched only by a slash,
// "**" or an escape. The second result says why it is not evaluated.
func compileGlob(p string) ([]globToken, string) {
	var out []globToken
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case '\\':
			if i++; i == len(p) {
				return nil, "trailing backslash"
			}
			out = append(out, globToken{kind: tokByte, lit: p[i]})
		case '?':
			out = append(out, globToken{kind: tokAny})
		case '*':
			first := i
			for i+1 < len(p) && p[i+1] == '*' {
				i++
			}
			after := p[i+1:]
			// Two or more cross slashes only as a whole segment.
			switch {
			case i == first || first > 0 && p[first-1] != '/' ||
				after != "" && after[0] != '/' && !strings.HasPrefix(after, `\/`):
				out = append(out, globToken{kind: tokStar})
			case strings.HasPrefix(after, "/"):
				out = append(out, globToken{kind: tokDirs})
				i++
			default:
				out = append(out, globToken{kind: tokRest})
			}
		case '[':
			class, end, reason := compileClass(p, i)
			if reason != "" {
				return nil, reason
			}
			out = append(out, globToken{kind: tokClass, class: class})
			i = end
		default:
			out = append(out, globToken{kind: tokByte, lit: p[i]})
		}
	}
	return out, ""
}

// compileClass reads the class that opens at p[open] and returns the bytes it
// matches and where it closes. A "]" that comes first is a member.
func compileClass(p string, open int) (*[256]bool, int, string) {
	const unclosed = "unclosed class"
	i := open + 1
	negated := i < len(p) && (p[i] == '!' || p[i] == '^')
	if negated {
		i++
	}
	set := new([256]bool)
	previous := -1 // the byte that may start a range
	for first := true; ; first = false {
		if i >= len(p) {
			return nil, 0, unclosed
		}
		c := p[i]
		switch {
		case c == ']' && !first:
			if negated {
				for b := range set {
					set[b] = !set[b]
				}
			}
			set['/'] = false
			return set, i, ""
		case c == '\\':
			if i++; i == len(p) {
				return nil, 0, unclosed
			}
			set[p[i]] = true
			previous = int(p[i])
		case c == '-' && previous >= 0 && i+1 < len(p) && p[i+1] != ']':
			i++
			if p[i] == '\\' {
				if i++; i == len(p) {
					return nil, 0, unclosed
				}
			}
			for b := previous; b <= int(p[i]); b++ {
				set[b] = true
			}
			previous = -1
		case c == '[' && i+1 < len(p) && p[i+1] == ':':
			end := strings.IndexByte(p[i+2:], ']')
			if end < 0 {
				return nil, 0, unclosed
			}
			name, ok := strings.CutSuffix(p[i+2:i+2+end], ":")
			if !ok { // not a named class: the "[" is a member
				set['['] = true
				previous = '['
				break
			}
			in := namedClasses[name]
			if in == nil {
				return nil, 0, "unknown class name"
			}
			for b := range 128 {
				if in(byte(b)) {
					set[b] = true
				}
			}
			i += 2 + end
			previous = -1
		default:
			set[c] = true
			previous = int(c)
		}
		i++
	}
}

func isUpper(b byte) bool { return b >= 'A' && b <= 'Z' }
func isLower(b byte) bool { return b >= 'a' && b <= 'z' }
func isDigit(b byte) bool { return b >= '0' && b <= '9' }
func isAlpha(b byte) bool { return isUpper(b) || isLower(b) }
func isAlnum(b byte) bool { return isAlpha(b) || isDigit(b) }
func isPrint(b byte) bool { return b >= ' ' && b < 0x7f }

// namedClasses are the [:name:] classes, over ASCII.
var namedClasses = map[string]func(byte) bool{
	"alnum":  isAlnum,
	"alpha":  isAlpha,
	"blank":  func(b byte) bool { return b == ' ' || b == '\t' },
	"cntrl":  func(b byte) bool { return b < ' ' || b == 0x7f },
	"digit":  isDigit,
	"graph":  func(b byte) bool { return isPrint(b) && b != ' ' },
	"lower":  isLower,
	"print":  isPrint,
	"punct":  func(b byte) bool { return isPrint(b) && b != ' ' && !isAlnum(b) },
	"space":  func(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' },
	"upper":  isUpper,
	"xdigit": func(b byte) bool { return isDigit(b) || b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F' },
}

// matchGlob reports whether the tokens match the whole of s.
func matchGlob(tokens []globToken, s string) bool {
	if len(tokens) == 0 {
		return s == ""
	}
	// at[i] says the tokens read so far can end before s[i].
	at, next := make([]bool, len(s)+1), make([]bool, len(s)+1)
	at[0] = true
	for _, t := range tokens {
		live, run := false, false
		for i := range next {
			var here bool
			switch t.kind {
			case tokStar:
				run = at[i] || run && s[i-1] != '/'
				here = run
			case tokRest:
				run = run || at[i]
				here = run
			case tokDirs:
				here = at[i] || run && s[i-1] == '/'
				run = run || at[i]
			default:
				here = i > 0 && at[i-1] && t.matches(s[i-1])
			}
			next[i] = here
			live = live || here || run
		}
		if !live {
			return false
		}
		at, next = next, at
	}
	return at[len(s)]
}

func (t globToken) matches(b byte) bool {
	switch t.kind {
	case tokAny:
		return b != '/'
	case tokClass:
		return t.class[b]
	}
	return b == t.lit
}
