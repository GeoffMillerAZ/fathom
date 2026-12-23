package extractor

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// PythonLexical holds the half-open byte spans of the names, comments and
// string literal text of one Python file. An f-string gives one string span
// for each run of literal text, and its replacement fields give names.
type PythonLexical struct {
	Names, Comments, Strings [][2]int
}

// Why a Python file has no lexical read.
const (
	PythonSyntaxError = "syntax-error"
	PythonUnreadable  = "unreadable"
	PythonReadLimit   = "read-limit"
)

// The grammar also accepts forms that Python 3.13 refuses. The query names
// them, and every parameter list for the order check.
const pythonSyntaxQuery = `
[(ERROR) (MISSING) (print_statement) (exec_statement)] @invalid
(except_clause "," @invalid)
(raise_statement (expression_list) @invalid)
(parameters (tuple_pattern) @invalid)
(lambda_parameters (tuple_pattern) @invalid)
(parameters (_) @parameter) @list
(lambda_parameters (_) @parameter) @list
`

var pythonKeywords = map[string]bool{
	"False": true, "None": true, "True": true, "and": true, "as": true, "assert": true, "async": true,
	"await": true, "break": true, "class": true, "continue": true, "def": true, "del": true, "elif": true,
	"else": true, "except": true, "finally": true, "for": true, "from": true, "global": true, "if": true,
	"import": true, "in": true, "is": true, "lambda": true, "nonlocal": true, "not": true, "or": true,
	"pass": true, "raise": true, "return": true, "try": true, "while": true, "with": true, "yield": true,
}

// ScanPythonLexical reads a whole file or returns the reason it could not.
// Reserved keywords are not names. Soft keywords are.
func ScanPythonLexical(ctx context.Context, src []byte) (PythonLexical, string) {
	// A coding cookie may give these bytes a different meaning.
	body := bytes.TrimPrefix(src, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(src) || bytes.IndexByte(src, 0) >= 0 || !plainPythonSource(body) {
		return PythonLexical{}, PythonUnreadable
	}
	lex := pythonLexer{src: src, pos: len(src) - len(body)}
	if !lex.code(false) {
		return PythonLexical{}, PythonSyntaxError
	}
	if reason := pythonSyntax(ctx, body); reason != "" {
		return PythonLexical{}, reason
	}
	return lex.out, ""
}

func pythonSyntax(ctx context.Context, src []byte) string {
	lease, err := tsengine.AcquireParser(ctx, "python-occurrences", "python", "tree_sitter_python")
	if err != nil {
		return PythonUnreadable
	}
	defer lease.Release()
	parser := lease.Parser()
	query, ok := parser.Cached("python-syntax").(*tsengine.Query)
	if !ok {
		if query, err = parser.CompileQuery(pythonSyntaxQuery); err != nil {
			return PythonUnreadable
		}
		query.CaptureNodeTypes()
		parser.SetCached("python-syntax", query)
	}
	tree, err := parser.Parse(src)
	if err == nil {
		defer tree.Close()
		var matches []tsengine.Match
		if matches, err = query.Run(tree); err == nil {
			if pythonRefused(src, matches) {
				return PythonSyntaxError
			}
			return ""
		}
	} else {
		lease.Discard()
	}
	var budget *tsengine.BudgetError
	if errors.As(err, &budget) {
		return PythonReadLimit
	}
	return PythonUnreadable
}

// pythonRefused reports a refused form, or a parameter without a default
// after one with a default and before any star.
func pythonRefused(src []byte, matches []tsengine.Match) bool {
	lists := map[uint32][]tsengine.Capture{}
	for _, match := range matches {
		var list tsengine.Node
		var parameter tsengine.Capture
		for _, capture := range match.Captures {
			switch capture.Name {
			case "invalid":
				return true
			case "list":
				list = capture.Node
			case "parameter":
				parameter = capture
			}
		}
		lists[list.StartByte] = append(lists[list.StartByte], parameter)
	}
	for _, parameters := range lists {
		slices.SortFunc(parameters, func(a, b tsengine.Capture) int { return int(a.Node.StartByte) - int(b.Node.StartByte) })
		defaulted := false
	list:
		for _, parameter := range parameters {
			switch parameter.Type {
			case "default_parameter", "typed_default_parameter":
				defaulted = true
			case "keyword_separator", "list_splat_pattern", "dictionary_splat_pattern":
				break list
			case "identifier", "typed_parameter":
				// A typed star parameter has the second type too.
				if src[parameter.Node.StartByte] == '*' {
					break list
				}
				if defaulted {
					return true
				}
			}
		}
	}
	return false
}

// CPython refuses f-strings nested deeper than this.
const pythonMaxNesting = 150

type pythonLexer struct {
	src     []byte
	pos     int
	nesting int
	out     PythonLexical
}

func (l *pythonLexer) at(offset int) byte {
	if i := l.pos + offset; i < len(l.src) {
		return l.src[i]
	}
	return 0
}

// code reads tokens to the end of the file, or, in a replacement field, to
// the brace that closes the field.
func (l *pythonLexer) code(field bool) bool {
	depth := 0
	indents := [][2]int{{0, 0}}
	lineStart := !field
	// colon: the last token was one. block: an indented line is owed.
	colon, block := false, false
	for l.pos < len(l.src) {
		if lineStart && depth == 0 {
			if !l.indent(&indents, &block) {
				return false
			}
			lineStart = false
			continue
		}
		c := l.src[l.pos]
		if !strings.ContainsRune(" \t\f\r\n\\#", rune(c)) {
			colon = c == ':'
		}
		switch {
		case c == ' ' || c == '\t' || c == '\f':
			l.pos++
		case c == '\n' || c == '\r':
			l.pos++
			if c == '\r' && l.at(0) == '\n' {
				l.pos++
			}
			lineStart = !field && depth == 0
			if lineStart && colon {
				block, colon = true, false
			}
		case c == '\\':
			if l.at(1) != '\n' && l.at(1) != '\r' {
				return false
			}
			l.pos += 2
			if l.src[l.pos-1] == '\r' && l.at(0) == '\n' {
				l.pos++
			}
		case c == '#':
			start := l.pos
			for l.pos < len(l.src) && l.src[l.pos] != '\n' && l.src[l.pos] != '\r' {
				l.pos++
			}
			l.out.Comments = append(l.out.Comments, [2]int{start, l.pos})
		case c == '"' || c == '\'':
			if !l.literal(l.pos, "") {
				return false
			}
		case c >= '0' && c <= '9' || c == '.' && l.at(1) >= '0' && l.at(1) <= '9':
			if !l.number() {
				return false
			}
		case c == '(' || c == '[' || c == '{':
			depth++
			l.pos++
		case c == ')' || c == ']' || c == '}':
			if depth == 0 {
				return field && c == '}'
			}
			depth--
			l.pos++
		case field && depth == 0 && c == ':':
			return true // the format spec is the caller's
		case field && depth == 0 && c == '!' && l.at(1) != '=':
			l.pos++
		case c < utf8.RuneSelf && !isPythonNameRune(rune(c), true):
			if c < ' ' || c == '$' || c == '?' || c == '`' || c == '<' && l.at(1) == '>' {
				return false
			}
			if c == '!' && l.at(1) != '=' {
				return false
			}
			if c == '!' {
				l.pos++
			}
			l.pos++
		default:
			if !l.word() {
				return false
			}
		}
	}
	return !field && depth == 0 && !colon && !block
}

// indent measures the leading blank of a logical line, with tabs counted as
// Python counts them and once as one column, and refuses a mismatch.
func (l *pythonLexer) indent(stack *[][2]int, block *bool) bool {
	var col, alt int
	for ; l.pos < len(l.src); l.pos++ {
		switch l.src[l.pos] {
		case ' ':
			col, alt = col+1, alt+1
			continue
		case '\t':
			col, alt = (col/8+1)*8, alt+1
			continue
		case '\f':
			col, alt = 0, 0
			continue
		}
		break
	}
	if c := l.at(0); l.pos >= len(l.src) || c == '#' || c == '\n' || c == '\r' || c == '\\' {
		return true
	}
	top := (*stack)[len(*stack)-1]
	// A line indents exactly when the line before it opened a block.
	if (col > top[0]) != *block {
		return false
	}
	*block = false
	if col > top[0] {
		*stack = append(*stack, [2]int{col, alt})
		return alt > top[1]
	}
	for col < top[0] {
		*stack = (*stack)[:len(*stack)-1]
		top = (*stack)[len(*stack)-1]
	}
	return col == top[0] && alt == top[1]
}

func isPythonNameRune(r rune, start bool) bool {
	if r == '_' || unicode.IsLetter(r) || unicode.In(r, unicode.Nl, unicode.Other_ID_Start) {
		return true
	}
	return !start && unicode.In(r, unicode.Mn, unicode.Mc, unicode.Nd, unicode.Pc, unicode.Other_ID_Continue)
}

// word reads a name, or the string whose prefix the name turns out to be.
func (l *pythonLexer) word() bool {
	start := l.pos
	for l.pos < len(l.src) {
		r, width := utf8.DecodeRune(l.src[l.pos:])
		if !isPythonNameRune(r, l.pos == start) {
			break
		}
		l.pos += width
	}
	if l.pos == start {
		return false
	}
	text := string(l.src[start:l.pos])
	if c := l.at(0); c == '"' || c == '\'' {
		switch prefix := string(bytes.ToLower(l.src[start:l.pos])); prefix {
		case "r", "u", "b", "br", "rb", "f", "fr", "rf":
			return l.literal(start, prefix)
		case "t", "tr", "rt":
			return false // outside the pinned Python 3.13 syntax
		default:
			// Only a keyword may touch a string.
			if !pythonKeywords[text] && text != "match" && text != "case" {
				return false
			}
		}
	}
	if !pythonKeywords[text] {
		l.out.Names = append(l.out.Names, [2]int{start, l.pos})
	}
	return true
}

// The keywords that may follow a number without a space, as in 1if.
var pythonAfterNumber = []string{"and", "else", "for", "if", "in", "is", "not", "or"}

// number reads one numeric literal and refuses what Python 3 does not write.
func (l *pythonLexer) number() bool {
	// digits reads a run in which each underscore stands before a digit.
	digits := func(last byte, hex bool) (int, bool) {
		count := 0
		for {
			c, skip := l.at(0), 0
			if c == '_' {
				c, skip = l.at(1), 1
			}
			if !(c >= '0' && c <= last || hex && (c|0x20) >= 'a' && (c|0x20) <= 'f') {
				return count, skip == 0
			}
			l.pos += skip + 1
			count++
		}
	}
	if base := l.at(1) | 0x20; l.at(0) == '0' && (base == 'x' || base == 'o' || base == 'b') {
		l.pos += 2
		last := map[byte]byte{'x': '9', 'o': '7', 'b': '1'}[base]
		count, ok := digits(last, base == 'x')
		return ok && count > 0 && l.numberEnds()
	}
	start, integer := l.pos, true
	if l.at(0) != '.' {
		if _, ok := digits('9', false); !ok {
			return false
		}
	}
	whole := l.src[start:l.pos]
	if l.at(0) == '.' {
		l.pos++
		integer = false
		if l.at(0) == '_' {
			return false
		}
		if _, ok := digits('9', false); !ok {
			return false
		}
	}
	if l.at(0)|0x20 == 'e' {
		sign := 0
		if l.at(1) == '+' || l.at(1) == '-' {
			sign = 1
		}
		if c := l.at(1 + sign); c >= '0' && c <= '9' {
			l.pos += 1 + sign
			integer = false
			if _, ok := digits('9', false); !ok {
				return false
			}
		}
	}
	if l.at(0)|0x20 == 'j' {
		l.pos++
		integer = false
	}
	// 0777 is the Python 2 octal form. 000 is zero.
	if integer && len(whole) > 1 && whole[0] == '0' && len(bytes.Trim(whole, "0_")) > 0 {
		return false
	}
	return l.numberEnds()
}

func (l *pythonLexer) numberEnds() bool {
	r, _ := utf8.DecodeRune(l.src[l.pos:])
	if l.pos >= len(l.src) || !isPythonNameRune(r, false) {
		return true
	}
	return slices.ContainsFunc(pythonAfterNumber, func(word string) bool {
		return bytes.HasPrefix(l.src[l.pos:], []byte(word))
	})
}

// literal reads the string whose opening quote is at the cursor. start is
// the offset of its prefix.
func (l *pythonLexer) literal(start int, prefix string) bool {
	quote := l.src[l.pos : l.pos+1]
	if triple := bytes.Repeat(quote, 3); bytes.HasPrefix(l.src[l.pos:], triple) {
		quote = triple
	}
	l.pos += len(quote)
	formatted := bytes.ContainsRune([]byte(prefix), 'f')
	raw := bytes.ContainsRune([]byte(prefix), 'r')
	for l.pos < len(l.src) {
		switch c := l.src[l.pos]; {
		case bytes.HasPrefix(l.src[l.pos:], quote):
			l.pos += len(quote)
			l.text(start, l.pos)
			// A bytes literal holds ASCII only.
			return !strings.Contains(prefix, "b") || !slices.ContainsFunc(l.src[start:l.pos], func(b byte) bool { return b >= utf8.RuneSelf })
		case c == '\\':
			switch next := l.at(1); {
			case formatted && !raw && next == 'N' && l.at(2) == '{':
				end := bytes.IndexByte(l.src[l.pos:], '}')
				if end < 0 {
					return false
				}
				l.pos += end + 1
			case formatted && (next == '{' || next == '}'):
				l.pos++
			case next == '\r' && l.at(2) == '\n':
				l.pos += 3
			default:
				l.pos += 2
			}
		case (c == '\n' || c == '\r') && len(quote) == 1:
			return false
		case formatted && (c == '{' || c == '}') && l.at(1) == c:
			l.pos += 2
		case formatted && c == '{':
			l.text(start, l.pos)
			if !l.field(quote) {
				return false
			}
			start = l.pos
		case formatted && c == '}':
			return false
		default:
			l.pos++
		}
	}
	return false
}

func (l *pythonLexer) text(start, end int) {
	if end > start {
		l.out.Strings = append(l.out.Strings, [2]int{start, end})
	}
}

// field reads one replacement field, from its opening brace through its
// closing brace, with any fields nested in its format spec.
func (l *pythonLexer) field(quote []byte) bool {
	if l.nesting++; l.nesting > pythonMaxNesting {
		return false
	}
	defer func() { l.nesting-- }()
	l.pos++
	if !l.code(true) {
		return false
	}
	if l.at(0) == ':' {
		l.pos++
		start := l.pos
		for l.pos < len(l.src) && l.src[l.pos] != '}' {
			if bytes.HasPrefix(l.src[l.pos:], quote) {
				return false
			}
			if l.src[l.pos] != '{' {
				l.pos++
				continue
			}
			l.text(start, l.pos)
			if !l.field(quote) {
				return false
			}
			start = l.pos
		}
		l.text(start, l.pos)
	}
	if l.at(0) != '}' {
		return false
	}
	l.pos++
	return true
}
