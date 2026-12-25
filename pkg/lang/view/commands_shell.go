package view

import (
	"context"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// computedPart stands in a script for a part its tool fills in.
const computedPart = "${_gha}"

// computedDir stands for a directory option whose value the shell computes.
const computedDir = "$"

// calledName is one name a command line asks a tool for.
type calledName struct {
	tool, name, file, reason string
	dirs                     []string // directory options, in order
	shorthand                bool     // pnpm or yarn NAME, which may be a binary
}

type shellNode struct {
	kind       string
	start, end int
	children   []int
}

type shellCalls struct {
	r     *callReader
	site  scriptSite
	src   string
	nodes []shellNode
	moved bool // the script changes directory somewhere
}

// stripExpressions replaces each expression that starts with mark, ${{ or {{,
// with a variable and keeps the lines.
func stripExpressions(text, mark string) (string, []int) {
	var out strings.Builder
	var origin []int
	write := func(s string, at int, step int) {
		for i := range len(s) {
			out.WriteByte(s[i])
			origin = append(origin, at+i*step)
		}
	}
	for at := 0; ; {
		open := strings.Index(text[at:], mark)
		if open < 0 {
			write(text[at:], at, 1)
			return out.String(), origin
		}
		open += at
		end := strings.Index(text[open:], "}}")
		if end < 0 {
			write(text[at:], at, 1)
			return out.String(), origin
		}
		end += open + 2
		write(text[at:open], at, 1)
		write(computedPart, open, 0)
		write(strings.Repeat("\n", strings.Count(text[open:end], "\n")), open, 0)
		at = end
	}
}

var subshellWord = regexp.MustCompile(`(\))[ \t]([ \t]*)((?:then|else|elif|fi|do|done)\b)`)

var templateControl = regexp.MustCompile(`\{\{-?\s*(if|else|end|range|with|define|template|block)\b`)

// script reads the calls of one shell text.
func (r *callReader) script(site scriptSite) {
	switch site.shell {
	case "", "sh", "bash", "pwsh", "powershell", "cmd":
	default:
		r.gap(site.file, site.line(0), "shell-not-sh")
		return
	}
	other := site.shell != "" && site.shell != "sh" && site.shell != "bash"
	if other {
		r.gap(site.file, site.line(0), "shell-not-sh")
	}
	mark := "${{"
	if site.templated {
		mark = "{{"
		// A call inside a control action may be spliced into another word.
		if templateControl.MatchString(site.text) {
			r.gap(site.file, site.line(0), "template")
		}
	}
	var text string
	var origin []int
	switch site.source {
	case CallInLefthook:
		text, origin = stripPlaceholders(site.text)
	case CallInShell, CallInFence, CallInSpan:
		text = site.text
	default:
		text, origin = stripExpressions(site.text, mark)
	}
	nodes, invalid, reason := shellTree(r.ctx, text)
	// The grammar wants a ; where the shell takes a reserved word straight after
	// a subshell. A blank becomes one, so every byte keeps its place.
	if invalid {
		if joined := subshellWord.ReplaceAllString(text, "$1;$2$3"); joined != text {
			if again, bad, why := shellTree(r.ctx, joined); why == "" && !bad {
				text, nodes, invalid = joined, again, false
			}
		}
	}
	if reason != "" || invalid {
		if reason == "" {
			reason = "shell-parse-error"
		}
		r.gap(site.file, site.line(0), reason)
		return
	}
	line := site.line
	site.line = func(at int) int {
		if origin != nil {
			at = origin[at]
		}
		return line(at)
	}
	s := &shellCalls{r: r, site: site, src: text, nodes: nodes}
	s.moved = slices.ContainsFunc(nodes, func(n shellNode) bool { return n.kind == "command_name" && movesShell(text[n.start:n.end]) })
	dir := site.dir
	if other {
		dir = taskDir{unknown: "shell-not-sh"}
	}
	if len(nodes) > 0 {
		s.walk(0, &dir)
	}
}

func shellTree(ctx context.Context, text string) ([]shellNode, bool, string) {
	lease, err := tsengine.AcquireParser(ctx, "commandcalls", "bash", "tree_sitter_bash")
	if err != nil {
		return nil, false, "parser-unavailable"
	}
	defer lease.Release()
	parser := lease.Parser()
	query, ok := parser.Cached("commandcalls").(*tsengine.Query)
	if !ok {
		if query, err = parser.CompileQuery(`(_) @node [(ERROR) (MISSING)] @error`); err != nil {
			return nil, false, "parser-unavailable"
		}
		query.CaptureNodeTypes()
		parser.SetCached("commandcalls", query)
	}
	tree, err := parser.Parse([]byte(text))
	if err != nil {
		return nil, false, "shell-parse-error"
	}
	defer tree.Close()
	matches, err := query.Run(tree)
	if err != nil {
		return nil, false, "shell-parse-error"
	}
	var nodes []shellNode
	invalid := false
	for _, match := range matches {
		for _, c := range match.Captures {
			if c.Name == "error" {
				invalid = true
				continue
			}
			nodes = append(nodes, shellNode{kind: c.Type, start: int(c.Node.StartByte), end: int(c.Node.EndByte)})
		}
	}
	// Outermost first, so the nearest open node is the parent.
	slices.SortStableFunc(nodes, func(a, b shellNode) int {
		if a.start != b.start {
			return a.start - b.start
		}
		return b.end - a.end
	})
	var open []int
	for i := range nodes {
		for len(open) > 0 && nodes[open[len(open)-1]].end < nodes[i].end {
			open = open[:len(open)-1]
		}
		if len(open) > 0 {
			parent := open[len(open)-1]
			nodes[parent].children = append(nodes[parent].children, i)
		}
		open = append(open, i)
	}
	return nodes, invalid, ""
}

func movesShell(name string) bool { return name == "cd" || name == "pushd" || name == "popd" }

func (s *shellCalls) text(i int) string { return s.src[s.nodes[i].start:s.nodes[i].end] }

func (s *shellCalls) movesUnder(i int) bool {
	if s.nodes[i].kind == "command_name" {
		return movesShell(s.text(i))
	}
	return slices.ContainsFunc(s.nodes[i].children, s.movesUnder)
}

// walk visits a node with the directory its shell is in.
func (s *shellCalls) walk(i int, dir *taskDir) {
	n := s.nodes[i]
	fork := func(child int) {
		copied := *dir
		s.walk(child, &copied)
	}
	lost := taskDir{unknown: "directory-changed"}
	switch n.kind {
	case "command":
		s.command(i, dir)
	case "subshell", "command_substitution", "process_substitution":
		inner := *dir
		for _, c := range n.children {
			s.walk(c, &inner)
		}
	case "pipeline":
		for _, c := range n.children {
			fork(c)
		}
	case "function_definition":
		inner := *dir
		if s.moved {
			inner = lost
		}
		for _, c := range n.children {
			s.walk(c, &inner)
		}
	case "if_statement", "while_statement", "for_statement", "c_style_for_statement", "case_statement":
		inner := *dir
		for _, c := range n.children {
			if kind := s.nodes[c].kind; kind == "elif_clause" || kind == "else_clause" || kind == "case_item" {
				fork(c)
				continue
			}
			s.walk(c, &inner)
		}
		if s.movesUnder(i) {
			*dir = lost
		}
	default:
		for at, c := range n.children {
			child := s.nodes[c]
			after := strings.TrimLeft(s.src[child.end:n.end], " \t")
			if n.kind != "list" && strings.HasPrefix(s.src[child.end:], " &") && !strings.HasPrefix(s.src[child.end:], " &&") ||
				strings.HasPrefix(after, "&") && !strings.HasPrefix(after, "&&") && !strings.HasPrefix(after, "&>") {
				fork(c)
				continue
			}
			if n.kind == "list" && at > 0 && strings.Contains(s.src[s.nodes[n.children[at-1]].end:child.start], "||") {
				fork(c)
				if s.movesUnder(c) {
					*dir = lost
				}
				continue
			}
			s.walk(c, dir)
		}
	}
}

// word returns a word's value, or false when the shell computes it.
func (s *shellCalls) word(i int) (string, bool) {
	raw := s.text(i)
	var out strings.Builder
	quote := byte(0)
	for at := 0; at < len(raw); at++ {
		c := raw[at]
		switch {
		case quote == '\'':
			if c == '\'' {
				quote = 0
				continue
			}
		case c == '\\' && at+1 < len(raw):
			next := raw[at+1]
			if next == '\n' {
				at++
				continue
			}
			if quote == 0 || strings.IndexByte("\"\\$`", next) >= 0 {
				at++
				c = next
			}
		case c == '$' || c == '`':
			return "", false
		case c == '"':
			quote ^= '"'
			continue
		case quote == 0 && c == '\'':
			quote = '\''
			continue
		case quote == 0 && (strings.IndexByte("*?[{(<>", c) >= 0 || c == '~' && at == 0):
			return "", false
		}
		out.WriteByte(c)
	}
	return out.String(), true
}

type callWord struct {
	value   string
	literal bool
}

func (s *shellCalls) command(i int, dir *taskDir) {
	var words []callWord
	at := -1
	for _, c := range s.nodes[i].children {
		kind := s.nodes[c].kind
		if kind == "variable_assignment" || strings.HasSuffix(kind, "_redirect") {
			// A substitution inside runs in its own shell.
			inner := *dir
			s.walk(c, &inner)
			continue
		}
		if at < 0 {
			at = s.nodes[c].start
		}
		value, literal := s.word(c)
		// Quotes do not fix what a tool fills in.
		literal = literal && !strings.Contains(value, computedPart)
		if !literal {
			value = s.text(c)
			// An assignment argument keeps its literal name.
			if name, _, ok := strings.Cut(s.text(c), "="); ok && assignmentName(name) {
				value, literal = name+"=", true
			}
		}
		words = append(words, callWord{value, literal})
		inner := *dir
		s.walk(c, &inner)
	}
	words = unwrapped(words)
	if len(words) == 0 {
		return
	}
	if !words[0].literal {
		s.r.gap(s.site.file, s.site.line(at), "computed-command")
		return
	}
	if wrapsCall(words) {
		s.r.gap(s.site.file, s.site.line(at), "wrapped-call")
		return
	}
	switch name := words[0].value; name {
	case "cd", "pushd":
		*dir = movedTo(*dir, words[1:])
	case "popd":
		*dir = taskDir{unknown: "directory-changed"}
	case ToolMake, ToolTask, ToolNPM, "pnpm", "yarn":
		for _, asked := range calledNames(name, words[1:]) {
			s.add(asked, *dir, s.site.line(at))
		}
	}
}

func (s *shellCalls) add(asked calledName, dir taskDir, line int) {
	for _, written := range asked.dirs {
		switch {
		case dir.unknown != "":
		case written == computedDir:
			dir = taskDir{unknown: "computed-directory"}
		case path.IsAbs(written):
			dir = taskDir{unknown: "outside-tree"}
		default:
			dir.path = path.Join(dir.path, written)
		}
	}
	if s.site.shell != "" && s.site.shell != "sh" && s.site.shell != "bash" {
		asked.reason = "shell-not-sh"
	}
	call := CommandCall{File: s.site.file, Line: line, Source: s.site.source, From: s.site.from, Tool: asked.tool, Name: asked.name}
	if s.site.mapped != nil && dir.unknown == "" {
		dir = s.site.mapped(dir.path)
	}
	s.r.resolve(&call, asked, dir)
	s.r.report.Calls = append(s.r.report.Calls, call)
}

func movedTo(from taskDir, words []callWord) taskDir {
	for len(words) > 0 && words[0].literal && (words[0].value == "-P" || words[0].value == "-L" || words[0].value == "--") {
		words = words[1:]
	}
	switch {
	case len(words) != 1 || !words[0].literal || words[0].value == "-":
		return taskDir{unknown: "computed-directory"}
	case path.IsAbs(words[0].value):
		return taskDir{unknown: "outside-tree"}
	case from.unknown != "":
		return from
	}
	from.path = path.Join(from.path, words[0].value)
	return from
}

func assignmentName(name string) bool {
	name = strings.TrimRight(name, ":+?")
	return name != "" && !strings.HasPrefix(name, "-") && !strings.ContainsAny(name, "$`\"' ")
}

// mentionOnly are commands whose arguments name a tool and do not run it.
const mentionOnly = " echo printf which type hash grep rg apt apt-get apk brew yum dnf choco pip pip3 cd pushd "

func toolWord(word string) bool {
	_, ok := calledOptions[word]
	return ok
}

// wrapsCall reports a command that may run one of the tools from its arguments.
func wrapsCall(words []callWord) bool {
	name, args := words[0].value, words[1:]
	named := slices.ContainsFunc(args, func(w callWord) bool { return toolWord(w.value) })
	switch {
	case toolWord(name):
		// The tools' own names after these subcommands are run, not asked for.
		return named && slices.ContainsFunc(args, func(w callWord) bool { return w.value == "exec" || w.value == "dlx" || w.value == "x" })
	case toolWord(path.Base(name)):
		return true
	case strings.Contains(mentionOnly, " "+name+" "):
		return false
	}
	switch path.Base(name) {
	case "sh", "bash", "zsh", "dash":
		if !slices.ContainsFunc(args, func(w callWord) bool {
			return strings.HasPrefix(w.value, "-") && !strings.HasPrefix(w.value, "--") && strings.Contains(w.value, "c")
		}) {
			return named
		}
	case "eval", "su", "ssh":
	default:
		return named
	}
	// These read a command line out of their arguments.
	return slices.ContainsFunc(args, func(w callWord) bool {
		return !w.literal || slices.ContainsFunc(strings.FieldsFunc(w.value, func(c rune) bool {
			return strings.ContainsRune(" \t\n;&|()", c)
		}), toolWord)
	})
}

// unwrapped drops the commands that only run the words after them.
func unwrapped(words []callWord) []callWord {
	for len(words) > 0 && words[0].literal {
		switch words[0].value {
		case "sudo", "env", "time", "nice", "nohup", "exec", "command":
		default:
			return words
		}
		wrapper := words[0].value
		words = words[1:]
		for len(words) > 0 && words[0].literal && (strings.HasPrefix(words[0].value, "-") || strings.Contains(words[0].value, "=")) {
			// command -v only looks a name up.
			if wrapper == "command" && (words[0].value == "-v" || words[0].value == "-V") {
				return nil
			}
			taken := 1
			if wrapper == "sudo" && words[0].value == "-u" || wrapper == "nice" && words[0].value == "-n" {
				taken = 2
			}
			words = words[min(taken, len(words)):]
		}
	}
	return words
}

// toolOptions is how one tool reads its options.
type toolOptions struct {
	dir, file, value, flag, selects, none []string
}

// packageFlags are the npm, pnpm and yarn options that take no value.
var packageFlags = []string{"-s", "--silent", "-q", "--quiet", "-g", "--global", "-y", "--yes", "-f", "--force", "--if-present",
	"--frozen-lockfile", "--immutable", "--prefer-offline", "--offline", "--ignore-scripts", "--stream", "--parallel"}

var calledOptions = map[string]toolOptions{
	ToolMake: {
		dir: []string{"-C", "--directory"}, file: []string{"-f", "--file", "--makefile"},
		value: []string{"-I", "-o", "-W", "--include-dir", "--old-file", "--what-if"},
		flag: []string{"-j", "-l", "-s", "-k", "-B", "-n", "-i", "-r", "-R", "-q", "-e", "-d", "-w", "-t", "-S", "-O", "--jobs",
			"--load-average", "--silent", "--quiet", "--keep-going", "--always-make", "--dry-run", "--just-print", "--ignore-errors",
			"--no-print-directory", "--print-directory", "--no-builtin-rules", "--no-builtin-variables", "--warn-undefined-variables",
			"--output-sync", "--debug", "--trace", "--environment-overrides", "--question", "--touch", "--no-keep-going"},
		none: []string{"-v", "--version", "-h", "--help"},
	},
	ToolTask: {
		dir: []string{"-d", "--dir"}, file: []string{"-t", "--taskfile"},
		value: []string{"-C", "--concurrency", "-o", "--output", "-I", "--interval", "--sort", "--output-group-begin", "--output-group-end"},
		flag: []string{"-f", "--force", "-p", "--parallel", "-s", "--silent", "-v", "--verbose", "-n", "--dry", "-y", "--yes", "-x",
			"--exit-code", "-w", "--watch", "-c", "--color", "-F", "--failfast", "--output-group-error-only", "--status"},
		selects: []string{"-g", "--global"},
		none:    []string{"-l", "--list", "-a", "--list-all", "--version", "-h", "--help", "-i", "--init", "--summary", "--completion"},
	},
	ToolNPM: {
		dir: []string{"-C", "--prefix"}, value: []string{"--loglevel", "--userconfig", "--cache", "--registry"},
		selects: []string{"-w", "--workspace", "-ws", "--workspaces"}, flag: packageFlags,
		none: []string{"-v", "--version", "-h", "--help"},
	},
	"pnpm": {
		dir: []string{"-C", "--dir"}, value: []string{"--loglevel", "--reporter"},
		selects: []string{"-r", "--recursive", "--filter", "-F", "-w", "--workspace-root", "--filter-prod"}, flag: packageFlags,
		none: []string{"-v", "--version", "-h", "--help"},
	},
	"yarn": {dir: []string{"--cwd"}, flag: packageFlags, none: []string{"-v", "--version", "-h", "--help"}},
}

// packageBuiltins are the pnpm and yarn commands that are not script names.
var packageBuiltins = map[string]string{
	"pnpm": " add approve-builds audit bin cache ci config create dedupe deploy dlx doctor env exec fetch i import init install it link list ln" +
		" ls outdated pack patch patch-commit prune publish rb rebuild remove rm root self-update server setup store un uninstall unlink up update version why licenses node ",
	"yarn": " add audit autoclean bin cache check config constraints create dedupe dlx exec explain generate-lock-entry global help import" +
		" info init install licenses link list login logout node npm outdated owner pack patch patch-commit plugin policies publish" +
		" rebuild remove search set stage tag team unlink unplug up upgrade upgrade-interactive version versions why ",
}

// calledNames reads the words after a tool's name. A computed word or an
// option that is not read makes every name of the line unknown.
func calledNames(tool string, words []callWord) []calledName {
	options := calledOptions[tool]
	base := calledName{tool: tool}
	spoil := func(reason string) {
		if base.reason == "" {
			base.reason = reason
		}
	}
	// npm, pnpm and yarn take a subcommand first; make and task take names.
	packages := tool != ToolMake && tool != ToolTask
	var names []string
	asked := func(name string) []calledName {
		out := base
		out.name = name
		return []calledName{out}
	}
	for i := 0; i < len(words); i++ {
		word := words[i]
		if !word.literal {
			spoil("computed-word")
			if slices.ContainsFunc(options.dir, func(o string) bool { return strings.HasPrefix(word.value, o) }) {
				base.dirs = append(base.dirs, computedDir)
			}
			continue
		}
		v := word.value
		if v == "--" {
			if tool == ToolMake {
				continue
			}
			break
		}
		if len(v) < 2 || v[0] != '-' {
			if !packages && strings.Contains(v, "=") {
				continue
			}
			names = append(names, v)
			// pnpm and yarn pass what follows a script name to the script.
			if (tool == "pnpm" || tool == "yarn") && v != "run" && v != "run-script" {
				break
			}
			continue
		}
		option, value, joined := strings.Cut(v, "=")
		if !strings.HasPrefix(v, "--") && len(v) > 2 && !slices.Contains(options.selects, option) {
			option, value, joined = v[:2], v[2:], true
		}
		takes := slices.Contains(options.dir, option) || slices.Contains(options.file, option) ||
			slices.Contains(options.value, option) || slices.Contains(options.selects, option) && (option == "-w" && tool == ToolNPM ||
			option == "--workspace" || option == "--filter" || option == "-F" || option == "--filter-prod")
		if takes && !joined && i+1 < len(words) {
			i++
			value = words[i].value
			if !words[i].literal {
				spoil("computed-word")
				value = computedDir
			}
		}
		switch {
		case slices.Contains(options.none, option):
			return nil
		case slices.Contains(options.selects, option):
			spoil("workspace-selection")
		case slices.Contains(options.dir, option):
			base.dirs = append(base.dirs, value)
		case slices.Contains(options.file, option):
			base.file = value
		case slices.Contains(options.value, option):
		case packages:
			// An unread option may take the next word, so no name is read after it.
			decided := len(names) > 1 || len(names) == 1 && names[0] != "run" && names[0] != "run-script"
			if !decided && !joined && !slices.Contains(options.flag, option) && !strings.HasPrefix(option, "--no-") &&
				i+1 < len(words) && (!words[i+1].literal || !strings.HasPrefix(words[i+1].value, "-")) {
				spoil("unread-option")
				return asked("")
			}
		case slices.Contains(options.flag, option):
			// make -j and -l may take a number as the next word.
			if tool == ToolMake && (v == "-j" || v == "-l") && i+1 < len(words) && strings.Trim(words[i+1].value, "0123456789.") == "" {
				i++
			}
		default:
			spoil("unread-option")
		}
	}
	if !packages {
		if len(names) == 0 {
			if tool == ToolTask && base.reason == "" {
				return asked("default")
			}
			return asked("")
		}
		var out []calledName
		for _, name := range names {
			out = append(out, asked(name)...)
		}
		return out
	}
	if len(names) == 0 {
		return nil
	}
	switch sub := names[0]; {
	case sub == "run" || sub == "run-script" || tool == ToolNPM && (sub == "rum" || sub == "urn"):
		switch {
		case len(names) > 1:
			return asked(names[1])
		case base.reason == "computed-word":
			return asked("")
		}
	case sub == "test" || sub == "start" || tool != "yarn" && (sub == "t" || tool == ToolNPM && sub == "tst"):
		if sub == "t" || sub == "tst" {
			sub = "test"
		}
		return asked(sub)
	case tool == ToolNPM && (sub == "stop" || sub == "restart"):
		return asked(sub)
	case tool == "yarn" && (sub == "workspace" || sub == "workspaces"):
		spoil("workspace-selection")
		return asked("")
	case tool != ToolNPM && !strings.Contains(packageBuiltins[tool], " "+sub+" "):
		base.shorthand = true
		return asked(sub)
	}
	return nil
}
