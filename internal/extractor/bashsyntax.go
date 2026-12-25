package extractor

// The pinned grammar rejects valid shell and accepts invalid shell, so the
// bash syntax verdict is read here from the authored bytes: the command
// grammar of bash, without extglob. A shape this reader cannot decide is
// unknown, never clean.

import (
	"bytes"
	"slices"
	"strings"
)

const (
	bashMaxDepth = 400
	// bashMaxWork bounds the bytes read again after a "((" that turns out to
	// open two subshells.
	bashMaxWork = 8
)

// BashSyntax is the syntax report of a shell script. The reason is set, and
// the report is the zero report, when the script could not be decided.
func BashSyntax(src []byte) (SyntaxReport, string) {
	return bashSyntaxVerdict(src)
}

type bashHalt struct {
	at      int
	unknown string
}

type bashHere struct {
	delim        string
	tabs, quoted bool
}

type bashParser struct {
	src   []byte
	pos   int
	depth int
	work  int
	subs  int // open command substitutions
	heres []bashHere
	doubt int // open "$((" read as a substitution
	// funcs are the function definitions read, by start byte: a rewound read
	// records the same definition again.
	funcs map[int]bashDefinition
	// comments are the start bytes of the comments read.
	comments map[int]bool
}

// bashDefinition is the byte offsets of one function definition.
type bashDefinition struct{ start, name, nameEnd, body, end int }

func bashSyntaxVerdict(src []byte) (SyntaxReport, string) {
	if bytes.IndexByte(src, 0) >= 0 {
		return SyntaxReport{}, "nul-byte"
	}
	return newBashParser(src).script()
}

func newBashParser(src []byte) *bashParser {
	return &bashParser{src: src, work: bashMaxWork*len(src) + 1024, funcs: map[int]bashDefinition{}, comments: map[int]bool{}}
}

func (p *bashParser) script() (report SyntaxReport, unknown string) {
	src := p.src
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		halt, ok := r.(bashHalt)
		if !ok {
			panic(r)
		}
		if halt.unknown != "" {
			report, unknown = SyntaxReport{}, halt.unknown
			return
		}
		at := min(halt.at, len(src))
		line := 1 + bytes.Count(src[:at], []byte("\n"))
		column := at - bytes.LastIndexByte(src[:at], '\n')
		report = cleanSyntax()
		report.addError(line, column, line)
	}()
	p.list(true)
	if p.peek() != "" {
		p.fail()
	}
	return cleanSyntax(), ""
}

func (p *bashParser) fail() {
	if p.doubt > 0 {
		p.giveUp("double-parenthesis")
	}
	panic(bashHalt{at: p.pos})
}
func (p *bashParser) giveUp(why string) { panic(bashHalt{unknown: why}) }

func (p *bashParser) enter() {
	if p.depth++; p.depth > bashMaxDepth {
		p.giveUp("nesting-limit")
	}
}

func (p *bashParser) leave() { p.depth-- }

func (p *bashParser) at(i int) byte {
	if p.pos+i < len(p.src) {
		return p.src[p.pos+i]
	}
	return 0
}

func (p *bashParser) has(s string) bool {
	return len(p.src)-p.pos >= len(s) && string(p.src[p.pos:p.pos+len(s)]) == s
}

func (p *bashParser) continuation() bool { return p.at(0) == '\\' && p.at(1) == '\n' }

// blanks moves over spaces, tabs, line continuations and a comment.
func (p *bashParser) blanks() {
	for {
		switch {
		case p.at(0) == ' ' || p.at(0) == '\t':
			p.pos++
		case p.continuation():
			p.pos += 2
		case p.at(0) == '#':
			p.comments[p.pos] = true
			for p.pos < len(p.src) && p.src[p.pos] != '\n' {
				p.pos++
			}
		default:
			return
		}
	}
}

var bashSyntaxOps = []string{
	";;&", "<<<", "<<-", "&>>",
	";;", ";&", "&&", "||", "|&", "<<", ">>", "<&", ">&", "<>", ">|", "&>",
	";", "&", "|", "(", ")", "<", ">", "\n",
}

// peek is the next token: an operator, "word", or "" at the end.
func (p *bashParser) peek() string {
	p.blanks()
	if p.pos >= len(p.src) {
		return ""
	}
	if (p.at(0) == '<' || p.at(0) == '>') && p.at(1) == '(' {
		return "word"
	}
	for _, op := range bashSyntaxOps {
		if p.has(op) {
			if op != "\n" && p.pos+len(op)+1 < len(p.src) && p.src[p.pos+len(op)] == '\\' && p.src[p.pos+len(op)+1] == '\n' &&
				p.pos+len(op)+2 < len(p.src) && strings.IndexByte(";&|<>", p.src[p.pos+len(op)+2]) >= 0 {
				p.giveUp("split-operator")
			}
			return op
		}
	}
	return "word"
}

func (p *bashParser) take(op string) {
	p.pos += len(op)
	if op == "\n" {
		p.heredocs()
	}
}

func (p *bashParser) accept(op string) bool {
	if p.peek() != op {
		return false
	}
	p.take(op)
	return true
}

func (p *bashParser) expect(op string) {
	if !p.accept(op) {
		p.fail()
	}
}

func (p *bashParser) newlines() {
	for p.accept("\n") {
	}
}

// heredocs moves over the bodies that the line just ended opened. bash does
// not parse a body, and an unterminated one is a warning, not an error.
func (p *bashParser) heredocs() {
	pending := p.heres
	p.heres = nil
	for _, h := range pending {
		for p.pos < len(p.src) {
			end := bytes.IndexByte(p.src[p.pos:], '\n')
			if end < 0 {
				end = len(p.src) - p.pos
			}
			// An unquoted body joins a continued line with the next one.
			for !h.quoted && p.pos+end < len(p.src) && bashContinued(p.src[p.pos:p.pos+end]) {
				if next := bytes.IndexByte(p.src[p.pos+end+1:], '\n'); next >= 0 {
					end += next + 1
				} else {
					end = len(p.src) - p.pos
				}
			}
			line := strings.ReplaceAll(string(p.src[p.pos:p.pos+end]), "\\\n", "")
			if h.quoted {
				line = string(p.src[p.pos : p.pos+end])
			}
			trimmed := line
			if h.tabs {
				trimmed = strings.TrimLeft(line, "\t")
			}
			if trimmed == h.delim {
				p.pos = min(p.pos+end+1, len(p.src))
				break
			}
			if p.subs > 0 && strings.HasPrefix(trimmed, h.delim+")") {
				if end != len(line) {
					p.giveUp("heredoc-continued-end")
				}
				p.pos += len(line) - len(trimmed) + len(h.delim)
				break
			}
			p.pos = min(p.pos+end+1, len(p.src))
		}
	}
}

// bashContinued reports whether a line ends in a backslash that escapes its
// line break.
func bashContinued(line []byte) bool {
	return (len(line)-len(bytes.TrimRight(line, `\`)))%2 == 1
}

func bashMeta(c byte) bool { return strings.IndexByte(" \t\n;&|()<>", c) >= 0 }

// plain is the next word when it has no quoting or expansion, which is the
// only form a reserved word takes. It does not move past the word.
func (p *bashParser) plain() string {
	if p.peek() != "word" {
		return ""
	}
	i := p.pos
	for i < len(p.src) && !bashMeta(p.src[i]) {
		if p.src[i] == '\\' && i+1 < len(p.src) && p.src[i+1] == '\n' {
			// A continuation may end the word or split it.
			for i+1 < len(p.src) && p.src[i] == '\\' && p.src[i+1] == '\n' {
				i += 2
			}
			if i < len(p.src) && !bashMeta(p.src[i]) {
				p.splitWord()
				return ""
			}
			return strings.ReplaceAll(string(p.src[p.pos:i]), "\\\n", "")
		}
		if strings.IndexByte("'\"`$\\", p.src[i]) >= 0 {
			return ""
		}
		i++
	}
	return string(p.src[p.pos:i])
}

// splitWord gives up on a reserved word written over a line continuation.
func (p *bashParser) splitWord() {
	rest := p.src[p.pos:min(p.pos+64, len(p.src))]
	joined := strings.ReplaceAll(string(rest), "\\\n", "")
	if i := strings.IndexAny(joined, " \t\n;&|()<>"); i >= 0 {
		joined = joined[:i]
	}
	if slices.Contains(bashClosers, joined) || slices.Contains(bashOpeners, joined) {
		p.giveUp("split-word")
	}
}

func (p *bashParser) keyword(word string) bool {
	if p.plain() != word {
		return false
	}
	p.pos += len(word)
	return true
}

func (p *bashParser) need(word string) {
	if !p.keyword(word) {
		p.fail()
	}
}

var bashOpeners = []string{"!", "{", "[[", "if", "while", "until", "for", "select", "case", "function", "coproc", "time"}

var bashClosers = []string{"then", "elif", "else", "fi", "do", "done", "esac", "}", "in", "]]"}

// startsCommand reports whether the next token can begin a command.
func (p *bashParser) startsCommand() bool {
	switch p.peek() {
	case "(", "<", ">", "<<", ">>", "<<<", "<<-", "<&", ">&", "<>", ">|", "&>", "&>>":
		return true
	case "word":
		return !slices.Contains(bashClosers, p.plain())
	}
	return false
}

// list reads commands up to a token that cannot continue it. A compound list
// needs one command; the script and a substitution may be empty.
func (p *bashParser) list(mayBeEmpty bool) {
	p.enter()
	defer p.leave()
	p.newlines()
	if !p.startsCommand() {
		if !mayBeEmpty {
			p.fail()
		}
		return
	}
	for {
		p.andOr()
		switch op := p.peek(); op {
		case ";", "&", "\n":
			p.take(op)
		default:
			return
		}
		p.newlines()
		if !p.startsCommand() {
			return
		}
	}
}

func (p *bashParser) andOr() {
	for {
		p.pipeline()
		if !p.accept("&&") && !p.accept("||") {
			return
		}
		p.newlines()
	}
}

func (p *bashParser) pipeline() {
	prefixed := false
	for {
		if p.keyword("!") {
			prefixed = true
		} else if p.keyword("time") {
			prefixed = true
			if p.keyword("-p") {
				p.keyword("--")
			}
		} else {
			break
		}
	}
	if prefixed {
		switch p.peek() {
		case "", "\n", ";", "&":
			return
		}
	}
	for {
		p.command()
		if !p.accept("|") && !p.accept("|&") {
			return
		}
		p.newlines()
	}
}

func (p *bashParser) command() {
	p.enter()
	defer p.leave()
	if !p.startsCommand() {
		p.fail()
	}
	switch {
	case p.compound():
		p.redirects()
	case p.plain() == "function":
		def := bashDefinition{start: p.pos}
		p.keyword("function")
		def.name, def.nameEnd = p.functionWord()
		p.peek()
		def.body = p.pos
		if p.accept("(") {
			// "function f (cmd)" has a subshell body.
			if !p.accept(")") {
				p.list(false)
				p.expect(")")
				p.defined(def)
				return
			}
		}
		bashFunctionBody(p, def)
	case p.keyword("coproc"):
		p.coproc()
	case p.plain() == "!":
		p.fail()
	default:
		p.simple()
	}
}

func (p *bashParser) functionWord() (from, to int) {
	if p.peek() != "word" {
		p.fail()
	}
	from = p.pos
	p.word(false)
	return from, p.pos
}

// bashFunctionBody reads the compound command that is a function's body, of
// any form, and records the definition.
func bashFunctionBody(p *bashParser, def bashDefinition) {
	p.newlines()
	p.peek()
	def.body = p.pos
	if !p.compound() {
		p.fail()
	}
	p.defined(def)
}

// defined reads the redirections after a body and records the definition. It
// ends at the last byte of these, before any blank or comment.
func (p *bashParser) defined(def bashDefinition) {
	def.end = p.pos
	for p.redirect() {
		def.end = p.pos
	}
	p.funcs[def.start] = def
}

func (p *bashParser) coproc() {
	if p.compound() {
		p.redirects()
		return
	}
	if !p.startsCommand() {
		p.fail()
	}
	start := p.pos
	if p.peek() == "word" {
		p.word(false)
		if p.compound() {
			p.redirects()
			return
		}
	}
	p.pos = start
	p.simple()
}

// compound reads one compound command when the next token opens one.
func (p *bashParser) compound() bool {
	p.enter()
	defer p.leave()
	if p.peek() == "(" {
		if p.at(1) == '(' && p.arithmetic(1) {
			return true
		}
		p.take("(")
		p.list(false)
		p.expect(")")
		return true
	}
	switch p.plain() {
	case "{":
		p.pos++
		p.list(false)
		p.need("}")
	case "[[":
		p.pos += 2
		p.condition()
		p.newlines()
		p.need("]]")
	case "if":
		p.pos += 2
		p.ifClauses()
	case "while", "until":
		p.pos += 5
		p.list(false)
		p.doGroup(false)
	case "for":
		p.pos += 3
		p.forClause(true)
	case "select":
		p.pos += 6
		p.forClause(false)
	case "case":
		p.pos += 4
		p.caseClause()
	default:
		return false
	}
	return true
}

func (p *bashParser) ifClauses() {
	for {
		p.list(false)
		p.need("then")
		p.list(false)
		if !p.keyword("elif") {
			break
		}
	}
	if p.keyword("else") {
		p.list(false)
	}
	p.need("fi")
}

func (p *bashParser) doGroup(braces bool) {
	closer := "done"
	if braces && p.keyword("{") {
		closer = "}"
	} else {
		p.need("do")
	}
	p.list(false)
	p.need(closer)
}

func (p *bashParser) forClause(arithmetic bool) {
	if p.peek() == "(" {
		if !arithmetic || p.at(1) != '(' {
			p.fail()
		}
		start := p.pos
		if !p.arithmetic(1) {
			p.fail()
		}
		if n := bytes.Count(p.src[start:p.pos], []byte(";")); n != 2 {
			if bytes.ContainsAny(p.src[start:p.pos], "'\"`$") {
				p.giveUp("arithmetic-for")
			}
			p.fail()
		}
		p.accept(";")
		p.newlines()
		p.doGroup(true)
		return
	}
	p.functionWord()
	p.newlines()
	switch {
	case p.keyword("in"):
		for p.peek() == "word" {
			p.word(false)
		}
		if !p.accept(";") {
			p.expect("\n")
		}
	default:
		p.accept(";")
	}
	p.newlines()
	p.doGroup(true)
}

func (p *bashParser) caseClause() {
	p.functionWord()
	p.newlines()
	p.need("in")
	for {
		p.newlines()
		if p.keyword("esac") {
			return
		}
		p.accept("(")
		for {
			p.functionWord()
			if !p.accept("|") {
				break
			}
		}
		p.expect(")")
		p.list(true)
		if !p.accept(";;") && !p.accept(";&") && !p.accept(";;&") {
			p.need("esac")
			return
		}
	}
}

var (
	bashUnary = strings.Fields("-a -b -c -d -e -f -g -h -k -p -r -s -t -u -w -x -G -L -N -O -S -v -R -o -z -n")
	bashBin   = strings.Fields("= == != =~ -eq -ne -lt -le -gt -ge -nt -ot -ef")
)

// condition reads the expression of "[[".
func (p *bashParser) condition() {
	p.enter()
	defer p.leave()
	for {
		p.term()
		p.newlines()
		if !p.accept("&&") && !p.accept("||") {
			return
		}
	}
}

func (p *bashParser) operand() {
	if p.peek() != "word" || p.plain() == "]]" {
		p.fail()
	}
	p.word(false)
}

func (p *bashParser) term() {
	p.enter()
	defer p.leave()
	p.newlines()
	if p.accept("(") {
		p.condition()
		p.expect(")")
		return
	}
	if p.keyword("!") {
		p.term()
		return
	}
	first := p.plain()
	p.operand()
	if slices.Contains(bashUnary, first) {
		p.operand()
		return
	}
	switch op := p.peek(); {
	case op == "<" || op == ">":
		p.take(op)
		p.operand()
	case op == "word" && slices.Contains(bashBin, p.plain()):
		operator := p.plain()
		p.pos += len(operator)
		switch operator {
		case "=~":
			p.regex()
		case "=", "==", "!=":
			p.blanks()
			p.pattern()
		default:
			p.operand()
		}
	case op == "\n", op == "word" && p.plain() != "]]":
		// bash skips a line break after every term but a lone word.
		p.fail()
	}
}

// pattern reads the right side of a pattern comparison, where bash reads
// extglob groups whether or not the option is set.
func (p *bashParser) pattern() {
	if p.pos >= len(p.src) || (bashMeta(p.at(0)) && !p.has("<(") && !p.has(">(")) {
		p.fail()
	}
	if p.plain() == "]]" {
		p.fail()
	}
	for {
		p.word(false)
		if p.at(0) != '(' || p.pos == 0 || strings.IndexByte("?*+@!", p.src[p.pos-1]) < 0 {
			return
		}
		p.group()
		if p.pos >= len(p.src) || bashMeta(p.at(0)) {
			return
		}
	}
}

// group reads a parenthesized part of a pattern or a regular expression.
func (p *bashParser) group() {
	depth := 0
	for p.pos < len(p.src) {
		switch c := p.at(0); c {
		case '(':
			depth++
			p.pos++
		case ')':
			p.pos++
			if depth--; depth == 0 {
				return
			}
		default:
			p.unit(false)
		}
	}
	p.fail()
}

func (p *bashParser) regex() {
	p.blanks()
	start := p.pos
	for p.pos < len(p.src) {
		c := p.at(0)
		if c == '(' {
			p.group()
			continue
		}
		if c == '|' && p.at(1) != '|' {
			p.pos++
			continue
		}
		if bashMeta(c) {
			break
		}
		p.unit(false)
	}
	if p.pos == start || string(p.src[start:p.pos]) == "]]" {
		p.fail()
	}
}

func bashName(s string) bool {
	for i := range len(s) {
		c := s[i]
		if c != '_' && (c|32 < 'a' || c|32 > 'z') && (i == 0 || c < '0' || c > '9') {
			return false
		}
	}
	return s != ""
}

// word reads one word. assign is true where an assignment may stand, and then
// a subscript may hold blanks and "=(" opens an array.
func (p *bashParser) word(assign bool) (assigned bool) {
	start := p.pos
	for p.pos < len(p.src) {
		c := p.at(0)
		if (c == '<' || c == '>') && p.at(1) == '(' {
			p.pos += 2
			p.substitution()
			continue
		}
		if bashMeta(c) {
			break
		}
		if assign && c == '[' && bashName(string(p.src[start:p.pos])) {
			p.subscript()
			continue
		}
		if assign && c == '=' && !assigned {
			name := strings.TrimSuffix(string(p.src[start:p.pos]), "+")
			if i := strings.IndexByte(name, '['); i > 0 && strings.HasSuffix(name, "]") {
				name = name[:i]
			}
			if bashName(name) {
				assigned = true
				p.pos++
				if p.at(0) == '(' {
					p.array()
				}
				continue
			}
		}
		p.unit(false)
	}
	if p.pos == start {
		p.fail()
	}
	return assigned
}

func (p *bashParser) subscript() {
	depth := 0
	for p.pos < len(p.src) {
		switch p.at(0) {
		case '[':
			depth++
			p.pos++
		case ']':
			p.pos++
			if depth--; depth == 0 {
				return
			}
		case '\n':
			p.giveUp("subscript-line-break")
		default:
			p.unit(false)
		}
	}
	p.fail()
}

func (p *bashParser) array() {
	p.pos++
	for {
		p.newlines()
		switch p.peek() {
		case ")":
			p.pos++
			return
		case "word":
			if p.at(0) == '[' {
				p.subscript()
				if p.pos >= len(p.src) || bashMeta(p.at(0)) {
					continue
				}
			}
			p.word(false)
		default:
			p.fail()
		}
	}
}

// unit reads one character of a word together with what it opens. quoted is
// true inside double quotes.
func (p *bashParser) unit(quoted bool) {
	switch c := p.at(0); c {
	case '\\':
		p.pos = min(p.pos+2, len(p.src))
	case '\'':
		if quoted {
			p.pos++
			return
		}
		p.single(false)
	case '"':
		p.pos++
		p.enter()
		for p.at(0) != '"' {
			if p.pos >= len(p.src) {
				p.fail()
			}
			p.unit(true)
		}
		p.pos++
		p.leave()
	case '`':
		p.pos++
		for p.at(0) != '`' {
			if p.pos >= len(p.src) {
				p.fail()
			}
			if p.at(0) == '\\' {
				p.pos++
			}
			p.pos++
		}
		p.pos++
	case '$':
		p.dollar(quoted)
	default:
		p.pos++
	}
}

// single reads a single-quoted string; escapes is true for $'...'.
func (p *bashParser) single(escapes bool) {
	p.pos++
	for p.pos < len(p.src) && p.src[p.pos] != '\'' {
		if escapes && p.src[p.pos] == '\\' {
			p.pos++
		}
		p.pos++
	}
	if p.pos >= len(p.src) {
		p.fail()
	}
	p.pos++
}

func (p *bashParser) dollar(quoted bool) {
	p.enter()
	defer p.leave()
	switch p.at(1) {
	case '(':
		p.pos++
		if p.at(1) == '(' && p.arithmetic(1) {
			return
		}
		p.pos++
		// "$((" that is no arithmetic may still be read by bash in a way this
		// reader does not follow, so a failure inside it is not a verdict.
		if p.at(0) == '(' {
			p.doubt++
			defer func() { p.doubt-- }()
		}
		p.substitution()
	case '{':
		p.pos += 2
		p.parameter()
	case '[':
		p.pos++
		p.subscript()
	case '\'':
		p.pos++
		if !quoted {
			p.single(true)
		}
	case '$':
		p.pos += 2
	default:
		p.pos++
	}
}

// substitution reads the commands of "$(", "<(" or ">(" and the ")".
func (p *bashParser) substitution() {
	outer := p.heres
	p.heres = nil
	p.subs++
	p.list(true)
	if p.peek() != ")" {
		p.fail()
	}
	if len(p.heres) > 0 {
		p.giveUp("heredoc-open-at-substitution-end")
	}
	p.pos++
	p.subs--
	p.heres = outer
}

// parameter reads the rest of "${". A "{" alone does not nest, and a quote
// quotes even inside double quotes.
func (p *bashParser) parameter() {
	if c := p.at(0); (c == ' ' || c == '\t' || c == '\n' || c == '|') && bytes.IndexByte(p.src[p.pos:], '}') >= 0 {
		p.giveUp("function-substitution")
	}
	for p.at(0) != '}' {
		if p.pos >= len(p.src) {
			p.fail()
		}
		p.unit(false)
	}
	p.pos++
}

// arithmetic reads "((...))" from the first "(", which is skip bytes before
// the second. It reports false, and does not move, when the text does not
// close with "))" and so opens a subshell instead.
func (p *bashParser) arithmetic(skip int) bool {
	start := p.pos
	p.pos += skip + 1
	depth := 0
	for p.pos < len(p.src) {
		if p.work--; p.work < 0 {
			p.giveUp("reading-limit")
		}
		switch p.at(0) {
		case '(':
			depth++
			p.pos++
		case ')':
			if depth == 0 {
				if p.at(1) == ')' {
					p.pos += 2
					return true
				}
				p.pos = start
				return false
			}
			depth--
			p.pos++
		default:
			p.unit(false)
		}
	}
	p.fail()
	return false
}

func (p *bashParser) redirects() {
	for p.redirect() {
	}
}

// redirect reads one redirection with its optional descriptor.
func (p *bashParser) redirect() bool {
	p.blanks()
	start := p.pos
	for p.at(0) >= '0' && p.at(0) <= '9' {
		p.pos++
	}
	if p.pos == start && p.at(0) == '{' {
		if end := bytes.IndexByte(p.src[p.pos:], '}'); end > 1 && bashName(string(p.src[p.pos+1:p.pos+end])) {
			p.pos += end + 1
		}
	}
	if p.pos > start && p.at(0) != '<' && p.at(0) != '>' {
		p.pos = start
		return false
	}
	op := p.peek()
	switch op {
	case "<", ">", ">>", "<<<", "<&", ">&", "<>", ">|", "&>", "&>>":
		p.take(op)
		if p.peek() != "word" {
			p.fail()
		}
		p.word(false)
	case "<<", "<<-":
		p.take(op)
		if p.peek() != "word" {
			p.fail()
		}
		from := p.pos
		p.word(false)
		delim := string(p.src[from:p.pos])
		if strings.ContainsAny(delim, "$`\n") {
			p.giveUp("heredoc-delimiter")
		}
		bare := strings.NewReplacer(`'`, "", `"`, "", `\`, "").Replace(delim)
		p.heres = append(p.heres, bashHere{delim: bare, tabs: op == "<<-", quoted: bare != delim})
	default:
		p.pos = start
		return false
	}
	return true
}

// bashDeclares are the builtins whose arguments may assign an array.
var bashDeclares = []string{"alias", "declare", "eval", "export", "let", "local", "readonly", "typeset"}

// simple reads a simple command, or a function definition that starts as one.
func (p *bashParser) simple() {
	words, items, declares := 0, 0, false
	var def bashDefinition
	for {
		if p.redirect() {
			items++
			declares = false
			continue
		}
		switch p.peek() {
		case "word":
			name := p.plain()
			from := p.pos
			assigned := p.word(words == 0 || declares)
			if assigned && words == 0 {
				items++
				continue
			}
			if words == 0 {
				declares = slices.Contains(bashDeclares, name)
			}
			if words == 0 {
				def = bashDefinition{start: from, name: from, nameEnd: p.pos}
			}
			words++
			items++
		case "(":
			if words != 1 || items != 1 {
				p.fail()
			}
			p.take("(")
			p.expect(")")
			bashFunctionBody(p, def)
			return
		default:
			if items == 0 {
				p.fail()
			}
			return
		}
	}
}
