package extractor

import (
	"bytes"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// The pinned grammar supplies the function boundaries and the syntax errors.
// The tokens are read here from the authored bytes: blanks, comments and line
// breaks are layout, every other byte is kept, and a construct this reader
// cannot follow withholds the function.
const bashFingerprintQuery = `
[(ERROR) (MISSING)] @invalid
(function_definition name: (word) @name) @function
`

type bashRegion struct{ def, name tsengine.Node }

type bashFacts struct {
	src     []byte
	ranges  core.SourceIndex
	regions map[uint32]bashRegion
}

func readBashFacts(p *tsengine.Parser, tree *tsengine.Tree, src []byte) *bashFacts {
	// A carriage return is a word character to bash, so CRLF text is not read.
	if !utf8.Valid(src) || bytes.ContainsAny(src, "\r\x00") {
		return nil
	}
	q, ok := p.Cached("bash-fingerprints").(*tsengine.Query)
	if !ok {
		var err error
		if q, err = p.CompileQuery(bashFingerprintQuery); err != nil {
			return nil
		}
		p.SetCached("bash-fingerprints", q)
	}
	matches, err := q.Run(tree)
	if err != nil {
		return nil
	}
	out := &bashFacts{src: src, ranges: core.NewSourceIndex(src), regions: map[uint32]bashRegion{}}
	for _, match := range matches {
		var region bashRegion
		for _, capture := range match.Captures {
			switch capture.Name {
			case "invalid":
				return nil
			case "function":
				region.def = capture.Node
			case "name":
				region.name = capture.Node
			}
		}
		out.regions[region.def.StartByte] = region
	}
	return out
}

func (f *bashFacts) fingerprint(def *tsDef) NodeFingerprint {
	if f == nil || def.kind != "BashFunction" {
		return NodeFingerprint{Withheld: WithheldNoExactNode}
	}
	// The grammar may miss a function or run it into the next one.
	region, ok := f.regions[def.start]
	if def.unproven || !ok || region.def.EndByte != def.end {
		return NodeFingerprint{Withheld: WithheldUnreadShell}
	}
	start, end := int(region.def.StartByte), int(region.def.EndByte)
	if !f.standsAlone(start, end) {
		return NodeFingerprint{Withheld: WithheldUnreadShell}
	}
	toks, ok := scanBashTokens(f.src[start:end])
	brace, name := -1, -1
	nameText := region.name.Text(f.src)
	for i, t := range toks {
		if name < 0 && t.kind == "word" && t.text == nameText && (t.text != "function" || i > 0) {
			name = i
		}
		if name >= 0 && i > name && t.kind == "word" && t.text == "{" {
			brace = i
			break
		}
	}
	rng, ranged := f.ranges.Range(start, end)
	if !ok || !ranged || brace < 0 {
		return NodeFingerprint{Withheld: WithheldUnreadShell}
	}
	sig, body := toks[:brace], toks[brace:]
	return NodeFingerprint{
		Body: encodeTokens(body), BodyTokenCount: len(body),
		Signature: encodeTokens(sig), SignatureShape: maskDeclaredName(sig, name, func(goToken) bool { return false }),
		Context: encodeTokens([]goToken{{kind: "bash-context-v1"}}), Node: &rng,
	}
}

// standsAlone reports that nothing else on the node's first and last lines can
// belong to it: no heredoc is opened before it and nothing but a separator or
// a comment follows it, so a redirection the grammar left out is not missed.
func (f *bashFacts) standsAlone(start, end int) bool {
	line := f.src[bytes.LastIndexByte(f.src[:start], '\n')+1 : start]
	if bytes.Contains(line, []byte("<<")) {
		return false
	}
	rest := bytes.TrimLeft(f.src[end:], " \t")
	return len(rest) == 0 || rest[0] == '\n' || rest[0] == ';' || rest[0] == '#'
}

// Longest spellings first.
var bashOperators = []string{
	";;&", "&>>", "<<<", "<<-", ";;", ";&", "&&", "&>", "||", "|&", "<<", "<&", "<>", ">>", ">&", ">|",
	";", "&", "|", "<", ">", "(", ")",
}

type bashHeredoc struct {
	delimiter       string
	tabbed, literal bool
}

type bashScanner struct {
	src      []byte
	out      []goToken
	heredocs []bashHeredoc
}

// scanBashTokens reads words and operators. A line break and ";" read as one
// separator, dropped where bash needs none.
func scanBashTokens(src []byte) ([]goToken, bool) {
	s := &bashScanner{src: src}
	var word []byte
	blank, verbatimBlanks := true, false
	heredoc := "" // the heredoc operator that waits for its delimiter
	// arrays holds, for each open "(", whether it opens an array literal,
	// where a line break is a blank.
	var arrays []bool
	outer := 0 // the token count when the outermost open array began
	flush := func() bool {
		if len(word) == 0 {
			return true
		}
		text := string(word)
		word = word[:0]
		switch {
		case heredoc != "":
			delimiter := strings.NewReplacer(`'`, "", `"`, "", `\`, "").Replace(text)
			if delimiter == "" || strings.ContainsAny(delimiter, "$`") {
				return false
			}
			s.heredocs = append(s.heredocs, bashHeredoc{delimiter, heredoc == "<<-", delimiter != text})
			heredoc = ""
		case text == "{":
			// "f()" with "{" on the next line.
			if n := len(s.out); n >= 3 && s.out[n-1].kind == "separator" && s.emptyParens(n-1) {
				s.trim()
			}
		case text == "=~":
			verbatimBlanks = true // blanks are part of a regular expression
		case text == "]]":
			verbatimBlanks = false
		}
		s.out = append(s.out, goToken{"word", text})
		return true
	}
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == '\\' && i+1 < len(src) && src[i+1] == '\n':
			// A continuation joins what it splits. Inside an operator or after
			// "$" that would change the token read, so it is not followed.
			if i > 0 && strings.IndexByte(";&|<>()$", src[i-1]) >= 0 {
				return nil, false
			}
			i += 2
		case c == ' ' || c == '\t':
			if !flush() {
				return nil, false
			}
			if verbatimBlanks {
				s.out = append(s.out, goToken{"blank", string(c)})
			}
			blank = true
			i++
		case c == '\n':
			if !flush() || heredoc != "" {
				return nil, false
			}
			if slices.Contains(arrays, true) {
				// A heredoc body would start here, and a "case" pattern's ")"
				// would lose count of the parentheses.
				if len(s.heredocs) > 0 || slices.ContainsFunc(s.out[outer:], func(t goToken) bool { return t.text == "case" }) {
					return nil, false
				}
				if arrays[len(arrays)-1] {
					blank = true
					i++
					continue
				}
			}
			s.separate()
			next, ok := s.bodies(i + 1)
			if !ok {
				return nil, false
			}
			i, blank = next, true
		case c == '#' && len(word) == 0:
			// "$(a)#" is one word and "(a) #" a comment. Glued, neither is taken.
			if verbatimBlanks || !blank && s.closed() {
				return nil, false
			}
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case c == '(' && i+1 < len(src) && src[i+1] == '(':
			// Arithmetic, or two subshells: kept as written.
			end, ok := bashClose(src, i, '(', ')', true)
			if !ok || src[end-2] != ')' || !flush() || verbatimBlanks {
				return nil, false
			}
			s.out = append(s.out, goToken{"arithmetic", string(src[i:end])})
			i, blank = end, false
		case strings.IndexByte(";&|<>()", c) >= 0:
			op := ""
			for _, candidate := range bashOperators {
				if bytes.HasPrefix(src[i:], []byte(candidate)) {
					op = candidate
					break
				}
			}
			var before byte
			if !blank && i > 0 {
				before = src[i-1]
			}
			// "@(a|b)" and its kin are patterns where blanks count.
			if op == "(" && before != 0 && strings.IndexByte("?*+@!", before) >= 0 {
				return nil, false
			}
			digits := len(word) > 0 && (strings.Trim(string(word), "0123456789") == "" || word[0] == '{')
			// A regular expression is not shell text, so its operators are not read.
			if !flush() || heredoc != "" || verbatimBlanks {
				return nil, false
			}
			kind := "operator"
			switch {
			case (op[0] == '<' || op[0] == '>') && digits: // "2>x" is not "2 >x"
				kind = "joined"
			case (op == "<" || op == ">") && before != 0 && i+1 < len(src) && src[i+1] == '(':
				kind = "joined" // "a<(b)" is one word and "a <(b)" two
			case op == "(" && (before == '=' || before == '$' || before == '<' || before == '>'):
				kind = "joined"
			}
			switch {
			case op == "(":
				if !slices.Contains(arrays, true) {
					outer = len(s.out)
				}
				arrays = append(arrays, before == '=')
			case op == ")" && len(arrays) > 0:
				arrays = arrays[:len(arrays)-1]
			}
			if op == ";" {
				s.separate()
			} else {
				if op == ")" || op == ";;" || op == ";&" || op == ";;&" {
					s.trim()
				}
				s.out = append(s.out, goToken{kind, op})
			}
			if op == "<<" || op == "<<-" {
				heredoc = op
			}
			i += len(op)
			blank = false
		default:
			end, ok := i+1, true
			switch {
			case c == '\\':
				end = min(i+2, len(src))
			case c == '\'' || c == '"' || c == '`':
				end, ok = bashQuoted(src, i)
			case c == '$' && i+1 < len(src) && src[i+1] == '\'':
				end, ok = bashEscaped(src, i+1, '\'')
			case c == '$' && i+1 < len(src) && src[i+1] == '{':
				end, ok = bashClose(src, i+1, '{', '}', false)
			}
			if !ok {
				return nil, false
			}
			if len(word) == 0 && !blank && s.closed() {
				s.out = append(s.out, goToken{kind: "glued"}) // "$(a)b" is not "$(a) b"
			}
			word = append(word, src[i:end]...)
			i, blank = end, false
		}
	}
	if !flush() || heredoc != "" || len(s.heredocs) != 0 {
		return nil, false
	}
	return s.out, true
}

// separate records a command separator unless the last token already ends the
// command or opens a list.
func (s *bashScanner) separate() {
	n := len(s.out)
	if n == 0 {
		return
	}
	switch last := s.out[n-1]; last.kind {
	case "separator", "heredoc":
		return
	case "operator", "joined":
		switch last.text {
		case "&", "&&", "||", "|", "|&", "(", ";;", ";&", ";;&":
			return
		}
	case "word":
		switch last.text {
		case "{", "then", "do", "else":
			if s.commandPosition(n-1) || last.text == "{" && s.emptyParens(n-1) {
				return
			}
		case "in":
			if n >= 3 && s.out[n-3].text == "case" && s.commandPosition(n-3) {
				return
			}
		}
	}
	s.out = append(s.out, goToken{kind: "separator"})
}

// closed reports that the last token ends with ")".
func (s *bashScanner) closed() bool {
	n := len(s.out)
	return n > 0 && (s.out[n-1].kind == "arithmetic" || s.out[n-1].text == ")" && s.out[n-1].kind != "word")
}

// emptyParens reports that the "()" of a function header ends before i.
func (s *bashScanner) emptyParens(i int) bool {
	return i >= 2 && s.out[i-1] == goToken{"operator", ")"} && s.out[i-2] == goToken{"operator", "("}
}

// commandPosition reports that the word at i certainly starts a command, so a
// reserved word there is one. Anything less keeps the separator after it.
func (s *bashScanner) commandPosition(i int) bool {
	if i == 0 {
		return true
	}
	switch prev := s.out[i-1]; prev.kind {
	case "separator", "heredoc":
		return true
	case "operator":
		switch prev.text {
		case "&", "&&", "||", "|", "|&", "(":
			return true
		}
	case "word":
		switch prev.text {
		case "{":
			return s.emptyParens(i-1) || s.commandPosition(i-1)
		case "then", "do", "else":
			return s.commandPosition(i - 1)
		}
	}
	return false
}

func (s *bashScanner) trim() {
	if n := len(s.out); n > 0 && s.out[n-1].kind == "separator" {
		s.out = s.out[:n-1]
	}
}

// bodies reads the waiting heredoc bodies from at.
func (s *bashScanner) bodies(at int) (int, bool) {
	for _, doc := range s.heredocs {
		var body []byte
		for {
			if at >= len(s.src) {
				return 0, false
			}
			line, next := s.src[at:], len(s.src)
			if end := bytes.IndexByte(line, '\n'); end >= 0 {
				line, next = line[:end], at+end+1
			}
			at = next
			if doc.tabbed {
				line = bytes.TrimLeft(line, "\t")
			}
			if string(line) == doc.delimiter {
				break
			}
			// A continued line can hide the delimiter.
			if !doc.literal && bytes.HasSuffix(line, []byte(`\`)) {
				return 0, false
			}
			body = append(append(body, line...), '\n')
		}
		s.out = append(s.out, goToken{"heredoc", string(body)})
	}
	s.heredocs = s.heredocs[:0]
	return at, true
}

// bashQuoted returns the offset after the quoted text that opens at i.
func bashQuoted(src []byte, i int) (int, bool) {
	switch src[i] {
	case '\'':
		if n := bytes.IndexByte(src[i+1:], '\''); n >= 0 {
			return i + n + 2, true
		}
		return 0, false
	case '`':
		return bashEscaped(src, i, '`')
	}
	for j := i + 1; j < len(src); {
		ok := true
		switch {
		case src[j] == '\\':
			j += 2
		case src[j] == '"':
			return j + 1, true
		case src[j] == '`':
			j, ok = bashEscaped(src, j, '`')
		case src[j] == '$' && j+1 < len(src) && src[j+1] == '(':
			j, ok = bashClose(src, j+1, '(', ')', false)
		case src[j] == '$' && j+1 < len(src) && src[j+1] == '{':
			open := j
			j, ok = bashClose(src, j+1, '{', '}', false)
			// A single quote in a quoted expansion is sometimes literal.
			ok = ok && bytes.IndexByte(src[open:j], '\'') < 0
		default:
			j++
		}
		if !ok {
			return 0, false
		}
	}
	return 0, false
}

func bashEscaped(src []byte, i int, quote byte) (int, bool) {
	for j := i + 1; j < len(src); j++ {
		switch src[j] {
		case '\\':
			j++
		case quote:
			return j + 1, true
		}
	}
	return 0, false
}

// bashClose returns the offset after the bracket that closes the one at i.
// Outside arithmetic, a comment, a heredoc or a case statement can hold a
// bracket that closes nothing, so none of them is followed.
func bashClose(src []byte, i int, open, shut byte, arithmetic bool) (int, bool) {
	depth := 0
	for j := i; j < len(src); {
		ok := true
		switch c := src[j]; {
		case c == '\\':
			j += 2
		case c == '\'' || c == '"' || c == '`':
			j, ok = bashQuoted(src, j)
		case c == '$' && j+1 < len(src) && src[j+1] == '{' && open != '{':
			j, ok = bashClose(src, j+1, '{', '}', false)
		case c == '$' && j+1 < len(src) && src[j+1] == '(' && open != '(':
			j, ok = bashClose(src, j+1, '(', ')', false)
		case open == '{' && c == '{' && depth > 0 && (src[j-1] != '$' || src[j-2] == '$'):
			return 0, false
		case c == open:
			depth++
			j++
		case c == shut:
			depth--
			j++
			if depth == 0 {
				return j, true
			}
		case open == '(' && !arithmetic && (c == '#' && strings.IndexByte(" \t\n;(", src[j-1]) >= 0 ||
			bytes.HasPrefix(src[j:], []byte("<<")) && !bytes.HasPrefix(src[j:], []byte("<<<")) && src[j-1] != '<' ||
			bytes.HasPrefix(src[j:], []byte("case")) && strings.IndexByte(" \t\n;(", src[j-1]) >= 0):
			return 0, false
		default:
			j++
		}
		if !ok {
			return 0, false
		}
	}
	return 0, false
}
