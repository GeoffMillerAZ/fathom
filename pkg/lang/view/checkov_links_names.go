package view

import (
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// pyToken matches one token of Python. The groups are a comment, a string, a
// word, an augmented assignment or comparison, and any other character.
var pyToken = regexp.MustCompile(`(#[^\n]*)|((?i:[rbuf]{0,2})(?s:"""(?:\\.|[^\\])*?"""|'''(?:\\.|[^\\])*?''')|(?i:[rbuf]{0,2})(?:"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'))|([\p{L}\p{N}_]+)|([-+*/%&|^@<>=!:]=)|([^ \t\r\f])`)

var checkovTypeAttr = regexp.MustCompile(`^supported_(resources?|entities|kind|provider|data)$`)

type pyTok struct {
	text string
	line int
	str  bool
	// top says the token starts a line that is outside every bracket.
	top bool
}

// pyTokens splits src. A line break outside brackets is the token "\n".
func pyTokens(src []byte) []pyTok {
	var out []pyTok
	line, depth, last := 1, 0, 0
	for _, m := range pyToken.FindAllSubmatchIndex(src, -1) {
		text := string(src[m[0]:m[1]])
		if text == "\n" {
			if depth == 0 {
				out = append(out, pyTok{text: text, line: line})
			}
			line++
			last = m[1]
			continue
		}
		if m[2] < 0 {
			switch text {
			case "(", "[", "{":
				depth++
			case ")", "]", "}":
				depth--
			}
			top := m[0] == last && (depth == 0 || depth == 1 && strings.ContainsAny(text, "([{"))
			out = append(out, pyTok{text: text, line: line, str: m[4] >= 0, top: top})
		}
		line += strings.Count(text, "\n")
	}
	return append(out, pyTok{text: "\n", line: line})
}

// checkovNamedTypes is the types of a Python check that names them by a list
// bound once at module level of its own file. It returns nothing where the
// name has any use other than a read, so that the check stays unknown.
func checkovNamedTypes(src []byte, check lang.Symbol) []lang.Reference {
	toks := pyTokens(src)
	at := func(i int) string {
		if i < 0 || i >= len(toks) || toks[i].str {
			return ""
		}
		return toks[i].text
	}
	name := ""
	for i, tok := range toks {
		if tok.line < check.Line || tok.line > check.EndLine || !checkovTypeAttr.MatchString(at(i)) || at(i+1) != "=" {
			continue
		}
		switch value := at(i + 2); {
		case value == at(i) || value == name:
		case name == "" && slices.Contains([]string{"\n", ",", ")"}, at(i+3)):
			name = value
		default:
			return nil
		}
	}
	if name == "" {
		return nil
	}
	var refs []lang.Reference
	bound := false
	for i := range toks {
		word := at(i)
		switch {
		case toks[i].str:
			// An f-string runs the code it holds.
			prefix, _, _ := strings.Cut(strings.ReplaceAll(toks[i].text, "'", `"`), `"`)
			if strings.ContainsAny(prefix, "fF") && (strings.Contains(toks[i].text, name) || strings.Contains(toks[i].text, "supported_")) {
				return nil
			}
		case slices.Contains([]string{"globals", "locals", "vars", "exec", "eval", "setattr"}, word), word == "import" && at(i+1) == "*":
			return nil
		case checkovTypeAttr.MatchString(word):
			// The list is also reached by the attribute that holds it. Only
			// its binding and its hand to the base are reads.
			target := at(i-1) != "." && at(i+1) == "="
			value := at(i-1) == "=" && at(i-2) == word
			if !target && !value {
				return nil
			}
		case word != name:
		case at(i-1) == "=" && checkovTypeAttr.MatchString(at(i-2)):
		case at(i-1) == "in" && slices.Contains([]string{"\n", ":", ")", "]", "}"}, at(i+1)):
		case !bound && toks[i].top && at(i+1) == "=":
			if refs = pyStringList(toks[i+2:]); refs == nil {
				return nil
			}
			bound = true
		default:
			return nil
		}
	}
	for i := range refs {
		refs[i].From, refs[i].Edge = check.Key, "call"
	}
	return refs
}

// pyStringList reads a list or a tuple of plain strings that ends its line.
func pyStringList(toks []pyTok) []lang.Reference {
	closer := map[string]string{"[": "]", "(": ")"}[toks[0].text]
	var out []lang.Reference
	commas := 0
	for i := 1; closer != "" && i < len(toks); i++ {
		tok := toks[i]
		switch {
		case tok.str:
			body := strings.TrimLeft(tok.text, "rRuU")
			if len(body) < 2 || body[0] != body[len(body)-1] || strings.ContainsAny(body, "\\\n") || len(out) != commas {
				return nil
			}
			out = append(out, lang.Reference{Raw: body[1 : len(body)-1], Line: tok.line})
		case tok.text == "," && len(out) == commas+1:
			commas++
		case tok.text == closer:
			// One string in parentheses is not a tuple.
			if i+1 < len(toks) && toks[i+1].text == "\n" && (closer == "]" || commas > 0) {
				return out
			}
			return nil
		default:
			return nil
		}
	}
	return nil
}
