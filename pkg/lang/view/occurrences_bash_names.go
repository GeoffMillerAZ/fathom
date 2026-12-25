package view

import (
	"bytes"
	"cmp"
	"context"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// Reasons a place in a bash file may read a name that its text does not give.
const (
	reasonEvaluated    = "evaluated-string"   // eval or trap runs text
	reasonIndirect     = "indirect-expansion" // ${!x} and ${!p*}
	reasonNameArgument = "name-argument"      // a command may look the name up
	reasonAlias        = "alias"              // an alias defines or runs the name
)

type bashNode struct {
	kind       string
	start, end int
	parent     int
	children   []int
}

// bashUnknown is a place and why. A blank word stands for every name.
type bashUnknown struct {
	span   [2]int
	word   string
	reason string
}

type bashWalk struct {
	src     []byte
	nodes   []bashNode
	names   map[int]int // start to end
	unknown []bashUnknown
	assoc   map[string]bool // arrays declared with -A, whose keys are text
	// heredocs are the spans of the heredoc redirects.
	heredocs [][2]int
}

var (
	bashIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	bashWords      = regexp.MustCompile(`[A-Za-z0-9_#]+`)
	// bashDollar matches the name a $ expansion reads.
	bashDollar = regexp.MustCompile(`\$(?:\{[#!]?([A-Za-z_][A-Za-z0-9_]*|[0-9]+)|([A-Za-z_][A-Za-z0-9_]*|[0-9]))`)
	// bashSubstituted matches the command that opens a substitution.
	bashSubstituted = regexp.MustCompile(`\$\(\s*([A-Za-z_][A-Za-z0-9_-]*)(?:[\s);|&<>]|$)`)
	// bashEscapedEnd matches an escaped quote or space that ends an expansion,
	// which the grammar reads as the start of a string.
	bashEscapedEnd = regexp.MustCompile(`(\$\{[^{}'"\n]*)\\([' ])\}`)
	// bashReserved words are syntax, so one read as a command name is a
	// misparse.
	bashReserved = map[string]bool{
		"case": true, "coproc": true, "do": true, "done": true, "elif": true, "else": true, "esac": true, "fi": true,
		"for": true, "if": true, "select": true, "then": true, "time": true, "until": true, "while": true,
	}
	// bashArgumentName is a name argument, which may carry a subscript.
	bashArgumentName = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)(\[|\+?=|$)`)
)

// bashPlainName reports whether a written word spells a name as it stands.
func bashPlainName(word []byte) bool {
	return len(word) > 0 && !bytes.ContainsAny(word, "$`'\"\\*? \t\r\n=(){}<>;|&")
}

// walkBashNames finds the names of a file the extractor has already read whole.
func walkBashNames(ctx context.Context, src []byte) (*bashWalk, error) {
	// The mask keeps every offset.
	nodes, err := bashTree(ctx, bashEscapedEnd.ReplaceAll(src, []byte("${1}__}")))
	if err != nil {
		return nil, err
	}
	w := &bashWalk{src: src, nodes: nodes, names: map[int]int{}, assoc: map[string]bool{}}
	for i := range nodes {
		switch nodes[i].kind {
		case "declaration_command":
			w.declaration(i)
		case "heredoc_redirect":
			w.heredocs = append(w.heredocs, [2]int{nodes[i].start, nodes[i].end})
		}
	}
	for i := range nodes {
		w.visit(i)
	}
	// In a heredoc the grammar can read $(( )) as commands.
	for _, n := range nodes {
		if n.kind == "command_substitution" && bytes.HasPrefix(src[n.start:], []byte("$((")) && w.inHeredoc(n.start) {
			maps.DeleteFunc(w.names, func(at, _ int) bool { return at >= n.start && at < n.end })
		}
	}
	w.expansions()
	slices.SortFunc(w.unknown, func(a, b bashUnknown) int {
		return cmp.Or(a.span[0]-b.span[0], cmp.Compare(a.reason, b.reason))
	})
	return w, nil
}

func bashTree(ctx context.Context, src []byte) ([]bashNode, error) {
	lease, err := tsengine.AcquireParser(ctx, "bash-occurrences", "bash", "tree_sitter_bash")
	if err != nil {
		return nil, err
	}
	defer lease.Release()
	parser := lease.Parser()
	query, ok := parser.Cached("bash-occurrences").(*tsengine.Query)
	if !ok {
		if query, err = parser.CompileQuery(`(_) @node`); err != nil {
			return nil, err
		}
		query.CaptureNodeTypes()
		parser.SetCached("bash-occurrences", query)
	}
	tree, err := parser.Parse(src)
	if err != nil {
		return nil, err
	}
	defer tree.Close()
	matches, err := query.Run(tree)
	if err != nil {
		return nil, err
	}
	var nodes []bashNode
	for _, match := range matches {
		for _, c := range match.Captures {
			nodes = append(nodes, bashNode{kind: c.Type, start: int(c.Node.StartByte), end: int(c.Node.EndByte), parent: -1})
		}
	}
	// Outermost first, so the nearest open node is the parent.
	slices.SortStableFunc(nodes, func(a, b bashNode) int { return cmp.Or(a.start-b.start, b.end-a.end) })
	var open []int
	for i := range nodes {
		for len(open) > 0 && nodes[open[len(open)-1]].end < nodes[i].end {
			open = open[:len(open)-1]
		}
		if len(open) > 0 {
			p := open[len(open)-1]
			nodes[i].parent = p
			nodes[p].children = append(nodes[p].children, i)
		}
		open = append(open, i)
	}
	return nodes, nil
}

func (w *bashWalk) text(i int) string { return string(w.src[w.nodes[i].start:w.nodes[i].end]) }

func (w *bashWalk) add(start, end int) {
	if start < end && w.src[start] == '\\' {
		start++
	}
	if bashPlainName(w.src[start:end]) {
		w.names[start] = end
	}
}

// identifiers claims the variables of an arithmetic text. Those after a $ are
// expansions, which are read as such.
func (w *bashWalk) identifiers(start, end int) {
	for _, m := range bashWords.FindAllIndex(w.src[start:end], -1) {
		if at, to := start+m[0], start+m[1]; bashIdentifier.Match(w.src[at:to]) && (at == 0 || !strings.ContainsRune("${#", rune(w.src[at-1]))) {
			w.add(at, to)
		}
	}
}

func (w *bashWalk) unsure(i int, word, reason string) {
	w.unknown = append(w.unknown, bashUnknown{[2]int{w.nodes[i].start, w.nodes[i].end}, word, reason})
}

// literal is the offset and text of a word that expands nothing.
func (w *bashWalk) literal(i int) (int, string, bool) {
	n, t := w.nodes[i], w.text(i)
	switch n.kind {
	case "word", "variable_name", "number", "test_operator":
		return n.start, t, !strings.ContainsAny(t, "$`")
	case "raw_string":
		return n.start + 1, t[1 : len(t)-1], true
	case "string":
		if len(n.children) == 0 || len(n.children) == 1 && w.nodes[n.children[0]].kind == "string_content" {
			return n.start + 1, t[1 : len(t)-1], true
		}
	}
	return 0, "", false
}

// nameArgument claims a word that names a variable or function, or says it is computed.
func (w *bashWalk) nameArgument(i int) {
	at, text, ok := w.literal(i)
	if !ok {
		// a[$i] names a, and x=$y names x.
		n := w.nodes[i]
		at = n.start
		if w.src[at] == '"' {
			at++
		}
		m := bashArgumentName.FindSubmatch(w.src[at:n.end])
		if m != nil && len(m[2]) > 0 {
			w.add(at, at+len(m[1]))
		} else if n.kind != "variable_assignment" {
			w.unsure(i, "", reasonComputedName)
		}
		return
	}
	if m := bashArgumentName.FindStringSubmatch(text); m != nil {
		w.add(at, at+len(m[1]))
	} else if w.nodes[i].kind == "word" {
		w.add(at, at+len(text))
	}
}

// target reads the value of a -n declaration that the grammar left as one word.
func (w *bashWalk) target(i int) {
	name, value, ok := strings.Cut(w.text(i), "=")
	if !ok {
		return
	}
	bare := strings.TrimLeft(value, `"'`)
	at := w.nodes[i].start + len(name) + 1 + len(value) - len(bare)
	if m := bashArgumentName.FindStringSubmatch(strings.TrimRight(bare, `"'`)); m != nil {
		w.add(at, at+len(m[1]))
	} else if strings.ContainsAny(value, "$`") {
		w.unsure(i, "", reasonComputedName)
	}
}

// declaration reads declare, typeset, local, export and readonly.
func (w *bashWalk) declaration(i int) { w.declared(w.nodes[i].children) }

var bashDeclarations = []string{"declare", "typeset", "local", "export", "readonly"}

func (w *bashWalk) declared(args []int) {
	var flags string
	for _, c := range args {
		t := w.text(c)
		switch kind := w.nodes[c].kind; {
		case strings.HasPrefix(t, "-") || strings.HasPrefix(t, "+"):
			flags += t[1:]
		case kind == "variable_name":
			if strings.ContainsRune(flags, 'A') {
				w.assoc[t] = true
			}
		case kind == "variable_assignment":
			parts := w.nodes[c].children
			if len(parts) == 0 {
				continue
			}
			if strings.ContainsRune(flags, 'A') {
				w.assoc[w.text(parts[0])] = true
			}
			// -n names the target, and -i evaluates the value.
			switch {
			case len(parts) != 2:
			case strings.ContainsRune(flags, 'n'):
				w.nameArgument(parts[1])
			case strings.ContainsRune(flags, 'i'):
				if at, text, ok := w.literal(parts[1]); ok && bashIdentifier.MatchString(text) {
					w.add(at, at+len(text))
				}
			}
		default:
			w.nameArgument(c)
			if strings.ContainsRune(flags, 'n') {
				w.target(c)
			}
		}
	}
}

func (w *bashWalk) visit(i int) {
	n := w.nodes[i]
	switch n.kind {
	case "variable_name", "special_variable_name":
		// The grammar can run a name into the text after it.
		// A default such as ${x:-a-b} reads as a name joined to text.
		if t := w.text(i); (bashIdentifier.MatchString(t) || strings.Trim(t, "0123456789") == "") &&
			(n.parent < 0 || w.nodes[n.parent].kind != "concatenation") {
			w.add(n.start, n.end)
		}
	case "function_definition":
		if len(n.children) > 0 {
			w.add(w.nodes[n.children[0]].start, w.nodes[n.children[0]].end)
		}
	case "word", "number":
		// An arithmetic word may hold an expression the grammar did not split.
		if !strings.ContainsAny(w.text(i), "`'\"\\") && !strings.HasPrefix(w.text(i), "-") && w.arithmetic(i) {
			w.identifiers(n.start, n.end)
		}
	case "command":
		w.command(i)
	case "unset_command":
		w.add(n.start, n.start+len("unset"))
		for _, c := range n.children {
			if !strings.HasPrefix(w.text(c), "-") {
				w.nameArgument(c)
			}
		}
	case "test_command":
		w.testOperands(i)
	case "expansion":
		if bytes.HasPrefix(w.src[n.start:n.end], []byte("${!")) && !strings.HasSuffix(w.text(i), "[@]}") &&
			!strings.HasSuffix(w.text(i), "[*]}") {
			w.unsure(i, "", reasonIndirect)
		}
	}
}

// arithmetic reports whether a word sits where bash reads it as a variable.
func (w *bashWalk) arithmetic(i int) bool {
	operator := false
	for child, p := i, w.nodes[i].parent; p >= 0; child, p = p, w.nodes[p].parent {
		switch w.nodes[p].kind {
		case "binary_expression", "unary_expression", "postfix_expression", "ternary_expression", "parenthesized_expression":
			operator = true
		case "arithmetic_expansion":
			return true
		case "c_style_for_statement":
			// The body of the loop is commands.
			return w.nodes[child].kind != "do_group" && w.nodes[child].kind != "compound_statement"
		case "compound_statement":
			return bytes.HasPrefix(w.src[w.nodes[p].start:], []byte("(("))
		case "subscript":
			first := w.nodes[p].children[0]
			return child != first && !w.assoc[w.text(first)] && !strings.ContainsAny(w.text(child), `"'`)
		case "test_command":
			return false
		case "command", "command_substitution", "string":
			return false
		}
	}
	return operator
}

// testOperands reads the operands of -v and of the arithmetic comparisons of [[ ]].
func (w *bashWalk) testOperands(i int) {
	double := bytes.HasPrefix(w.src[w.nodes[i].start:], []byte("[["))
	var visit func(int)
	visit = func(p int) {
		kids := w.nodes[p].children
		for n, c := range kids {
			switch t := w.text(c); {
			case w.nodes[c].kind == "test_operator" && t == "-v" && n+1 < len(kids):
				w.nameArgument(kids[n+1])
			case double && w.nodes[c].kind == "test_operator" && slices.Contains([]string{"-eq", "-ne", "-lt", "-le", "-gt", "-ge"}, t):
				for _, side := range kids {
					if at, text, ok := w.literal(side); ok && w.nodes[side].kind == "word" && bashIdentifier.MatchString(text) {
						w.add(at, at+len(text))
					}
				}
			}
			visit(c)
		}
	}
	visit(i)
}

// bashBuiltins lists, per builtin, the option letters that take a value and the
// letter whose value is a name.
var bashBuiltins = map[string]struct {
	valued string
	naming byte
}{
	"read": {"adinNptu", 'a'}, "mapfile": {"dnOsuCc", 'C'}, "readarray": {"dnOsuCc", 'C'},
	"printf": {"v", 'v'}, "complete": {"oAGWFCXPS", 'F'}, "compgen": {"oAGWFCXPSV", 'F'},
	"wait": {"p", 'p'}, "getopts": {}, "unset": {},
}

func (w *bashWalk) command(i int) {
	var name string
	var args []int
	for _, c := range w.nodes[i].children {
		switch kind := w.nodes[c].kind; {
		case kind == "command_name":
			name = w.text(c)
			switch {
			case strings.ContainsAny(name, "$`"):
				w.unsure(c, "", reasonComputedName)
			case bashReserved[name] || slices.Contains(bashDeclarations, name):
			default:
				w.add(w.nodes[c].start, w.nodes[c].end)
			}
		case name == "" || kind == "variable_assignment" || strings.HasSuffix(kind, "_redirect"):
		default:
			args = append(args, c)
		}
	}
	name = strings.TrimPrefix(name, `\`)
	// The grammar reads the keyword time as a command name.
	if name == "time" && len(args) > 0 && w.text(args[0]) == "-p" {
		args = args[1:]
	}
	if name == "time" && len(args) > 0 {
		name, args = w.text(args[0]), args[1:]
		at := w.nodes[i].start
		if n := bytes.Index(w.src[at+len("time"):w.nodes[i].end], []byte(name)); n >= 0 && !strings.ContainsAny(name, "$`") {
			w.add(at+len("time")+n, at+len("time")+n+len(name))
		}
		name = strings.TrimPrefix(name, `\`)
	}
	switch name {
	case "declare", "typeset", "local", "export", "readonly":
		// After ! the grammar reads a declaration as a plain command.
		w.declared(args)
	case "eval":
		for _, a := range args {
			w.evaluated(a, reasonEvaluated)
		}
	case "trap":
		if len(args) > 1 && w.text(args[0]) == "--" {
			args = args[1:]
		}
		if len(args) < 2 || strings.HasPrefix(w.text(args[0]), "-") {
			return
		}
		if n := w.nodes[args[0]]; n.kind == "word" && !strings.ContainsAny(w.text(args[0]), "$`") {
			w.add(n.start, n.end)
		} else {
			w.evaluated(args[0], reasonEvaluated)
		}
	case "let":
		for _, a := range args {
			w.identifiers(w.nodes[a].start, w.nodes[a].end)
		}
	case "alias":
		for _, a := range args {
			w.evaluated(a, reasonAlias)
		}
	case "type", "hash", "command", "builtin":
		for _, a := range args {
			if _, text, ok := w.literal(a); ok && !strings.HasPrefix(text, "-") {
				w.unknown = append(w.unknown, bashUnknown{[2]int{w.nodes[a].start, w.nodes[a].end}, text, reasonNameArgument})
			} else if !ok {
				w.unsure(a, "", reasonComputedName)
			}
		}
	case "test", "[":
		for n := 0; n+1 < len(args); n++ {
			if w.text(args[n]) == "-v" {
				w.nameArgument(args[n+1])
			}
		}
	default:
		if b, ok := bashBuiltins[name]; ok {
			w.builtin(name, args, b.valued, b.naming)
		}
	}
}

// evaluated records a word that bash runs as code. A literal one that does not
// hold the name is decided, so it is kept with its text.
func (w *bashWalk) evaluated(i int, reason string) {
	_, text, ok := w.literal(i)
	if !ok {
		// A word of several parts that expands nothing is read as written.
		if text = w.text(i); strings.ContainsAny(text, "$`") {
			text = ""
		}
	} else if text == "" {
		return
	}
	w.unsure(i, text, reason)
}

func (w *bashWalk) builtin(name string, args []int, valued string, naming byte) {
	var plain []int
	options := true
	for n := 0; n < len(args); n++ {
		t := w.text(args[n])
		switch {
		case options && t == "--":
			options = false
		case options && len(t) > 1 && t[0] == '-':
			at := 1
			for at < len(t) && strings.IndexByte(valued, t[at]) < 0 {
				at++
			}
			switch {
			case at == len(t):
			case at+1 < len(t):
				if t[at] == naming {
					w.add(w.nodes[args[n]].start+at+1, w.nodes[args[n]].end)
				}
			case n+1 < len(args):
				n++
				if t[at] == naming {
					w.nameArgument(args[n])
				}
			}
		default:
			plain = append(plain, args[n])
			options = false
		}
	}
	switch {
	case name == "read" || name == "unset":
		for _, a := range plain {
			w.nameArgument(a)
		}
	case name == "getopts" && len(plain) > 1:
		w.nameArgument(plain[1])
	case (name == "mapfile" || name == "readarray") && len(plain) > 0:
		w.nameArgument(plain[0])
	}
}

func (w *bashWalk) inHeredoc(at int) bool {
	return slices.ContainsFunc(w.heredocs, func(h [2]int) bool { return at >= h[0] && at < h[1] })
}

// expansions finds each $name of text that bash expands. The grammar leaves
// some of them as plain text, in patterns and after a lone $.
func (w *bashWalk) expansions() {
	var literal [][2]int
	for _, n := range w.nodes {
		switch n.kind {
		case "comment", "raw_string", "ansi_c_string":
			literal = append(literal, [2]int{n.start, n.end})
		case "heredoc_redirect":
			quoted := false
			for _, c := range n.children {
				switch w.nodes[c].kind {
				case "heredoc_start":
					quoted = strings.ContainsAny(w.text(c), `'"\`)
				case "heredoc_body":
					if quoted {
						literal = append(literal, [2]int{w.nodes[c].start, w.nodes[c].end})
					}
				}
			}
		}
	}
	matches := append(bashDollar.FindAllSubmatchIndex(w.src, -1), bashSubstituted.FindAllSubmatchIndex(w.src, -1)...)
	for _, m := range matches {
		before := w.src[:m[0]]
		// An escaped $ is text, and $$ is the process id.
		if (len(before)-len(bytes.TrimRight(before, `\`)))%2 == 1 || (len(before)-len(bytes.TrimRight(before, "$")))%2 == 1 {
			continue
		}
		if slices.ContainsFunc(literal, func(l [2]int) bool { return m[0] >= l[0] && m[0] < l[1] }) {
			continue
		}
		start, end := m[2], m[3]
		if start < 0 {
			start, end = m[4], m[5]
		}
		if w.src[m[0]+1] == '(' && (bashReserved[string(w.src[start:end])] || slices.Contains(bashDeclarations, string(w.src[start:end]))) {
			continue
		}
		w.add(start, end)
	}
}
