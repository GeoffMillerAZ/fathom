package view

import (
	"io/fs"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	makefileFamily = "makefile"
	taskfileFamily = "taskfile"
)

func isMakefileName(name string) bool {
	ext := path.Ext(name)
	return slices.Contains(makefileNames, path.Base(name)) || ext == ".mk" || ext == ".make"
}

func isTaskfileName(name string) bool { return slices.Contains(taskfileNames, path.Base(name)) }

// runFile is one Makefile or Taskfile: the links it writes, resolved later
// against the directory it runs in.
type runFile struct {
	file  FileResult
	sites []runSite
}

// runSite is one pointer written in a runFile. dir is a literal directory
// joined to the run directory. include marks a pointer whose target is read
// in the same run directory. A site with a reason has no target.
type runSite struct {
	key, edge, dir, target, runDir, reason, strategy string
	line                                             int
	include, makeDir, taskDir                        bool
	// same marks a make of the same Makefile, a pointer only after a cd.
	same bool
	// optional marks an include that may name no file.
	optional bool
	// sources is a task's sources list, and ignores its use_gitignore.
	sources *yaml.Node
	ignores bool
}

func makefileLinks(files []FileResult, byPath map[string][]FileResult, out []Link) []Link {
	return runLinks(makefileFamily, "make-dir", isMakefileName, parseMakefile, files, byPath, out)
}

func taskfileLinks(files []FileResult, byPath map[string][]FileResult, out []Link) []Link {
	return runLinks(taskfileFamily, "taskfile-dir", isTaskfileName, parseTaskfile, files, byPath, out)
}

// runLinks reads every file of a family. A file that another one includes
// runs in the includer's directory, and is assumed to run in its own when
// nothing in the tree includes it.
func runLinks(family, ownStrategy string, named func(string) bool, parseFile func(FileResult) ([]runSite, bool), files []FileResult, byPath map[string][]FileResult, out []Link) []Link {
	read := map[string]*runFile{}
	var order []string
	for _, file := range files {
		if !named(file.Path) {
			continue
		}
		sites, ok := parseFile(file)
		if !ok || unreadableLinkFile(file) || file.Src == nil {
			sites = []runSite{{edge: "includes", reason: "unreadable"}}
		}
		read[file.Path] = &runFile{file: file, sites: sites}
		order = append(order, file.Path)
	}
	slices.Sort(order)
	// dirs holds the run directories a file gets from its includers.
	dirs := map[string]map[string]bool{}
	unread := map[string]bool{}
	var spread func(name, dir string, unknown bool)
	spread = func(name, dir string, unknown bool) {
		unknown = unknown || len(dirs[name]) > 1
		for _, s := range read[name].sites {
			if !s.include || s.reason != "" {
				continue
			}
			next := path.Join(dir, s.dir, s.runDir)
			from := dir
			if s.strategy != "" {
				from = path.Dir(name)
			}
			target, reason := runTarget(family, s, from, byPath)
			if reason != "" || target == name {
				continue
			}
			if read[target] == nil {
				unread[target] = true
				continue
			}
			if dirs[target] == nil {
				dirs[target] = map[string]bool{}
			}
			if unknown || wordReason(s.runDir, false) != "" {
				if len(dirs[target]) < 2 {
					// An unknown directory is one more than any literal one.
					dirs[target]["{{"], dirs[target][path.Dir(target)] = true, true
					spread(target, next, true)
				}
				continue
			}
			if !dirs[target][next] && len(dirs[target]) < 2 {
				dirs[target][next] = true
				spread(target, next, false)
			}
		}
	}
	included := map[string]bool{}
	// hiders are the files with an include whose target is not known.
	var hiders []string
	for _, name := range order {
		for _, s := range read[name].sites {
			if s.include && (s.reason == "needs-render" || s.reason == "computed-path") {
				hiders = append(hiders, name)
			}
			if s.include && s.reason == "" {
				if target, reason := runTarget(family, s, path.Dir(name), byPath); reason == "" && target != name {
					included[target] = true
					if read[target] == nil {
						// Its includes were not read.
						hiders = append(hiders, name)
					}
				}
			}
		}
	}
	for _, name := range order {
		if included[name] && family == makefileFamily && slices.Contains(makefileNames, path.Base(name)) {
			// make also runs it where it is.
			if dirs[name] == nil {
				dirs[name] = map[string]bool{}
			}
			dirs[name][path.Dir(name)] = true
			spread(name, path.Dir(name), false)
		}
		if !included[name] {
			// An unresolved include may be the one that runs this file, in
			// another directory.
			hidden := slices.ContainsFunc(hiders, func(by string) bool {
				if by == name {
					return false
				}
				if family == makefileFamily {
					return !slices.Contains(makefileNames, path.Base(name))
				}
				return path.Dir(by) == "." && path.Dir(name) != "." || strings.HasPrefix(path.Dir(name), path.Dir(by)+"/")
			})
			if hidden {
				dirs[name] = map[string]bool{"{{": true, path.Dir(name): true}
			}
			spread(name, path.Dir(name), hidden)
		}
	}
	var tree *sourceTree
	for _, name := range order {
		f := read[name]
		base, strategy, baseReason := path.Dir(name), ownStrategy, ""
		if len(dirs[name]) > 0 {
			strategy = "includer-dir"
			for dir := range dirs[name] {
				base = dir
			}
			if len(dirs[name]) > 1 {
				baseReason = "computed-path"
			}
		}
		for _, s := range f.sites {
			link := Link{Family: family, Edge: s.edge, From: LinkEnd{Path: name, Key: s.key}, Strategy: strategy, Line: s.line, Status: "unknown"}
			if s.strategy != "" {
				link.Strategy = s.strategy
			}
			if s.sources != nil {
				dir := path.Join(base, s.dir)
				switch {
				case baseReason != "":
					link.Reason = baseReason
				case wordReason(s.dir, false) != "":
					link.Reason = wordReason(s.dir, false)
				case rootedComposeInclude(s.dir) || !fs.ValidPath(dir):
					link.Reason = "outside-tree"
				default:
					if tree == nil {
						tree = newSourceTree(byPath)
					}
					out = append(out, tree.links(link, dir, s)...)
					continue
				}
				out = append(out, link)
				continue
			}
			switch {
			case s.reason != "":
				link.Reason = s.reason
			case baseReason != "" && s.strategy == "":
				link.Reason = baseReason
			default:
				dir := base
				if s.strategy != "" {
					dir = path.Dir(name)
				}
				target, reason := runTarget(family, s, dir, byPath)
				if link.Reason = reason; reason == "" {
					link.Status, link.To = "linked", &LinkEnd{Path: target}
				}
				// A .mk file that nothing includes has an unknown run directory.
				ownDir := family == taskfileFamily || s.strategy != "" || len(dirs[name]) > 0 ||
					slices.Contains(makefileNames, path.Base(name))
				lookedUp := s.edge != "runs" || s.makeDir || s.taskDir || scriptSuffix(target) ||
					isMakefileName(target) || isTaskfileName(target)
				if ownDir && lookedUp && !s.optional && s.edge != readsEdge && !(family == makefileFamily && madeByRule(read, s.target, target)) {
					link.missingIfAbsent(byPath, target)
				}
			}
			out = append(out, link)
		}
	}
	// An included file of another name is linked but its commands are not read.
	for name := range unread {
		out = append(out, Link{Family: family, Edge: "includes", From: LinkEnd{Path: name}, Strategy: "includer-dir", Status: "unknown", Reason: "unreadable"})
	}
	return out
}

// madeByRule reports that some Makefile of the tree has a rule that may make
// the file, so make builds it before it reads it.
func madeByRule(read map[string]*runFile, written, target string) bool {
	for _, f := range read {
		for _, symbol := range f.file.Result.Symbols {
			if symbol.Kind != "MakeTarget" && symbol.Kind != "MakePatternRule" {
				continue
			}
			prefix, suffix, pattern := strings.Cut(path.Clean(symbol.Name), "%")
			for _, name := range []string{path.Clean(written), target} {
				if name == prefix || pattern && strings.HasPrefix(name, prefix) && strings.HasSuffix(name, suffix) {
					return true
				}
			}
		}
	}
	return false
}

// runTarget is the tree file a site names when it runs in base. A path that
// the tree does not hold comes back with its reason.
func runTarget(family string, s runSite, base string, byPath map[string][]FileResult) (string, string) {
	if rootedComposeInclude(s.target) || rootedComposeInclude(s.dir) {
		return "", "outside-tree"
	}
	target := path.Join(base, s.dir, s.target)
	if !fs.ValidPath(target) {
		return "", "outside-tree"
	}
	var names []string
	switch {
	case s.makeDir:
		names = makefileNames
	case s.taskDir && len(byPath[target]) == 0:
		names = taskfileNames
	}
	if names != nil {
		for _, name := range names {
			if candidate := path.Join(target, name); len(byPath[candidate]) > 0 {
				target = candidate
				break
			}
		}
	}
	matches := byPath[target]
	switch {
	case len(matches) == 0 && unreadableLinkParent(byPath, target):
		return "", "unreadable"
	case len(matches) == 0:
		switch ext := path.Ext(target); {
		case s.makeDir:
			target = path.Join(target, "Makefile")
		case s.taskDir && ext != ".yml" && ext != ".yaml":
			target = path.Join(target, "Taskfile.yml")
		}
		return target, reasonAbsent
	case len(matches) > 1:
		return "", "ambiguous"
	case matches[0].Err != "":
		return "", "unreadable"
	case names != nil && target == path.Join(base, s.dir, s.target):
		return "", "target-not-in-tree"
	}
	return target, ""
}

func symbolKey(file FileResult, name string) string {
	for _, s := range file.Result.Symbols {
		if s.Name == name && (s.Kind == "MakeTarget" || s.Kind == "MakePatternRule" || s.Kind == "TaskfileTask") {
			return s.Key
		}
	}
	return ""
}

func parseMakefile(file FileResult) ([]runSite, bool) {
	var sites []runSite
	lines := strings.Split(strings.ReplaceAll(string(file.Src), "\r\n", "\n"), "\n")
	oneShell := slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, ".ONESHELL:") })
	depth, inRule, key, changedDir := 0, false, "", false
	recipe := func(text string, line int) {
		text = strings.TrimLeft(text, " \t@+-")
		if !oneShell {
			changedDir = false
		}
		var found []runSite
		found, changedDir = commandSites(text, true, changedDir)
		for _, s := range found {
			s.key, s.line = key, line
			sites = append(sites, s)
		}
	}
	for i := 0; i < len(lines); i++ {
		text, line := lines[i], i+1
		for continued(text) && i+1 < len(lines) {
			i++
			text = text[:len(text)-1] + " " + strings.TrimPrefix(lines[i], "\t")
		}
		words := strings.Fields(text)
		first := ""
		if len(words) > 0 {
			first = words[0]
		}
		for _, w := range words {
			if w != "override" && w != "export" && w != "private" {
				first = w
				break
			}
		}
		switch {
		case first == "define" && !strings.HasPrefix(text, "\t"):
			depth++
			continue
		case depth > 0:
			if first == "endef" {
				depth--
			}
			continue
		case strings.HasPrefix(text, "\t") && inRule:
			recipe(text, line)
			continue
		}
		text = makeComment(text)
		words = strings.Fields(text)
		if len(words) == 0 {
			continue
		}
		if !strings.HasPrefix(text, "\t") || !inRule {
			// $(shell ..) and != run when make reads the line.
			head, _, _ := strings.Cut(text, ";")
			bodies := substitutions(head, true)
			if _, command, ok := strings.Cut(head, "!="); ok {
				bodies = append(bodies, command)
			}
			for _, body := range bodies {
				found, _ := commandSites(body, true, false)
				for _, s := range found {
					s.line = line
					sites = append(sites, s)
				}
			}
		}
		switch words[0] {
		case "include", "-include", "sinclude":
			inRule = false
			for _, w := range shellWords(strings.Join(words[1:], " ")) {
				s := runSite{edge: "includes", target: w.text, include: true, line: line, reason: wordReason(w.text, true),
					optional: words[0] != "include"}
				sites = append(sites, s)
			}
			continue
		case "ifeq", "ifneq", "ifdef", "ifndef", "else", "endif":
			continue
		}
		head, inline, hasInline := strings.Cut(text, ";")
		colon := strings.IndexByte(head, ':')
		assign := strings.IndexByte(head, '=')
		inRule = colon >= 0 && (assign < 0 || colon < assign && !strings.HasPrefix(strings.TrimLeft(head[colon:], ":"), "="))
		if !inRule {
			continue
		}
		key, changedDir = "", false
		if targets := strings.Fields(head[:colon]); len(targets) > 0 {
			key = symbolKey(file, targets[0])
		}
		if hasInline {
			recipe(inline, line)
		}
	}
	return sites, true
}

func continued(line string) bool {
	return (len(line)-len(strings.TrimRight(line, `\`)))%2 == 1
}

func makeComment(line string) string {
	for i := 0; i < len(line); i++ {
		if line[i] == '#' && (i == 0 || line[i-1] != '\\') {
			return line[:i]
		}
	}
	return line
}

func parseTaskfile(file FileResult) ([]runSite, bool) {
	var doc yaml.Node
	if yaml.Unmarshal(file.Src, &doc) != nil {
		return nil, false
	}
	var root *yaml.Node
	if len(doc.Content) > 0 {
		root = doc.Content[0]
	}
	var sites []runSite
	includeDirs := map[int]*yaml.Node{}
	optional := map[int]bool{}
	if includes := yamlValue(root, "includes"); includes != nil && includes.Kind == yaml.MappingNode {
		for i := 1; i < len(includes.Content); i += 2 {
			if value := includes.Content[i]; value.Kind == yaml.MappingNode {
				if file := yamlValue(value, "taskfile"); file != nil {
					includeDirs[includes.Content[i-1].Line] = yamlValue(value, "dir")
					includeDirs[file.Line] = yamlValue(value, "dir")
					flag := yamlValue(value, "optional")
					// The reference is on the include's name or on its taskfile.
					optional[includes.Content[i-1].Line] = flag != nil && flag.Value != "false"
					optional[file.Line] = flag != nil && flag.Value != "false"
				}
			}
		}
	}
	for _, ref := range file.Result.References {
		if ref.Edge != "includes" || ref.Strategy != "repo-path" {
			continue
		}
		raw := ref.Raw
		if raw == "" {
			raw = ref.To
		}
		s := runSite{edge: "includes", target: raw, line: ref.Line, strategy: "repo-path", include: true, taskDir: true, optional: optional[ref.Line]}
		if strings.Contains(raw, "://") || strings.HasPrefix(raw, "git@") {
			s.reason = "remote"
		} else {
			s.reason = wordReason(raw, false)
		}
		// The included tasks run in the include's dir, else in this one.
		if dir := includeDirs[ref.Line]; dir != nil {
			s.runDir = dir.Value
		}
		sites = append(sites, s)
	}
	// shell reads one command string of the file.
	shell := func(key, dir string, cmd *yaml.Node) {
		if cmd == nil || cmd.Kind != yaml.ScalarNode {
			return
		}
		shellLines(cmd, false, func(_ string, at int, found []runSite) {
			for _, s := range found {
				s.key, s.line, s.dir = key, at, dir
				if r := wordReason(dir, false); r != "" && s.reason == "" {
					s.reason = r
				}
				sites = append(sites, s)
			}
		})
	}
	// variables reads the sh: entries of a vars or env map.
	variables := func(key, dir string, node *yaml.Node) {
		for _, name := range []string{"vars", "env"} {
			if m := yamlValue(node, name); m != nil && m.Kind == yaml.MappingNode {
				for i := 1; i < len(m.Content); i += 2 {
					shell(key, dir, yamlValue(m.Content[i], "sh"))
				}
			}
		}
	}
	sites = append(sites, taskReadSites(file, root)...)
	variables("", "", root)
	tasks := yamlValue(root, "tasks")
	if tasks == nil || tasks.Kind != yaml.MappingNode {
		return sites, true
	}
	for i := 0; i+1 < len(tasks.Content); i += 2 {
		name, task := tasks.Content[i].Value, tasks.Content[i+1]
		dir := ""
		var cmds []*yaml.Node
		switch task.Kind {
		case yaml.ScalarNode:
			cmds = []*yaml.Node{task}
		case yaml.SequenceNode:
			cmds = task.Content
		case yaml.MappingNode:
			if d := yamlValue(task, "dir"); d != nil {
				dir = d.Value
			}
			if c := yamlValue(task, "cmd"); c != nil {
				cmds = append(cmds, c)
			}
			if c := yamlValue(task, "cmds"); c != nil && c.Kind == yaml.SequenceNode {
				cmds = append(cmds, c.Content...)
			}
		}
		key := symbolKey(file, name)
		variables(key, dir, task)
		for _, name := range []string{"preconditions", "status"} {
			if list := yamlValue(task, name); list != nil && list.Kind == yaml.SequenceNode {
				for _, entry := range list.Content {
					if entry.Kind == yaml.MappingNode {
						entry = yamlValue(entry, "sh")
					}
					shell(key, dir, entry)
				}
			}
		}
		for _, cmd := range cmds {
			if cmd.Kind == yaml.MappingNode {
				if d := yamlValue(cmd, "defer"); d != nil {
					cmd = d
				}
				if c := yamlValue(cmd, "cmd"); c != nil {
					cmd = c
				}
			}
			shell(key, dir, cmd)
		}
	}
	return sites, true
}

// shellLines reads one block of shell lines and gives each command line with
// its line number and the calls it writes. skipDocuments goes past the body of
// a here-document, and one that never ends is unknown. Without it the lines
// after one are unknown.
func shellLines(cmd *yaml.Node, skipDocuments bool, visit func(text string, at int, found []runSite)) {
	line := cmd.Line
	if cmd.Style == yaml.LiteralStyle {
		line++
	}
	changedDir, opened := false, 0
	var documents []hereDocument
	unknown := runSite{edge: "runs", reason: "computed-path"}
	lines := strings.Split(cmd.Value, "\n")
	for j := 0; j < len(lines); j++ {
		text, at := lines[j], line
		if cmd.Style == yaml.LiteralStyle {
			at += j
		}
		if len(documents) > 0 {
			if documents[0].tabs {
				text = strings.TrimLeft(text, "\t")
			}
			if text == documents[0].end {
				documents = documents[1:]
			}
			continue
		}
		// A backslash joins the next line, which keeps its own number.
		for strings.HasSuffix(text, `\`) && j+1 < len(lines) {
			j++
			text = text[:len(text)-1] + " " + lines[j]
		}
		command := text
		if skipDocuments {
			command = actionVar.ReplaceAllLiteralString(workspaceVar.ReplaceAllLiteralString(text, workflowRoot), actionRoot)
		}
		var found []runSite
		found, changedDir = commandSites(command, false, changedDir)
		if !skipDocuments {
			// The lines after a here-document are data, not commands.
			if strings.Contains(text, "<<") {
				visit(command, at, append(found, unknown))
				return
			}
			visit(command, at, found)
			continue
		}
		// A substitution that a later line closes starts its command here.
		if i := strings.LastIndex(command, "$("); i >= 0 && !strings.Contains(command[i:], ")") {
			inner, _ := commandSites(command[i+2:], false, changedDir)
			found = append(found, inner...)
		}
		docs, unread := hereDocuments(text)
		if unread {
			visit(command, at, append(found, unknown))
			return
		}
		documents, opened = docs, at
		visit(command, at, found)
	}
	if len(documents) > 0 {
		visit("", opened, []runSite{unknown})
	}
}

func yamlValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

// wordReason is why a written path cannot be read as a path, or "".
func wordReason(word string, make bool) string {
	switch {
	case strings.Contains(word, "{{"), make && strings.Contains(strings.ReplaceAll(word, "$$", ""), "$"):
		return "needs-render"
	case strings.ContainsAny(word, "$*?[`~"):
		return "computed-path"
	}
	return ""
}

type shellWord struct {
	text string
	// sep ends a simple command. redirect marks < and >.
	sep, redirect bool
}

// shellWords splits one line into words, command separators and redirects. It
// keeps $(..), ${..} and {{..}} inside their word and drops quotes and a
// trailing comment.
func shellWords(line string) []shellWord {
	var words []shellWord
	var word strings.Builder
	quote, open, has := byte(0), 0, false
	flush := func() {
		if has {
			words = append(words, shellWord{text: word.String()})
		}
		word.Reset()
		has = false
	}
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case open > 0:
			switch c {
			case '(', '{':
				open++
			case ')', '}':
				open--
			}
		case (c == '$' || c == '{') && i+1 < len(line) && (line[i+1] == '(' || line[i+1] == '{'):
			open, has = 1, true
			word.WriteByte(c)
			i++
			c = line[i]
		case quote != 0:
			if c == quote {
				quote = 0
				continue
			}
		case c == '"' || c == '\'':
			quote, has = c, true
			continue
		case c == ' ' || c == '\t':
			flush()
			continue
		case c == '#' && !has:
			return words
		case c == '<' || c == '>':
			flush()
			for i+1 < len(line) && strings.IndexByte("<>&", line[i+1]) >= 0 {
				i++
			}
			words = append(words, shellWord{redirect: true})
			continue
		case strings.IndexByte(";&|()", c) >= 0:
			flush()
			words = append(words, shellWord{sep: true})
			continue
		}
		word.WriteByte(c)
		has = true
	}
	flush()
	return words
}

// commandSites reads the simple commands of one line. changedDir says an
// earlier command moved the directory, and is returned updated.
func commandSites(line string, make bool, changedDir bool) ([]runSite, bool) {
	var sites []runSite
	var command []string
	skip := false
	end := func() {
		s, ok, cd := classifyCommand(command, make)
		if ok && (!s.same || changedDir) {
			if changedDir && s.reason == "" {
				s.reason = "computed-path"
			}
			sites = append(sites, s)
		}
		changedDir = changedDir || cd
		command = command[:0]
	}
	for _, w := range shellWords(line) {
		switch {
		case w.sep:
			skip = false
			end()
		case w.redirect:
			skip = true
		case skip:
			skip = false
		default:
			command = append(command, w.text)
		}
	}
	end()
	for _, body := range substitutions(line, make) {
		inner, _ := commandSites(body, make, changedDir)
		sites = append(sites, inner...)
	}
	return sites, changedDir
}

// substitutions are the commands a line runs inside another word: $(shell ..)
// and $$(..) for make, $(..) for a shell. Nested ones are read from their body.
func substitutions(line string, make bool) []string {
	var bodies []string
	single := false
	for i := 0; i < len(line); i++ {
		rest := line[i:]
		start := 0
		switch {
		case make && (strings.HasPrefix(rest, "$(shell ") || strings.HasPrefix(rest, "${shell ")):
			start = len("$(shell ")
		case make && strings.HasPrefix(rest, "$$(") && !single:
			start = 3
		case !make && strings.HasPrefix(rest, "$(") && !single:
			start = 2
		case rest[0] == '\'':
			single = !single
			continue
		default:
			continue
		}
		depth, j := 1, start
		for ; j < len(rest) && depth > 0; j++ {
			switch rest[j] {
			case '(', '{':
				depth++
			case ')', '}':
				depth--
			}
		}
		if depth == 0 {
			bodies = append(bodies, rest[start:j-1])
			i += j - 1
		}
	}
	return bodies
}

func scriptSuffix(word string) bool {
	return slices.Contains([]string{".sh", ".bash", ".py"}, path.Ext(word))
}

// wrappers run a command named in their arguments, in a way not read here.
var wrappers = []string{"sudo", "doas", "su", "xargs", "find", "timeout", "nice", "ionice", "stdbuf", "setsid", "flock", "watch", "chroot", "eval", "ssh", "docker", "npx", "uv", "poetry"}

// scriptWord reports that an argument names a script.
func scriptWord(arg string) bool {
	return slices.ContainsFunc(strings.Fields(arg), func(w string) bool {
		return scriptSuffix(w) || strings.HasPrefix(w, "./")
	})
}

// systemProgram names a shell, env or Python written with its system path by its name.
func systemProgram(word string) string {
	switch base := path.Base(word); base {
	case "bash", "sh", "env", "python", "python3":
		if dir := path.Dir(word); dir == "/bin" || dir == "/usr/bin" || dir == "/usr/local/bin" {
			return base
		}
	}
	return word
}

// classifyCommand reports the script or Makefile one simple command runs, and
// whether it changes the directory. A bare command name is not a link.
func classifyCommand(words []string, make bool) (runSite, bool, bool) {
	for len(words) > 0 {
		words[0] = systemProgram(words[0])
		switch w := words[0]; {
		case slices.Contains([]string{"if", "then", "elif", "else", "while", "until", "do", "!", "{", "exec", "time", "nohup", "command", "env"}, w):
		case strings.Index(w, "=") > 0 && !strings.ContainsAny(w[:strings.Index(w, "=")], "/$({ "):
		default:
			return classifyRun(words, make)
		}
		words = words[1:]
	}
	return runSite{}, false, false
}

func classifyRun(words []string, make bool) (runSite, bool, bool) {
	name, args := words[0], words[1:]
	script := func(target string) (runSite, bool, bool) {
		return runSite{edge: "runs", target: target, reason: wordReason(target, make)}, true, false
	}
	unknown := func(reason string) (runSite, bool, bool) {
		return runSite{edge: "runs", reason: reason}, true, false
	}
	switch {
	case name == "cd" || name == "pushd" || name == "popd":
		return runSite{}, false, true
	case make && (name == "$(MAKE)" || name == "${MAKE}" || name == "make"):
		return classifyMake(args)
	case name == "source" || name == ".":
		if len(args) > 0 {
			return script(args[0])
		}
	case name == "bash" || name == "sh" || name == "python" || name == "python3":
		python := strings.HasPrefix(name, "python")
		for i := 0; i < len(args); i++ {
			switch arg := args[i]; {
			case python && arg == "-m":
				return runSite{}, false, false
			case strings.HasPrefix(arg, "--"):
			case strings.HasPrefix(arg, "-") || !python && strings.HasPrefix(arg, "+"):
				if strings.Contains(arg, "c") {
					return unknown("computed-path")
				}
				// These flags take the next word as their value.
				if python && (arg == "-W" || arg == "-X") || !python && strings.ContainsAny(arg[len(arg)-1:], "oO") {
					i++
				}
			default:
				return script(arg)
			}
		}
	case slices.Contains(wrappers, name) || strings.HasPrefix(name, "-"):
		if slices.ContainsFunc(args, scriptWord) {
			return unknown("computed-path")
		}
	case wordReason(name, make) != "":
		if scriptSuffix(name) || strings.Contains(name[strings.LastIndexAny(name, ")}")+1:], "/") {
			return unknown(wordReason(name, make))
		}
		if i := slices.IndexFunc(args, scriptSuffix); i >= 0 {
			return unknown(wordReason(name, make))
		}
	case strings.HasPrefix(name, "./") || strings.HasPrefix(name, "../") || strings.Contains(name, "/") && scriptSuffix(name):
		return script(name)
	}
	return runSite{}, false, false
}

// classifyMake reads the -C and -f of a recursive make. Without either it
// runs the same Makefile, which is no link.
func classifyMake(args []string) (runSite, bool, bool) {
	dir, file := "", ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		next := func(attached string) string {
			if attached == "" && i+1 < len(args) {
				i++
				return args[i]
			}
			return attached
		}
		switch {
		case strings.HasPrefix(arg, "--"):
			long, v, _ := strings.Cut(arg, "=")
			switch long {
			case "--directory":
				dir = path.Join(dir, next(v))
			case "--file", "--makefile":
				file = next(v)
			}
		case strings.HasPrefix(arg, "-"):
			// Grouped flags: the first one that takes a value ends the group.
			if j := strings.IndexAny(arg, "CfIoWjlOE"); j > 0 {
				switch arg[j] {
				case 'C':
					dir = path.Join(dir, next(arg[j+1:]))
				case 'f':
					file = next(arg[j+1:])
				case 'I', 'o', 'W', 'E':
					next(arg[j+1:])
				}
			}
		}
	}
	s := runSite{edge: "runs", dir: dir, target: file}
	if file == "" {
		if dir == "" {
			return runSite{edge: "runs", same: true}, true, false
		}
		s.dir, s.target, s.makeDir = "", dir, true
	} else {
		// make -f reads the file in the same directory, so it runs there.
		s.include = true
	}
	if r := wordReason(dir, true); r != "" {
		s.reason = r
	} else if r := wordReason(file, true); r != "" {
		s.reason = r
	}
	return s, true, false
}
