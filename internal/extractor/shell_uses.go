package extractor

import (
	"bytes"
	"path"
	"regexp"
	"strings"
)

// ShellFileUse is one place a shell script sources or runs a file. Path and
// Strategy are set when the written word names a file; otherwise Reason says
// why it does not. Strategy script-dir means Path is relative to the script's
// own directory (BASH_SOURCE). invoked-dir means relative to the directory of
// $0, which is another script's when this one is sourced. relative means the
// path depends on the working directory.
type ShellFileUse struct {
	Edge, Raw, Path, Strategy, Reason string
	Line, Start, End                  int
}

const (
	shellSelf = `(?:\$0|\$\{0\}|\$BASH_SOURCE|\$\{BASH_SOURCE(?:\[0\])?\})`
	shellDir  = `(?:\$\(dirname (?:-- )?` + shellSelf + `\)|\$\{(?:0|BASH_SOURCE(?:\[0\])?)%/\*\})`
	shellSub  = `((?:/[A-Za-z0-9_.+-]+)*)`
)

var (
	// The patterns match a word with its double quotes removed.
	shellPrefix = regexp.MustCompile(`^(?:` + shellDir + `|\$\(cd (?:-P )?(?:-- )?` + shellDir + shellSub +
		`(?: >/dev/null(?: 2>&1)?)? ?&& ?pwd(?: -P)?\))`)
	shellVarPrefix = regexp.MustCompile(`^\$(?:([A-Za-z_][A-Za-z0-9_]*)|\{([A-Za-z_][A-Za-z0-9_]*)\})`)
	// shellWrapped matches a word that may name a script or a shell.
	shellWrapped = regexp.MustCompile(`\.sh\b|(^|[\s'"])\.{1,2}/|(^|[\s'"/])(bash|sh|dash|zsh|ksh|source)($|[\s'"])`)
	shellNames   = map[string]bool{"bash": true, "sh": true, "dash": true, "ksh": true, "zsh": true}
)

type shellScan struct {
	src      string
	nodes    []dockerNode
	children [][]int
	// assigns lists the value node of each assignment of a name, -1 when the
	// name is set in a way that has no value to read.
	assigns map[string][]int
	moves   []int // cd and pushd commands
	out     []ShellFileUse
}

// ShellFileUses lists what a script sources and runs, in source order. It
// reads no file and guesses no expansion.
func ShellFileUses(src []byte) []ShellFileUse {
	s := &shellScan{src: string(src), assigns: map[string][]int{}}
	nodes, invalid, err := shellNodes(s.src)
	if err != nil {
		return []ShellFileUse{{Edge: "sources", Reason: "parse-error", Line: 1}}
	}
	if invalid >= 0 {
		s.out = append(s.out, ShellFileUse{Edge: "sources", Reason: "parse-error", Line: s.line(invalid)})
	}
	s.nodes, s.children = nodes, make([][]int, len(nodes))
	for i, n := range nodes {
		if n.parent >= 0 {
			s.children[n.parent] = append(s.children[n.parent], i)
		}
	}
	var commands []int
	for i, n := range nodes {
		switch n.kind {
		case "command":
			commands = append(commands, i)
			name, args := s.command(i)
			for (name == "builtin" || name == "command") && len(args) > 0 {
				name, args = s.text(args[0]), args[1:]
			}
			switch name {
			case "printf":
				if len(args) > 1 && s.text(args[0]) == "-v" {
					s.assigns[s.text(args[1])] = append(s.assigns[s.text(args[1])], -1)
				}
			case "cd", "pushd", "popd":
				s.moves = append(s.moves, i)
			case "read":
				for _, a := range args {
					s.assigns[s.text(a)] = append(s.assigns[s.text(a)], -1)
				}
			}
		case "variable_assignment":
			if c := s.children[i]; len(c) > 0 && nodes[c[0]].kind == "variable_name" {
				value := -1
				if len(c) == 2 {
					value = c[1]
				}
				s.assigns[s.text(c[0])] = append(s.assigns[s.text(c[0])], value)
			}
		case "for_statement":
			if c := s.children[i]; len(c) > 0 && nodes[c[0]].kind == "variable_name" {
				s.assigns[s.text(c[0])] = append(s.assigns[s.text(c[0])], -1)
			}
		}
	}
	for _, i := range commands {
		s.read(i)
	}
	return s.out
}

func (s *shellScan) text(i int) string { return s.src[s.nodes[i].start:s.nodes[i].end] }

func (s *shellScan) line(at int) int {
	return 1 + bytes.Count([]byte(s.src[:at]), []byte("\n"))
}

// command returns a command's name as written and its argument nodes.
func (s *shellScan) command(i int) (name string, args []int) {
	for _, c := range s.children[i] {
		switch kind := s.nodes[c].kind; {
		case kind == "command_name":
			name = s.text(c)
		case name == "" || kind == "variable_assignment" || strings.HasSuffix(kind, "_redirect"):
		default:
			args = append(args, c)
		}
	}
	return name, args
}

func (s *shellScan) read(i int) {
	name, args := s.command(i)
	first := s.nodes[i].start
	// The grammar reads a line that opens with a backslash as part of the
	// command before it, so that line's `\.` is one of this command's words.
	for n, a := range args {
		if t := s.text(a); n+1 < len(args) && strings.HasSuffix(t, `\.`) && strings.Contains(t, "\n") {
			s.use("sources", args[n+1], args[n+1])
		}
	}
	// word is the node the current name is written in.
	word := i
	for _, c := range s.children[i] {
		if s.nodes[c].kind == "command_name" {
			word = c
		}
	}
	name = strings.TrimPrefix(strings.TrimSpace(name), `\`)
	for {
		switch name {
		case "builtin", "command":
			if len(args) == 0 || strings.HasPrefix(s.text(args[0]), "-") {
				return
			}
			word, name, args = args[0], s.text(args[0]), args[1:]
		case "exec", "env", "/usr/bin/env", "/bin/env":
			isEnv := name != "exec"
			for len(args) > 0 {
				t := s.text(args[0])
				switch {
				case isEnv && (strings.Contains(t, "=") && !strings.ContainsAny(t[:strings.Index(t, "=")], `/$"'`)):
				case t == "-i" || t == "--" || isEnv && (t == "-" || t == "--ignore-environment"),
					!isEnv && (t == "-c" || t == "-l"):
				case (isEnv && t == "-u" || !isEnv && t == "-a") && len(args) > 1:
					args = args[1:]
				case strings.HasPrefix(t, "-"):
					s.unknown("runs", "", "computed-path", first, 0, 0)
					return
				default:
					goto found
				}
				args = args[1:]
			}
			return
		found:
			word, name, args = args[0], s.text(args[0]), args[1:]
		case "source", ".":
			if len(args) > 0 {
				s.use("sources", args[0], i)
			}
			return
		case "sudo", "doas", "nohup", "time", "timeout", "nice", "ionice", "setsid", "stdbuf", "flock", "xargs", "find", "trap":
			// The wrapper may run or source one of its words. It is not unwrapped.
			for _, a := range args {
				if shellWrapped.MatchString(s.text(a)) {
					s.unknown("runs", "", "computed-path", first, 0, 0)
					break
				}
			}
			return
		case "eval":
			s.unknown("sources", "", "computed-path", first, 0, 0)
			return
		default:
			base := path.Base(name)
			if shellNames[base] && (name == base || name == "/bin/"+base || name == "/usr/bin/"+base) {
				s.shell(i, args)
				return
			}
			// A bare name is a command, a function or an alias.
			if strings.ContainsAny(name, "/$`") {
				s.use("runs", word, i)
			}
			return
		}
	}
}

// shell reads the script operand of a shell command.
func (s *shellScan) shell(command int, args []int) {
	first := s.nodes[command].start
	for len(args) > 0 {
		t := s.text(args[0])
		switch {
		case t == "--version" || t == "--help":
			return
		case t == "--":
			if len(args) > 1 {
				s.use("runs", args[1], command)
			}
			return
		case (t == "--rcfile" || t == "--init-file") && len(args) > 1:
			args = args[1:]
		case strings.HasPrefix(t, "--"):
		case len(t) > 1 && (t[0] == '-' || t[0] == '+'):
			switch {
			case strings.ContainsAny(t, "cs"):
				s.unknown("runs", "", "computed-path", first, 0, 0)
				return
			case strings.Contains(t, "n"): // a syntax check runs nothing
				return
			case strings.HasSuffix(t, "o") || strings.HasSuffix(t, "O"):
				args = args[1:]
				if len(args) == 0 {
					return
				}
			}
		default:
			s.use("runs", args[0], command)
			return
		}
		args = args[1:]
	}
	// The script comes from standard input.
	s.unknown("runs", "", "computed-path", first, 0, 0)
}

func (s *shellScan) unknown(edge, raw, reason string, at, start, end int) {
	// A substituted command is command text, not a path, so it is not kept.
	if strings.Contains(raw, "$(") || strings.ContainsAny(raw, "`\n") || strings.Contains(raw, "<(") {
		raw, start, end = "", 0, 0
	}
	s.out = append(s.out, ShellFileUse{Edge: edge, Raw: raw, Reason: reason, Line: s.line(at), Start: start, End: end})
}

// use records the file one written word names.
func (s *shellScan) use(edge string, word, command int) {
	n := s.nodes[word]
	raw := s.src[n.start:n.end]
	start, end := n.start, n.end
	if len(raw) > 1 && (raw[0] == '"' || raw[0] == '\'') && raw[len(raw)-1] == raw[0] && strings.Count(raw, raw[:1]) == 2 {
		start, end = start+1, end-1
	}
	u := ShellFileUse{Edge: edge, Raw: s.src[start:end], Line: s.line(n.start), Start: start, End: end}
	value, quotedLiteral := strings.ReplaceAll(raw, `"`, ""), false
	if len(raw) > 1 && raw[0] == '\'' && raw[len(raw)-1] == '\'' && strings.Count(raw, "'") == 2 {
		value, quotedLiteral = raw[1:len(raw)-1], true
	}
	if rest, self, ok := s.scriptDir(value, n.start); ok && !quotedLiteral {
		u.Path, u.Strategy = rest, "script-dir"
		if strings.Contains(self, "$0") || strings.Contains(self, "${0") {
			u.Strategy = "invoked-dir"
		}
		s.out = append(s.out, u)
		return
	}
	unsafe := "$`*?[{~\\'\n"
	if quotedLiteral {
		unsafe = "\n"
	}
	reason := ""
	switch {
	case value == "" || strings.ContainsAny(value, unsafe) || strings.Contains(value, "<(") || strings.Contains(value, "://"):
		reason = "computed-path"
	case path.IsAbs(value):
		reason = "outside-tree"
	case s.moved(n.start):
		reason = "working-directory-changed"
	}
	if reason != "" {
		s.unknown(edge, u.Raw, reason, s.nodes[command].start, start, end)
		return
	}
	u.Path, u.Strategy = value, "relative"
	s.out = append(s.out, u)
}

// scriptDir reads a word under the script's directory and returns the path
// relative to that directory, with the text that named the script.
func (s *shellScan) scriptDir(value string, at int) (string, string, bool) {
	base, rest, self := "", "", ""
	if m := shellPrefix.FindStringSubmatch(value); m != nil {
		base, rest, self = m[1], value[len(m[0]):], m[0]
	} else if m := shellVarPrefix.FindStringSubmatch(value); m != nil {
		name := m[1] + m[2]
		values := s.assigns[name]
		if len(values) != 1 || values[0] < 0 || s.nodes[values[0]].end > at {
			return "", "", false
		}
		assigned := strings.ReplaceAll(s.text(values[0]), `"`, "")
		p := shellPrefix.FindStringSubmatch(assigned)
		if p == nil {
			return "", "", false
		}
		tail := assigned[len(p[0]):]
		if tail != "" && !shellLiteralTail(tail) {
			return "", "", false
		}
		base, rest, self = p[1]+tail, value[len(m[0]):], p[0]
	} else {
		return "", "", false
	}
	if !strings.HasPrefix(rest, "/") || !shellLiteralTail(rest) {
		return "", "", false
	}
	return path.Clean(strings.TrimPrefix(base+rest, "/")), self, true
}

func shellLiteralTail(s string) bool {
	return strings.HasPrefix(s, "/") && !strings.ContainsAny(s, "$`*?[{~\\'\n()")
}

// moved reports whether a cd or pushd may have run before the word at a byte.
// One inside a subshell that does not hold the word cannot.
func (s *shellScan) moved(at int) bool {
next:
	for _, i := range s.moves {
		for p := s.nodes[i].parent; p >= 0; p = s.nodes[p].parent {
			switch s.nodes[p].kind {
			case "subshell", "command_substitution", "process_substitution":
				if at < s.nodes[p].start || at >= s.nodes[p].end {
					continue next
				}
			}
		}
		return true
	}
	return false
}
