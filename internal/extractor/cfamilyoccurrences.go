package extractor

import (
	"bytes"
	"context"
	"slices"
	"unicode"
	"unicode/utf8"
)

// CFamilyLexical holds the half-open byte spans of the identifiers, comments
// and string and character literals of one C or C++ file, in source order.
// Keywords are identifiers. The directives and the blocks the preprocessor
// would skip are read like any other text.
type CFamilyLexical struct {
	Names, Comments, Strings [][2]int
}

// The refusals of ScanCFamilyLexical.
const (
	CFamilySplice       = "line-splice"
	CFamilyTrigraph     = "trigraph"
	CFamilyUnterminated = "unterminated-literal"
)

// ScanCFamilyLexical reads a whole file or returns the reason it could not: a
// backslash newline inside a name, a literal or a comment mark, a trigraph, an
// unterminated literal or comment, or a byte that is no UTF-8 in code. The
// name of a header in angle brackets holds no identifier.
func ScanCFamilyLexical(ctx context.Context, src []byte) (CFamilyLexical, string) {
	for rest := src; ; {
		i := bytes.Index(rest, []byte("??"))
		if i < 0 || i+2 >= len(rest) {
			break
		}
		if bytes.IndexByte([]byte("=/'()!<>-"), rest[i+2]) >= 0 {
			return CFamilyLexical{}, CFamilyTrigraph
		}
		rest = rest[i+1:]
	}
	var out CFamilyLexical
	lineStart := true
	i := 0
	if bytes.HasPrefix(src, []byte("\ufeff")) {
		i = 3
	}
	for steps := 0; i < len(src); steps++ {
		if steps%4096 == 0 && ctx.Err() != nil {
			return CFamilyLexical{}, scriptFailure(ctx.Err())
		}
		c := src[i]
		switch {
		case c == '\n':
			lineStart = true
			i++
		case c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v' || c == 0:
			i++
		case cfamilySpliceEnd(src, i) > i:
			i = cfamilySpliceEnd(src, i)
		case c == '/' && cfamilySpliceEnd(src, i+1) > i+1:
			return CFamilyLexical{}, CFamilySplice
		case c == '/' && i+1 < len(src) && (src[i+1] == '/' || src[i+1] == '*'):
			end, reason := cfamilyComment(src, i)
			if reason != "" {
				return CFamilyLexical{}, reason
			}
			out.Comments = append(out.Comments, [2]int{i, end})
			i = end
		case lineStart && (c == '#' || c == '%' && i+1 < len(src) && src[i+1] == ':'):
			lineStart = false
			i += 1
			if c == '%' {
				i++
			}
			at := cfamilyBlank(src, i)
			end := at
			for end < len(src) && (src[end] >= 'a' && src[end] <= 'z' || src[end] == '_') {
				end++
			}
			if word := string(src[at:end]); (word == "include" || word == "include_next" || word == "import") &&
				cfamilySpliceEnd(src, end) == end {
				out.Names = append(out.Names, [2]int{at, end})
				i = cfamilyHeader(src, cfamilyBlank(src, end))
			}
		case c == '"' || c == '\'':
			lineStart = false
			end, reason := cfamilyQuoted(src, i)
			if reason != "" {
				return CFamilyLexical{}, reason
			}
			out.Strings = append(out.Strings, [2]int{i, end})
			i = end
		case c >= '0' && c <= '9' || c == '.' && i+1 < len(src) && src[i+1] >= '0' && src[i+1] <= '9':
			lineStart = false
			end := cfamilyNumber(src, i)
			if cfamilySplit(src, end) {
				return CFamilyLexical{}, CFamilySplice
			}
			i = end
		default:
			lineStart = false
			width := cfamilyNameRune(src, i, true)
			if width == 0 {
				r, size := utf8.DecodeRune(src[i:])
				if r == utf8.RuneError && size == 1 {
					return CFamilyLexical{}, ScriptUnreadable
				}
				i += size
				continue
			}
			end := i + width
			for width = cfamilyNameRune(src, end, false); width > 0; width = cfamilyNameRune(src, end, false) {
				end += width
			}
			if cfamilySplit(src, end) {
				return CFamilyLexical{}, CFamilySplice
			}
			var quote byte
			if end < len(src) {
				quote = src[end]
			}
			switch word := string(src[i:end]); {
			case quote == '"' && slices.Contains([]string{"R", "LR", "uR", "UR", "u8R"}, word):
				close, reason := cfamilyRaw(src, end)
				if reason != "" {
					return CFamilyLexical{}, reason
				}
				out.Strings = append(out.Strings, [2]int{i, close})
				i = close
			case (quote == '"' || quote == '\'') && slices.Contains([]string{"L", "u", "U", "u8"}, word):
				close, reason := cfamilyQuoted(src, end)
				if reason != "" {
					return CFamilyLexical{}, reason
				}
				out.Strings = append(out.Strings, [2]int{i, close})
				i = close
			default:
				out.Names = append(out.Names, [2]int{i, end})
				i = end
				if word == "__has_include" || word == "__has_include_next" {
					if at := cfamilyBlank(src, i); at < len(src) && src[at] == '(' {
						i = cfamilyHeader(src, cfamilyBlank(src, at+1))
					}
				}
			}
		}
	}
	return out, ""
}

// cfamilySpliceEnd returns the end of the backslash newline at i, or i.
func cfamilySpliceEnd(src []byte, i int) int {
	if i >= len(src) || src[i] != '\\' {
		return i
	}
	for j := i + 1; j < len(src); j++ {
		switch src[j] {
		case ' ', '\t', '\r':
		case '\n':
			return j + 1
		default:
			return i
		}
	}
	return i
}

// cfamilySplit reports whether splices at end join the token to more of a
// name, a number or a literal.
func cfamilySplit(src []byte, end int) bool {
	at := end
	for next := cfamilySpliceEnd(src, at); next > at; next = cfamilySpliceEnd(src, at) {
		at = next
	}
	return at > end && at < len(src) && (cfamilyNameRune(src, at, false) > 0 || src[at] == '"' || src[at] == '\'')
}

// cfamilyNameRune returns the width of the identifier character at i, or 0.
func cfamilyNameRune(src []byte, i int, first bool) int {
	if i >= len(src) {
		return 0
	}
	c := src[i]
	switch {
	case c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
		return 1
	case c >= '0' && c <= '9':
		if first {
			return 0
		}
		return 1
	case c == '\\' && i+1 < len(src) && (src[i+1] == 'u' || src[i+1] == 'U'):
		width := 6
		if src[i+1] == 'U' {
			width = 10
		}
		if i+width > len(src) || bytes.ContainsFunc(src[i+2:i+width], func(r rune) bool {
			return !unicode.Is(unicode.ASCII_Hex_Digit, r)
		}) {
			return 0
		}
		return width
	case c < utf8.RuneSelf:
		return 0
	}
	r, size := utf8.DecodeRune(src[i:])
	if unicode.IsLetter(r) || !first && (unicode.IsDigit(r) || unicode.IsMark(r)) {
		return size
	}
	return 0
}

// cfamilyNumber returns the end of the preprocessing number at i. It takes
// signed exponents and digit separators.
func cfamilyNumber(src []byte, i int) int {
	for i++; i < len(src); {
		c := src[i]
		switch {
		case c == '.':
			i++
		case (c == '+' || c == '-') && bytes.IndexByte([]byte("eEpP"), src[i-1]) >= 0:
			i++
		case c == '\'' && cfamilyNameRune(src, i+1, false) == 1 && src[i+1] != '$':
			i += 2
		default:
			width := cfamilyNameRune(src, i, false)
			if width == 0 {
				return i
			}
			i += width
		}
	}
	return i
}

func cfamilyComment(src []byte, i int) (int, string) {
	if src[i+1] == '*' {
		n := bytes.Index(src[i+2:], []byte("*/"))
		if n < 0 {
			return 0, CFamilyUnterminated
		}
		// A spliced */ would end the comment before the one found here.
		for j := i + 2; j < i+2+n; j++ {
			if src[j] == '*' {
				if k := cfamilySpliceEnd(src, j+1); k > j+1 && k < len(src) && src[k] == '/' {
					return 0, CFamilySplice
				}
			}
		}
		return i + n + 4, ""
	}
	for i += 2; i < len(src) && src[i] != '\n'; i++ {
		if next := cfamilySpliceEnd(src, i); next > i {
			i = next - 1
		}
	}
	return i, ""
}

// cfamilyQuoted returns the end of the literal whose quote is at i, with the
// suffix of a C++ user-defined or string literal.
func cfamilyQuoted(src []byte, i int) (int, string) {
	quote := src[i]
	for i++; i < len(src) && src[i] != '\n'; i++ {
		switch {
		case cfamilySpliceEnd(src, i) > i:
			return 0, CFamilySplice
		case src[i] == '\\':
			i++
			if cfamilySpliceEnd(src, i) > i {
				return 0, CFamilySplice
			}
		case src[i] == quote:
			return cfamilySuffix(src, i+1, quote), ""
		}
	}
	return 0, CFamilyUnterminated
}

// cfamilySuffix takes a suffix that starts with an underscore, or s or sv
// after a string. Any other word after a literal is a name of its own.
func cfamilySuffix(src []byte, i int, quote byte) int {
	end := i
	for width := cfamilyNameRune(src, end, end == i); width > 0; width = cfamilyNameRune(src, end, false) {
		end += width
	}
	if word := string(src[i:end]); end > i && (word[0] == '_' || quote == '"' && (word == "s" || word == "sv")) {
		return end
	}
	return i
}

// cfamilyRaw returns the end of the raw string whose quote is at i.
func cfamilyRaw(src []byte, i int) (int, string) {
	open := bytes.IndexByte(src[i+1:], '(')
	if open < 0 || open > 16 || bytes.ContainsAny(src[i+1:i+1+open], " )\\\t\r\n\"") {
		return 0, CFamilyUnterminated
	}
	closing := []byte(")" + string(src[i+1:i+1+open]) + `"`)
	body := i + open + 2
	n := bytes.Index(src[body:], closing)
	if n < 0 {
		return 0, CFamilyUnterminated
	}
	return cfamilySuffix(src, body+n+len(closing), '"'), ""
}

func cfamilyBlank(src []byte, i int) int {
	for i < len(src) && (src[i] == ' ' || src[i] == '\t') {
		i++
	}
	return i
}

// cfamilyHeader returns the end of the header name in angle brackets at i, or
// i when none starts there.
func cfamilyHeader(src []byte, i int) int {
	if i < len(src) && src[i] == '<' {
		if n := bytes.IndexAny(src[i:], ">\n"); n >= 0 && src[i+n] == '>' {
			return i + n + 1
		}
	}
	return i
}
