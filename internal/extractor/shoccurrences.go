package extractor

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"
)

// ScanShellLexical reads a whole bash file or returns the reason it could not.
// A name is a function definition, a written command name, a handler of trap or
// complete -F, or a word that names a variable. Every other written word is
// string text.
func ScanShellLexical(ctx context.Context, src []byte) (ScriptLexical, string) {
	if ctx.Err() != nil {
		return ScriptLexical{}, ScriptReadLimit
	}
	s := &shellScan{src: string(src)}
	nodes, invalid, err := shellNodes(s.src)
	if err != nil {
		return ScriptLexical{}, scriptFailure(err)
	}
	if invalid >= 0 {
		return ScriptLexical{}, ScriptSyntaxError
	}
	s.nodes, s.children = nodes, make([][]int, len(nodes))
	for i, n := range nodes {
		if n.parent >= 0 {
			s.children[n.parent] = append(s.children[n.parent], i)
		}
	}
	named := map[int]bool{}
	// joined is where the name starts in an option word such as "-vNAME".
	joined := map[int]int{}
	for i, n := range nodes {
		switch n.kind {
		case "variable_name":
			named[i] = true
		case "word":
			// The grammar reads a line that opens with a backslash as words of
			// the command before it, so that file's commands are not known.
			if strings.HasPrefix(s.text(i), "\n") {
				return ScriptLexical{}, ScriptSyntaxError
			}
			if s.shellNameWord(i) {
				named[i] = true
			}
		case "command":
			for _, a := range s.shellNameArgs(i) {
				named[a] = true
			}
			if a, at := s.shellJoinedName(i); at > 0 {
				named[a], joined[a] = true, at
			}
		}
	}
	var out ScriptLexical
	// bodies are the heredoc bodies. Their names and strings are read last.
	var bodies []int
	inBody := func(at int) bool {
		return slices.ContainsFunc(bodies, func(b int) bool { return at >= nodes[b].start && at < nodes[b].end })
	}
	for i, n := range nodes {
		span := [2]int{n.start, n.end}
		if named[i] && (n.kind == "word" || n.kind == "variable_name") {
			if n.kind == "word" && s.shellArithmeticWord(i) {
				out.Names = append(out.Names, shellIdentifiers(s.text(i), n.start)...)
				continue
			}
			span[0] += joined[i]
			if strings.HasPrefix(s.text(i), `\`) {
				span[0]++
			}
			out.Names = append(out.Names, span)
			continue
		}
		if n.kind != "comment" && inBody(n.start) {
			continue
		}
		switch n.kind {
		case "comment":
			out.Comments = append(out.Comments, span)
		case "word", "string_content", "raw_string", "ansi_c_string", "regex", "extglob_pattern":
			out.Strings = append(out.Strings, span)
		case "heredoc_body":
			bodies = append(bodies, i)
		}
	}
	for _, b := range bodies {
		s.readHeredoc(b, &out)
	}
	return out, ""
}

var (
	shellIdentifier = regexp.MustCompile(`[A-Za-z0-9_]+`)
	// shellExpansion matches the name an expansion reads, and the text of an
	// arithmetic expansion.
	shellExpansion  = regexp.MustCompile(`\$\{[#!]?([A-Za-z_][A-Za-z0-9_]*)|\$([A-Za-z_][A-Za-z0-9_]*)`)
	shellArithmetic = regexp.MustCompile(`(?s)\$\(\((.*?)\)\)`)
)

// shellIdentifiers returns the spans of the identifiers in a word at a byte.
func shellIdentifiers(word string, at int) [][2]int {
	var out [][2]int
	for _, m := range shellIdentifier.FindAllStringIndex(word, -1) {
		if c := word[m[0]]; c < '0' || c > '9' {
			out = append(out, [2]int{at + m[0], at + m[1]})
		}
	}
	return out
}

// shellArithmeticWord reports whether a named word is an arithmetic operand,
// which may hold more than one name.
func (s *shellScan) shellArithmeticWord(i int) bool {
	switch p := s.nodes[i].parent; s.nodes[p].kind {
	case "subscript", "binary_expression", "unary_expression", "postfix_expression", "ternary_expression", "parenthesized_expression":
		return true
	}
	return false
}

// readHeredoc adds the names of one heredoc body, and the rest of it as strings.
// A body whose delimiter is quoted expands nothing.
func (s *shellScan) readHeredoc(body int, out *ScriptLexical) {
	start, end := s.nodes[body].start, s.nodes[body].end
	quoted := false
	for _, c := range s.children[s.nodes[body].parent] {
		if s.nodes[c].kind == "heredoc_start" {
			quoted = strings.ContainsAny(s.text(c), `'"\`)
		}
	}
	if !quoted {
		text := s.src[start:end]
		escaped := func(at int) bool {
			return (at-len(strings.TrimRight(text[:at], `\`)))%2 == 1
		}
		for _, m := range shellExpansion.FindAllStringSubmatchIndex(text, -1) {
			if escaped(m[0]) {
				continue
			}
			from, to := m[2], m[3]
			if from < 0 {
				from, to = m[4], m[5]
			}
			out.Names = append(out.Names, [2]int{start + from, start + to})
		}
		for _, m := range shellArithmetic.FindAllStringSubmatchIndex(text, -1) {
			if !escaped(m[0]) {
				out.Names = append(out.Names, shellIdentifiers(text[m[2]:m[3]], start+m[2])...)
			}
		}
	}
	slices.SortFunc(out.Names, func(a, b [2]int) int { return cmp.Or(a[0]-b[0], a[1]-b[1]) })
	out.Names = slices.Compact(out.Names)
	at := start
	for _, name := range out.Names {
		if name[0] >= at && name[1] <= end {
			out.Strings = append(out.Strings, [2]int{at, name[0]})
			at = name[1]
		}
	}
	out.Strings = append(out.Strings, [2]int{at, end})
}

// shellNameWord reports whether a word's place in the tree makes it a name.
func (s *shellScan) shellNameWord(i int) bool {
	p := s.nodes[i].parent
	if p < 0 {
		return false
	}
	switch s.nodes[p].kind {
	case "command_name", "function_definition", "unset_command", "declaration_command":
		return !strings.HasPrefix(s.text(i), "-")
	case "subscript":
		return s.children[p][0] != i
	case "binary_expression", "unary_expression", "postfix_expression", "ternary_expression", "parenthesized_expression":
		// In a test these are strings, except the operand of -v. Elsewhere
		// the expression is arithmetic and a word is a variable.
		for a := p; a >= 0; a = s.nodes[a].parent {
			if s.nodes[a].kind == "test_command" {
				return strings.HasPrefix(s.text(p), "-v ")
			}
		}
		return true
	}
	return false
}

// shellJoinedName returns the option word of a builtin that holds a name after
// its letter, and the offset of the name, or zero.
func (s *shellScan) shellJoinedName(i int) (int, int) {
	command, args := s.command(i)
	// letter takes the name, and valued holds the letters that take a value.
	var letter byte
	var valued string
	switch command {
	case "printf":
		letter, valued = 'v', "v"
	case "read":
		letter, valued = 'a', "adinNptu"
	case "mapfile", "readarray":
		letter, valued = 'C', "dnOsuCc"
	case "complete", "compgen":
		letter, valued = 'F', "oAGWFCXPS"
	default:
		return 0, 0
	}
	for n := 0; n < len(args); n++ {
		t := s.text(args[n])
		if len(t) < 2 || t[0] != '-' || t == "--" {
			break
		}
		at := 1
		for at < len(t) && strings.IndexByte(valued, t[at]) < 0 {
			at++
		}
		switch {
		case at == len(t):
		case at+1 == len(t):
			n++
		case t[at] == letter:
			return args[n], at + 1
		}
	}
	return 0, 0
}

// shellNameArgs returns the arguments of a builtin that name a function or a
// variable.
func (s *shellScan) shellNameArgs(i int) []int {
	command, args := s.command(i)
	// valued holds the option letters that take the next word as a value.
	after := func(valued string) []int {
		var out []int
		for n := 0; n < len(args); n++ {
			t := s.text(args[n])
			if len(t) > 1 && t[0] == '-' {
				if strings.IndexByte(valued, t[len(t)-1]) >= 0 {
					n++
				}
				continue
			}
			out = append(out, args[n])
		}
		return out
	}
	option := func(flag string) []int {
		n := slices.IndexFunc(args, func(a int) bool { return s.text(a) == flag })
		if n < 0 || n+1 >= len(args) {
			return nil
		}
		return args[n+1 : n+2]
	}
	first := func(list []int, skip int) []int {
		if len(list) <= skip {
			return nil
		}
		return list[skip : skip+1]
	}
	switch command {
	case "trap", "time":
		return first(after(""), 0)
	case "read":
		return after("dinNptu")
	case "mapfile", "readarray":
		return append(after("dnOsuCc"), option("-C")...)
	case "getopts":
		return first(args, 1)
	case "printf":
		return option("-v")
	case "complete", "compgen":
		return option("-F")
	}
	return nil
}
