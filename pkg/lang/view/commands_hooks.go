package view

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// The names lefthook looks for in a folder, in its order.
var (
	lefthookNames      = yamlNames("lefthook", ".lefthook", ".config/lefthook")
	lefthookLocalNames = yamlNames("lefthook-local", ".lefthook-local", ".config/lefthook-local")
	lefthookOtherNames = []string{"lefthook.toml", "lefthook.json", ".lefthook.toml", ".lefthook.json",
		".config/lefthook.toml", ".config/lefthook.json"}
)

func yamlNames(stems ...string) []string {
	var out []string
	for _, stem := range stems {
		out = append(out, stem+".yml", stem+".yaml")
	}
	return out
}

// lefthookFolder is the folder a lefthook file configures, when name is one of
// names.
func lefthookFolder(name string, names []string) (string, bool) {
	dir, base := path.Dir(name), path.Base(name)
	if path.Base(dir) == ".config" {
		dir, base = path.Dir(dir), ".config/"+base
	}
	return dir, slices.Contains(names, base) && !installedPath(name)
}

// scriptFolders hold the extensionless files that are read for a shebang.
var scriptFolders = []string{".githooks", ".husky", ".lefthook", "scripts", "bin"}

func shellCandidate(name string) bool {
	if installedPath(name) {
		return false
	}
	switch path.Ext(path.Base(name)) {
	case ".sh", ".bash":
		return true
	case "":
		return slices.ContainsFunc(strings.Split(path.Dir(name), "/"), func(dir string) bool {
			return slices.Contains(scriptFolders, dir)
		})
	}
	return false
}

// shebang is the interpreter a script's first line names, or "".
func shebang(src []byte) string {
	line, _, _ := strings.Cut(string(src[:min(len(src), 256)]), "\n")
	line, ok := strings.CutPrefix(line, "#!")
	words := strings.Fields(line)
	if !ok || len(words) == 0 {
		return ""
	}
	if path.Base(words[0]) == "env" {
		for _, word := range words[1:] {
			if !strings.HasPrefix(word, "-") && !strings.Contains(word, "=") {
				return path.Base(word)
			}
		}
	}
	return path.Base(words[0])
}

func interpreterName(name string) string {
	if name == "dash" {
		return "sh"
	}
	return name
}

// shellFile reads the calls of one script. named is set for a lefthook script,
// which is read whatever its name, with the runner its config gives.
func (r *callReader) shellFile(name string, named bool, runner string) {
	src, reason := r.source.read(name)
	if reason != "" {
		r.gap(name, 0, reason)
		return
	}
	shell := interpreterName(shebang(src))
	if ext := path.Ext(path.Base(name)); ext != ".sh" && ext != ".bash" {
		if named && runner != "" {
			shell = interpreterName(path.Base(runner))
		}
		if shell != "sh" && shell != "bash" {
			if named {
				r.gap(name, 0, "shell-not-sh")
			}
			return
		}
	}
	text := string(src)
	r.scriptFromEither(scriptSite{file: name, source: CallInShell, text: text, shell: shell,
		line: func(at int) int { return 1 + strings.Count(text[:at], "\n") }}, path.Dir(name))
}

// scriptFromEither reads a script that runs where its caller stands. It resolves
// each call from the root and from folder, and keeps what both answer.
func (r *callReader) scriptFromEither(site scriptSite, folder string) {
	start := len(r.report.Calls)
	site.dir = taskDir{path: ".", rooted: true}
	r.script(site)
	if folder == "." {
		return
	}
	middle := len(r.report.Calls)
	site.dir.path = folder
	r.script(site)
	calls := r.report.Calls[start:middle]
	for i, other := range r.report.Calls[middle:] {
		call := &calls[i]
		if call.Dir != other.Dir {
			call.Dir = ""
		}
		if call.Status != other.Status || call.Entry != other.Entry || call.Reason != other.Reason {
			call.Status, call.Reason, call.Entry, call.TargetFile, call.TargetLine = CallUnknown, "run-directory", "", "", 0
		}
	}
	r.report.Calls = r.report.Calls[:middle]
}

// lefthookPlaceholder is a word lefthook replaces, such as {staged_files}. The
// first group keeps a shell's ${NAME} apart.
var lefthookPlaceholder = regexp.MustCompile(`(^|[^$])(\{[A-Za-z0-9_-]+\})`)

// stripPlaceholders replaces each lefthook placeholder with a variable.
func stripPlaceholders(text string) (string, []int) {
	var out strings.Builder
	var origin []int
	at := 0
	keep := func(to int) {
		out.WriteString(text[at:to])
		for ; at < to; at++ {
			origin = append(origin, at)
		}
	}
	for _, m := range lefthookPlaceholder.FindAllStringSubmatchIndex(text, -1) {
		keep(m[4])
		out.WriteString(computedPart)
		for range len(computedPart) {
			origin = append(origin, m[4])
		}
		at = m[5]
	}
	keep(len(text))
	return out.String(), origin
}

// lefthookScript is a script file a lefthook config runs.
type lefthookScript struct{ hook, name, runner string }

type lefthookConfig struct {
	r       *callReader
	file    string
	folder  string
	src     []byte
	scripts []lefthookScript
}

// run reads the calls of one run string, which lefthook starts in root.
func (c *lefthookConfig) run(node *yaml.Node, from, root string) {
	if node == nil || node.Kind != yaml.ScalarNode {
		return
	}
	dir := taskDir{path: path.Join(c.folder, root), rooted: true}
	switch writtenPath(root) {
	case "":
	case "absolute":
		dir = taskDir{unknown: "outside-tree"}
	default:
		dir = taskDir{unknown: "computed-directory"}
	}
	if strings.Contains(root, "{") {
		dir = taskDir{unknown: "computed-directory"}
	}
	c.r.script(scriptSite{file: c.file, source: CallInLefthook, text: node.Value, dir: dir,
		line: scalarLines(c.src, node), from: from})
}

// conditions reads the commands skip and only run, at the root.
func (c *lefthookConfig) conditions(owner *yaml.Node, from string) {
	for _, key := range []string{"skip", "only"} {
		if list := c.r.field(owner, key); list != nil && list.Kind == yaml.SequenceNode {
			for _, item := range list.Content {
				c.run(c.r.field(item, "run"), from, "")
			}
		}
	}
}

func (c *lefthookConfig) rootOf(node *yaml.Node, root string) string {
	if own := c.r.field(node, "root"); own != nil && own.Value != "" {
		return own.Value
	}
	return root
}

func (c *lefthookConfig) jobs(list *yaml.Node, hook, root string, depth int) {
	if list == nil || list.Kind != yaml.SequenceNode || depth > maxTaskDepth {
		return
	}
	for _, node := range list.Content {
		from, at := hook, c.rootOf(node, root)
		if name := c.r.field(node, "name"); name != nil && name.Value != "" {
			from = hook + "." + name.Value
		}
		c.run(c.r.field(node, "run"), from, at)
		c.conditions(node, from)
		c.script(hook, c.r.field(node, "script"), c.r.field(node, "runner"))
		c.jobs(c.r.field(c.r.field(node, "group"), "jobs"), hook, at, depth+1)
	}
}

func (c *lefthookConfig) script(hook string, name, runner *yaml.Node) {
	if name == nil || name.Value == "" {
		return
	}
	script := lefthookScript{hook: hook, name: name.Value}
	if runner != nil {
		if words := strings.Fields(runner.Value); len(words) > 0 {
			script.runner = words[0]
		}
	}
	c.scripts = append(c.scripts, script)
}

// readLefthookCalls reads the calls of one lefthook config and returns the
// script files it names with their runners.
func (r *callReader) readLefthookCalls(name, folder string, src []byte) map[string]string {
	var document yaml.Node
	if yaml.Unmarshal(src, &document) != nil {
		r.gap(name, 0, "invalid-yaml")
		return nil
	}
	if len(document.Content) == 0 {
		return nil
	}
	r.budget = maxTaskNodes
	top, ok := yamlMembers(document.Content[0], &r.budget)
	if !ok {
		r.gap(name, document.Content[0].Line, "not-read")
		return nil
	}
	c := &lefthookConfig{r: r, file: name, folder: folder, src: src}
	sources := ".lefthook"
	for _, pair := range top {
		hook, node := pair[0].Value, yamlTarget(pair[1])
		switch hook {
		case "extends", "remotes":
			r.gap(name, pair[0].Line, "lefthook-merged")
			continue
		case "source_dir":
			sources = node.Value
			continue
		}
		if node.Kind != yaml.MappingNode {
			continue
		}
		c.conditions(node, hook)
		for _, command := range r.members(r.field(node, "commands")) {
			from, body := hook+"."+command[0].Value, yamlTarget(command[1])
			c.run(r.field(body, "run"), from, c.rootOf(body, ""))
			c.conditions(body, from)
		}
		c.jobs(r.field(node, "jobs"), hook, "", 0)
		c.jobs(r.field(node, "setup"), hook, "", 0)
		for _, script := range r.members(r.field(node, "scripts")) {
			c.script(hook, script[0], r.field(script[1], "runner"))
		}
	}
	scripts := map[string]string{}
	for _, s := range c.scripts {
		scripts[path.Join(folder, sources, s.hook, s.name)] = s.runner
	}
	return scripts
}

// hookAndScriptCalls reads the lefthook configs, then every shell file.
func (r *callReader) hookAndScriptCalls(names []string) {
	named := map[string]string{}
	for _, name := range names {
		if folder, ok := lefthookFolder(name, lefthookLocalNames); ok {
			r.gap(name, 0, "lefthook-merged")
			r.dirs[folder] = true
		}
		if _, ok := lefthookFolder(name, lefthookOtherNames); ok {
			r.gap(name, 0, "lefthook-format")
		}
		folder, ok := lefthookFolder(name, lefthookNames)
		if !ok {
			continue
		}
		if r.source.first(folder, lefthookNames) != name {
			r.gap(name, 0, "shadowed-lefthook")
			continue
		}
		src, reason := r.source.read(name)
		if reason != "" {
			r.gap(name, 0, reason)
			continue
		}
		for script, runner := range r.readLefthookCalls(name, folder, src) {
			named[script] = runner
		}
	}
	for _, name := range names {
		if _, ok := named[name]; !ok && shellCandidate(name) {
			r.shellFile(name, false, "")
		}
	}
	for name, runner := range named {
		r.shellFile(name, true, runner)
	}
}
