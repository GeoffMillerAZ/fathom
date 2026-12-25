package view

import (
	"bytes"
	"path"
	"slices"
	"strings"
)

// classHole stands for a part of a script value that is known at run time.
const classHole = BuiltName

// scriptToken is a name, a string or one punctuation byte. A string holds its
// text, with classHole for each substitution of a template.
type scriptToken struct {
	kind byte // 'w' name, 's' string, else the punctuation byte
	text string
	line int
}

// scriptTokens reads the tokens of src from i. The code of each template
// substitution goes to inner, since it may set classes of its own.
func scriptTokens(src []byte, line int, inner *[][]scriptToken) []scriptToken {
	var out []scriptToken
	i, counted := 0, 0
	lineAt := func(i int) int {
		line += bytes.Count(src[counted:i], []byte{'\n'})
		counted = i
		return line
	}
	last := func() bool {
		if len(out) == 0 {
			return true
		}
		t := out[len(out)-1]
		return t.text == "return" || (t.kind != 'w' && t.kind != 's' && t.kind != ')' && t.kind != ']')
	}
	for i = cssBlank(src, 0); i < len(src); i = cssBlank(src, i) {
		c, end := src[i], i+1
		switch {
		case bytes.HasPrefix(src[i:], []byte("//")):
			if n := bytes.IndexByte(src[i:], '\n'); n >= 0 {
				i += n
			} else {
				i = len(src)
			}
			continue
		case c == '"' || c == '\'':
			end = quoted(src, i)
			text := string(src[i+1 : end])
			text = strings.TrimSuffix(text, string(c))
			out = append(out, scriptToken{'s', text, lineAt(i)})
		case c == '`':
			at := lineAt(i)
			var text strings.Builder
			for end < len(src) && src[end] != '`' {
				switch {
				case src[end] == '\\':
					end += 2
				case bytes.HasPrefix(src[end:], []byte("${")):
					stop := scriptBrace(src, end+2)
					*inner = append(*inner, scriptTokens(src[end+2:stop], lineAt(end), inner))
					text.WriteString(classHole)
					end = stop + 1
				default:
					text.WriteByte(src[end])
					end++
				}
			}
			end = min(end+1, len(src))
			out = append(out, scriptToken{'s', text.String(), at})
		case c == '/' && last():
			end = scriptRegexp(src, i)
			out = append(out, scriptToken{'w', "", lineAt(i)})
		case cssNameByte(c) && c != '-' || c == '$':
			for end < len(src) && (cssNameByte(src[end]) && src[end] != '-' || src[end] == '$') {
				end++
			}
			out = append(out, scriptToken{'w', string(src[i:end]), lineAt(i)})
		default:
			out = append(out, scriptToken{c, string(c), lineAt(i)})
		}
		i = end
	}
	return out
}

// scriptBrace is the brace that closes a substitution opened before i.
func scriptBrace(src []byte, i int) int {
	for depth := 0; i < len(src); i++ {
		switch src[i] {
		case '"', '\'', '`':
			i = quoted(src, i) - 1
		case '{':
			depth++
		case '}':
			if depth == 0 {
				return i
			}
			depth--
		}
	}
	return len(src)
}

// scriptExpression splits the expression that starts at i into its top-level
// comma-separated parts.
func scriptExpression(tokens []scriptToken, i int) [][]scriptToken {
	var parts [][]scriptToken
	start, depth := i, 0
	for ; i < len(tokens); i++ {
		if depth == 0 && i > start && scriptBreak(tokens[i-1], tokens[i]) {
			break
		}
		switch tokens[i].kind {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, tokens[start:i])
				start = i + 1
			}
		case ';':
			if depth == 0 {
				return append(parts, tokens[start:i])
			}
		}
		if depth < 0 {
			break
		}
	}
	return append(parts, tokens[start:min(i, len(tokens))])
}

// scriptBreak reports a line end where JavaScript inserts a semicolon: the
// line before can end a statement and the next token cannot continue it.
func scriptBreak(before, next scriptToken) bool {
	ends := before.kind == 'w' || before.kind == 's' || before.kind == ')' || before.kind == ']' || before.kind == '}'
	return ends && next.line > before.line && (next.kind == 'w' || next.kind == 's' || next.kind == '{')
}

// scriptShorthand reports that the name at i is a shorthand property of an
// object. A destructuring pattern reads the name and is none.
func scriptShorthand(tokens []scriptToken, i int) bool {
	kind := func(i int) byte {
		if i >= 0 && i < len(tokens) {
			return tokens[i].kind
		}
		return 0
	}
	if next := kind(i + 1); next != ',' && next != '}' {
		return false
	}
	open, depth := i-1, 0
	for ; open >= 0; open-- {
		if c := kind(open); c == ')' || c == ']' || c == '}' {
			depth++
		} else if c == '(' || c == '[' || c == '{' {
			if depth == 0 {
				break
			}
			depth--
		}
	}
	if kind(open) != '{' || (kind(i-1) != '{' && kind(i-1) != ',') {
		return false
	}
	for end := i + 1; end < len(tokens); end++ {
		if c := kind(end); c == '(' || c == '[' || c == '{' {
			depth++
		} else if c == ')' || c == ']' || c == '}' {
			if depth == 0 {
				return kind(end+1) != '='
			}
			depth--
		}
	}
	return true
}

// scriptValue is the text of a concatenation, with classHole for each operand
// that is not a string.
func scriptValue(part []scriptToken) string {
	var b strings.Builder
	start, depth := 0, 0
	for i := 0; i <= len(part); i++ {
		if i < len(part) {
			switch part[i].kind {
			case '(', '[', '{':
				depth++
			case ')', ']', '}':
				depth--
			}
			if part[i].kind != '+' || depth != 0 {
				continue
			}
		}
		if i-start == 1 && part[start].kind == 's' {
			b.WriteString(part[start].text)
		} else if i > start {
			b.WriteString(classHole)
		}
		start = i + 1
	}
	return b.String()
}

// names records the classes of a value that lists class names.
func (t *classTree) names(file, value string, line int) {
	for _, word := range htmlList(value) {
		if i := strings.Index(word, classHole); i >= 0 {
			t.build(file, line, classBuilt{word[:i], word[strings.LastIndex(word, classHole)+1:]})
		} else {
			first(t.uses, file, word, line)
		}
	}
}

// selector records the classes of a selector string.
func (t *classTree) selector(file, value string, line int) {
	cssSelectors([]byte(value), func(name string, off int) {
		if end := cssName([]byte(value), off+1); end >= len(value) || value[end] != classHole[0] {
			first(t.uses, file, name, line)
		}
	})
	parts := strings.Split(value, classHole)
	for i := range len(parts) - 1 {
		before, after := parts[i], parts[i+1]
		start := len(before)
		for start > 0 && cssNameByte(before[start-1]) {
			start--
		}
		end := cssName([]byte(after), 0)
		switch {
		case start > 0 && before[start-1] == '.':
			t.build(file, line, classBuilt{before[start:], after[:end]})
		// A hole in an id or an attribute value builds no class.
		case start > 0 && before[start-1] == '#':
		case strings.LastIndexByte(before, '[') > strings.LastIndexByte(before, ']'):
		default:
			t.build(file, line, classBuilt{suffix: after[:end]})
		}
	}
}

// markup records the class attributes that a string of HTML holds.
func (t *classTree) markup(file, value string, line int) {
	for rest := value; ; {
		i := strings.Index(rest, "class=")
		if i < 0 {
			return
		}
		rest = strings.TrimPrefix(rest[i+len("class="):], `\`)
		if rest == "" {
			t.build(file, line, classBuilt{})
			return
		}
		stop := htmlSpace + ">"
		if rest[0] == '"' || rest[0] == '\'' {
			stop, rest = rest[:1]+`\`, rest[1:]
		}
		end := strings.IndexAny(rest, stop)
		if end < 0 {
			// The string ends inside the value, so more is added to it.
			end = len(rest)
			t.names(file, rest+classHole, line)
		} else {
			t.names(file, rest[:end], line)
		}
		rest = rest[end:]
	}
}

// script records the classes a script uses, sets or builds.
func (t *classTree) script(file string, src []byte, line int) {
	var inner [][]scriptToken
	tokens := scriptTokens(src, line, &inner)
	config := strings.Contains(path.Base(file), ".config.")
	for _, list := range append([][]scriptToken{tokens}, inner...) {
		at := func(i int) scriptToken {
			if i >= 0 && i < len(list) {
				return list[i]
			}
			return scriptToken{}
		}
		// assigned records the value written to the class name that ends before j.
		assigned := func(i, j int) {
			key := at(i-1).kind == '{' || at(i-1).kind == ','
			property := at(i-1).kind == '.'
			if at(i-1).kind == '[' && at(j).kind == ']' {
				property, j = true, j+1
				key = at(i-2).kind == '{' || at(i-2).kind == ','
			}
			for k := at(j).kind; k == '+' || k == '|' || k == '&' || k == '?'; k = at(j).kind {
				j++
			}
			if at(j).kind == '=' && at(j+1).kind != '=' && property || at(j).kind == ':' && key {
				t.names(file, scriptValue(scriptExpression(list, j+1)[0]), at(i).line)
			}
		}
		for i, token := range list {
			if token.kind == 's' {
				if token.text == "className" {
					assigned(i, i+1)
				}
				t.markup(file, token.text, token.line)
				from := at(i-1).text == "from" || at(i-1).text == "import" ||
					(at(i-1).kind == '(' && (at(i-2).text == "import" || at(i-2).text == "require"))
				if from && !config && !strings.HasPrefix(token.text, ".") && !strings.HasPrefix(token.text, "/") {
					t.external = true
				}
				continue
			}
			if token.kind != 'w' {
				continue
			}
			value := func(part []scriptToken) { t.names(file, scriptValue(part), token.line) }
			call := at(i+1).kind == '('
			switch token.text {
			case "classList":
				method := at(i + 2).text
				switch {
				case at(i+1).kind == '.' && (method == "length" || method == "item"):
				case at(i+1).kind != '.' || at(i+3).kind != '(' ||
					!slices.Contains([]string{"add", "remove", "toggle", "contains", "replace"}, method):
					t.build(file, token.line, classBuilt{})
				default:
					args := scriptExpression(list, i+4)
					if method == "toggle" || method == "contains" {
						args = args[:1]
					}
					for _, arg := range args {
						value(arg)
					}
				}
			case "className":
				if scriptShorthand(list, i) {
					t.build(file, token.line, classBuilt{})
				}
				assigned(i, i+1)
			case "setAttribute":
				if !call {
					break
				}
				if args := scriptExpression(list, i+2); len(args) > 1 {
					switch name := scriptValue(args[0]); {
					case strings.EqualFold(name, "class"):
						value(args[1])
					case strings.Contains(name, classHole):
						t.build(file, token.line, classBuilt{})
					}
				}
			case "getElementsByClassName":
				if call {
					value(scriptExpression(list, i+2)[0])
				}
			case "querySelector", "querySelectorAll", "closest", "matches":
				if call {
					t.selector(file, scriptValue(scriptExpression(list, i+2)[0]), token.line)
				}
			}
		}
	}
}
