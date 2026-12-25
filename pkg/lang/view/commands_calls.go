package view

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"io/fs"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// The status of one command call.
const (
	CallLinked  = "linked"
	CallMissing = "missing"
	CallUnknown = "unknown"
)

// The places ReadCommandCalls reads calls from.
const (
	CallInActions   = "actions"
	CallInNPMScript = "npm-script"
	CallInTaskfile  = "taskfile"
	CallInLefthook  = "lefthook"
	CallInShell     = "shell"
	CallInFence     = "markdown-fence"
	CallInSpan      = "markdown-span"
	CallInGitLab    = "gitlab-ci"
	CallInDocker    = "dockerfile"
)

// CommandCall is one name a CI step or a package script asks a tool to run.
// Entry is the command file the call resolves to. From is the task that makes a
// Taskfile's call, or the hook.name of a lefthook call. TargetFile and TargetLine are where a linked call's command
// is declared. Reason says why the status is unknown.
type CommandCall struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Source string `json:"source"`
	Tool   string `json:"tool"`
	Name   string `json:"name,omitempty"`
	Dir    string `json:"dir,omitempty"`
	Entry  string `json:"entry,omitempty"`
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`

	From       string `json:"from,omitempty"`
	TargetFile string `json:"target_file,omitempty"`
	TargetLine int    `json:"target_line,omitempty"`
}

// UnmatchedCommand is a declared command that no read call links to. Other
// callers may exist.
type UnmatchedCommand struct {
	Tool  string `json:"tool"`
	Name  string `json:"name"`
	Entry string `json:"entry"`
	File  string `json:"file"`
	Line  int    `json:"line"`
}

// CommandCallsReport is the declared commands of a tree and the calls of them.
// CallGaps names the files and steps whose calls may be missing.
type CommandCallsReport struct {
	CommandsReport
	Calls     []CommandCall      `json:"calls"`
	CallGaps  []CommandGap       `json:"call_gaps"`
	Unmatched []UnmatchedCommand `json:"unmatched"`
}

// scriptSite is one shell text with what its step or script fixes.
type scriptSite struct {
	file, source, text, shell string
	dir                       taskDir
	line                      func(at int) int
	// from is the calling task. A templated text is a Taskfile's.
	from      string
	templated bool
	// mapped gives the tree folder of a folder of a Dockerfile's image or of a
	// workflow's workspace.
	mapped func(string) taskDir
}

type callReader struct {
	ctx    context.Context
	source *commandSource
	report *CommandCallsReport
	dirs   map[string]bool
	names  []string // the listed files, sorted
	budget int
	// reached holds the entry and name of each command a call links to.
	reached map[[2]string]bool
	// declared holds each reached task by its declaration.
	declared map[declaredTask]bool
}

func (r *callReader) gap(file string, line int, reason string) {
	r.report.CallGaps = append(r.report.CallGaps, CommandGap{File: file, Line: line, Reason: reason})
}

func workflowFile(name string) bool {
	ext := path.Ext(name)
	return path.Dir(name) == ".github/workflows" && (ext == ".yml" || ext == ".yaml")
}

func actionFile(name string) bool {
	base := path.Base(name)
	return !installedPath(name) && (base == "action.yml" || base == "action.yaml")
}

// ReadCommandCalls reads the job scripts of GitLab CI, the shell-form RUN lines
// of Dockerfiles, the run steps of GitHub Actions, the scripts of
// package.json, the calls of Taskfiles, lefthook run strings, shell files and the
// shell fences and code spans of instruction files, README.md and
// CONTRIBUTING.md, and joins each call of make, task, npm, pnpm or yarn to a
// command ReadCommands lists for the directory it runs in. It runs nothing and
// returns no script text.
func ReadCommandCalls(ctx context.Context, fsys fs.FS, opts TreeOptions) CommandCallsReport {
	if ctx == nil {
		ctx = context.Background()
	}
	opts = opts.limits()
	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	commands, source := readCommandTree(ctx, fsys, opts, func(name string) bool {
		_, hooks := lefthookFolder(name, lefthookNames)
		return hooks || workflowFile(name) || actionFile(name) || shellCandidate(name) || markdownCandidate(name) ||
			gitlabFile(name) || dockerCallFile(name)
	})
	report := CommandCallsReport{CommandsReport: commands, Calls: []CommandCall{}, CallGaps: []CommandGap{}, Unmatched: []UnmatchedCommand{}}
	r := &callReader{ctx: ctx, source: source, report: &report, dirs: map[string]bool{".": true}, reached: map[[2]string]bool{}, declared: map[declaredTask]bool{}}
	names := make([]string, 0, len(source.listed))
	for name := range source.listed {
		names = append(names, name)
		for dir := path.Dir(name); !r.dirs[dir]; dir = path.Dir(dir) {
			r.dirs[dir] = true
		}
	}
	slices.Sort(names)
	r.names = names
	for _, name := range names {
		npm := path.Base(name) == "package.json" && !installedPath(name)
		if !npm && !workflowFile(name) && !actionFile(name) {
			continue
		}
		src, reason := source.read(name)
		switch {
		case reason != "":
			r.gap(name, 0, reason)
		case npm:
			r.scripts(name, src)
		default:
			r.budget = maxTaskNodes
			r.workflow(name, src)
		}
	}
	r.taskfileCalls()
	r.hookAndScriptCalls(names)
	r.readGitLabCommandCalls(names)
	for _, name := range names {
		if !dockerCallFile(name) {
			continue
		}
		if src, reason := source.read(name); reason != "" {
			r.gap(name, 0, reason)
		} else {
			r.dockerCalls(name, src)
		}
	}
	for _, name := range names {
		if !markdownCandidate(name) {
			continue
		}
		if src, reason := source.read(name); reason != "" {
			r.gap(name, 0, reason)
		} else {
			r.markdownCommandCalls(name, src)
		}
	}
	for _, skip := range report.Skipped {
		r.gap(skip.Path, 0, skip.Reason)
	}
	// An included Taskfile also lists its tasks under their own names, so a
	// call that reaches a declaration reaches those too.
	included := r.includedFiles()
	for _, c := range report.Commands {
		same := c.Tool == ToolTask && included[c.Entry] && r.declared[declarationOf(c)]
		if c.Name != "" && !same && !r.reached[[2]string{c.Entry, c.Name}] {
			report.Unmatched = append(report.Unmatched, UnmatchedCommand{Tool: c.Tool, Name: c.Name, Entry: c.Entry, File: c.File, Line: c.Line})
		}
	}
	report.Unmatched = slices.Compact(report.Unmatched)
	slices.SortStableFunc(report.Calls, func(a, b CommandCall) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Tool, b.Tool),
			cmp.Compare(a.Name, b.Name), cmp.Compare(a.Dir, b.Dir), cmp.Compare(a.Reason, b.Reason), cmp.Compare(a.From, b.From))
	})
	slices.SortFunc(report.CallGaps, func(a, b CommandGap) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Reason, b.Reason))
	})
	report.CallGaps = slices.Compact(report.CallGaps)
	return report
}

// scripts reads the calls of a package.json's scripts, which npm runs with sh
// in the package's directory.
func (r *callReader) scripts(name string, src []byte) {
	entry := CommandFile{Path: name}
	declared, reason := readNPMCommands(&entry, src)
	var manifest struct {
		Scripts map[string]json.RawMessage `json:"scripts"`
	}
	if reason == "" && json.Unmarshal(bytes.TrimPrefix(src, []byte("\ufeff")), &manifest) != nil {
		reason = "scripts-not-object"
	}
	if reason != "" {
		r.gap(name, 0, reason)
		return
	}
	lines := map[string]int{}
	for _, c := range declared {
		lines[c.Name] = c.Line
	}
	for script, line := range lines {
		var text string
		if json.Unmarshal(manifest.Scripts[script], &text) == nil {
			r.script(scriptSite{file: name, source: CallInNPMScript, text: text, dir: taskDir{path: path.Dir(name), rooted: true},
				line: func(int) int { return line }})
		}
	}
}

// runDefaults is what a workflow, a job or a step fixes for a run step.
type runDefaults struct {
	shell, dir *yaml.Node
}

func (r *callReader) members(node *yaml.Node) [][2]*yaml.Node {
	if node == nil {
		return nil
	}
	members, _ := yamlMembers(yamlTarget(node), &r.budget)
	return members
}

func (r *callReader) field(node *yaml.Node, name string) *yaml.Node {
	return yamlTarget(yamlField(r.members(node), name))
}

func (r *callReader) defaults(base runDefaults, node *yaml.Node) runDefaults {
	if shell := r.field(node, "shell"); shell != nil {
		base.shell = shell
	}
	if dir := r.field(node, "working-directory"); dir != nil {
		base.dir = dir
	}
	return base
}

func (r *callReader) workflow(name string, src []byte) {
	var document yaml.Node
	if yaml.Unmarshal(src, &document) != nil || len(document.Content) == 0 {
		r.gap(name, 0, "invalid-yaml")
		return
	}
	root := document.Content[0]
	if _, ok := yamlMembers(root, &r.budget); !ok {
		r.gap(name, root.Line, "not-read")
		return
	}
	if actionFile(name) && !workflowFile(name) {
		r.steps(name, src, r.field(r.field(root, "runs"), "steps"), runDefaults{}, "", ".", "", 0)
		return
	}
	workflow := r.defaults(runDefaults{}, r.field(r.field(root, "defaults"), "run"))
	for _, pair := range r.members(r.field(root, "jobs")) {
		job := yamlTarget(pair[1])
		defaults := r.defaults(workflow, r.field(r.field(job, "defaults"), "run"))
		// Windows runners default to PowerShell.
		shell := ""
		if runner := r.field(job, "runs-on"); mentions(runner, "windows", &r.budget) ||
			mentions(runner, "${{", &r.budget) && mentions(r.field(job, "strategy"), "windows", &r.budget) {
			shell = "pwsh"
		}
		at, elsewhere := r.checkout(r.field(job, "steps"))
		r.steps(name, src, r.field(job, "steps"), defaults, shell, at, elsewhere, 0)
	}
}

// mentions reports whether a scalar under node holds word, in any case.
func mentions(node *yaml.Node, word string, budget *int) bool {
	if node == nil || *budget <= 0 {
		return false
	}
	*budget--
	node = yamlTarget(node)
	if node.Kind == yaml.ScalarNode {
		return strings.Contains(strings.ToLower(node.Value), word)
	}
	return slices.ContainsFunc(node.Content, func(child *yaml.Node) bool { return mentions(child, word, budget) })
}

// checkout gives the folder of the workspace that the job checks this tree out
// into, or why the job's folders may not be the folders of this tree.
func (r *callReader) checkout(steps *yaml.Node) (at, reason string) {
	if steps == nil {
		return ".", ""
	}
	for _, step := range steps.Content {
		uses := r.field(step, "uses")
		if uses == nil || !strings.HasPrefix(uses.Value, "actions/checkout@") {
			continue
		}
		with, into := r.field(step, "with"), "."
		if written := r.field(with, "path"); written != nil {
			into = path.Clean(written.Value)
			if writtenPath(written.Value) != "" || into == ".." || strings.HasPrefix(into, "../") {
				return "", "checkout-elsewhere"
			}
		}
		if r.field(with, "repository") != nil || at != "" && at != into {
			return "", "checkout-elsewhere"
		}
		at = into
	}
	return cmp.Or(at, "."), ""
}

// inCheckout gives the tree folder of a folder of the workspace.
func inCheckout(at string) func(string) taskDir {
	return func(dir string) taskDir {
		if dir == at {
			return taskDir{path: ".", rooted: true}
		}
		if below, ok := strings.CutPrefix(dir, at+"/"); ok {
			return taskDir{path: below, rooted: true}
		}
		return taskDir{unknown: "checkout-elsewhere"}
	}
}

func (r *callReader) steps(name string, src []byte, steps *yaml.Node, defaults runDefaults, platform, at, elsewhere string, depth int) {
	if steps == nil || steps.Kind != yaml.SequenceNode || depth > maxTaskDepth {
		return
	}
	for _, node := range steps.Content {
		r.steps(name, src, r.field(node, "parallel"), defaults, platform, at, elsewhere, depth+1)
		run := r.field(node, "run")
		if run == nil || run.Kind != yaml.ScalarNode {
			continue
		}
		step := r.defaults(defaults, node)
		site := scriptSite{file: name, source: CallInActions, text: run.Value, shell: platform,
			dir: taskDir{path: ".", rooted: true}, line: scalarLines(src, run)}
		if step.shell != nil {
			words := strings.Fields(step.shell.Value)
			site.shell = "other"
			if len(words) > 0 {
				site.shell = path.Base(words[0])
			}
		}
		if step.dir != nil {
			written := step.dir.Value
			if reason := writtenPath(written); reason != "" || strings.Contains(written, "${{") {
				site.dir = taskDir{unknown: "computed-directory"}
			} else {
				site.dir = taskDir{path: path.Clean(written), rooted: true}
			}
		}
		if elsewhere != "" {
			site.dir = taskDir{unknown: elsewhere}
		} else if at != "." {
			site.mapped = inCheckout(at)
		}
		r.script(site)
	}
}

// scalarLines maps a byte of a scalar's value to its line in the file, by
// finding the value's words in order in the source. It holds for block, folded,
// plain and quoted scalars.
func scalarLines(src []byte, node *yaml.Node) func(int) int {
	from := 0
	for line := 1; line < node.Line && from < len(src); line++ {
		next := bytes.IndexByte(src[from:], '\n')
		if next < 0 {
			break
		}
		from += next + 1
	}
	if node.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		if next := bytes.IndexByte(src[from:], '\n'); next >= 0 {
			from += next + 1
		}
	} else {
		from = min(from+max(node.Column-1, 0), len(src))
	}
	type mark struct{ at, line int }
	var marks []mark
	value := node.Value
	line, counted := 1+bytes.Count(src[:from], []byte("\n")), from
	for at := 0; at < len(value); {
		if strings.IndexByte(" \t\r\n", value[at]) >= 0 {
			at++
			continue
		}
		end := at
		for end < len(value) && strings.IndexByte(" \t\r\n", value[end]) < 0 {
			end++
		}
		if found := bytes.Index(src[from:], []byte(value[at:end])); found >= 0 {
			from += found
			line += bytes.Count(src[counted:from], []byte("\n"))
			counted = from
			from += end - at
		}
		marks = append(marks, mark{at, line})
		at = end
	}
	return func(at int) int {
		i, exact := slices.BinarySearchFunc(marks, at, func(m mark, at int) int { return cmp.Compare(m.at, at) })
		if !exact {
			i--
		}
		if i < 0 {
			return node.Line
		}
		return marks[i].line
	}
}

// declaredTask names a declaration the same way in every list that holds it.
// Tasks of a flow mapping share a line, so the name a file writes is part of it.
type declaredTask struct {
	file string
	line int
	name string
}

func declarationOf(c Command) declaredTask {
	return declaredTask{c.File, c.Line, strings.TrimPrefix(c.Name, c.Namespace+":")}
}

// resolve gives a call its status from the command list of its directory.
func (r *callReader) resolve(call *CommandCall, asked calledName, dir taskDir) {
	call.Status = CallUnknown
	at := path.Clean(dir.path)
	if dir.unknown == "" && (at == ".." || strings.HasPrefix(at, "../") || path.IsAbs(at)) {
		dir.unknown = "outside-tree"
	}
	if dir.unknown == "" {
		call.Dir = at
	}
	switch {
	case asked.reason != "":
		call.Reason = asked.reason
		return
	case dir.unknown != "":
		call.Reason = dir.unknown
		return
	}
	if !r.dirs[at] {
		call.Reason = "directory-not-in-tree"
		return
	}
	tool, names, upward := ToolNPM, []string{"package.json"}, true
	switch asked.tool {
	case ToolMake:
		tool, names, upward = ToolMake, makefileNames, false
	case ToolTask:
		tool, names = ToolTask, taskfileNames
	}
	var file string
	if asked.file != "" {
		file = path.Join(at, asked.file)
	} else {
		for up := at; ; up = path.Dir(up) {
			if file = r.source.first(up, names); file != "" || !upward || up == "." {
				break
			}
		}
	}
	index := slices.IndexFunc(r.report.Files, func(f CommandFile) bool { return f.Path == file && f.Tool == tool })
	if index < 0 {
		call.Reason = "no-command-file"
		if asked.file != "" {
			call.Reason = "file-not-read"
		}
		return
	}
	r.match(call, asked, r.report.Files[index])
}

// match gives a call its status from the command list of one entry file.
func (r *callReader) match(call *CommandCall, asked calledName, entry CommandFile) {
	call.Status = CallUnknown
	tool, file := entry.Tool, entry.Path
	call.Entry = file
	if asked.name == "" {
		call.Reason = "default-goal"
		return
	}
	other := ""
	aliased := 0
	var byAlias Command
	link := func(c Command) {
		call.Status, call.TargetFile, call.TargetLine = CallLinked, c.File, c.Line
		r.reached[[2]string{file, c.Name}] = true
		r.declared[declarationOf(c)] = true
	}
	for _, c := range r.report.Commands {
		if c.Entry != file || c.Tool != tool {
			continue
		}
		if c.Name == asked.name {
			link(c)
			return
		}
		if slices.Contains(c.Aliases, asked.name) {
			aliased++
			byAlias = c
		}
		switch {
		case tool == ToolTask && slices.ContainsFunc(append([]string{c.Name}, c.Aliases...), func(declared string) bool {
			return wildcardName(declared, "*", asked.name)
		}):
			other = "wildcard-task"
		case tool == ToolMake && c.Kind == MakePattern && c.Name != "%" && wildcardName(c.Name, "%", asked.name):
			other = "pattern-target"
		}
	}
	// An exact name wins over an alias, so aliases count after the loop.
	switch {
	case aliased == 1:
		link(byAlias)
	case aliased > 1:
		call.Reason = "ambiguous-alias"
	case entry.Status != CommandFileRead:
		call.Reason = "partial-list"
		if other == "" && tool == ToolMake && r.onlyCatchAll(entry, asked.name) {
			call.Reason = "catch-all"
		}
	case other != "":
		call.Reason = other
	case tool == ToolTask && absentName(entry.absent, asked.name):
		call.Reason = "optional-include"
	case asked.shorthand:
		call.Reason = "may-be-binary"
	case asked.tool == ToolNPM && asked.name == "start" && r.source.listed[path.Join(path.Dir(file), "server.js")]:
		call.Reason = "default-script"
	default:
		call.Status = CallMissing
	}
}

// onlyCatchAll reports a Makefile's list where only a catch-all rule keeps name
// open. A .PHONY glob keeps a name open when a file of that name exists.
func (r *callReader) onlyCatchAll(entry CommandFile, name string) bool {
	at := path.Join(path.Dir(entry.Path), name)
	if (r.source.listed[at] || r.dirs[at]) && slices.ContainsFunc(entry.phonyGlobs, func(glob string) bool {
		ok, err := path.Match(glob, name)
		return ok || err != nil
	}) {
		return false
	}
	catchAll := false
	for _, gap := range entry.Gaps {
		switch {
		case gap.Reason == "match-anything-rule":
			catchAll = true
		case gap.Reason != "variable-phony" || entry.openPhony:
			return false
		}
	}
	return catchAll
}

// absentName reports whether a file that is not in the tree could declare name.
func absentName(absent []string, name string) bool {
	return slices.ContainsFunc(absent, func(a string) bool {
		return a == name || (a == "" || strings.HasSuffix(a, ":")) && strings.HasPrefix(name, a)
	})
}

// wildcardName reports whether name fits a declared name holding one wildcard.
func wildcardName(declared, mark, name string) bool {
	before, after, ok := strings.Cut(declared, mark)
	return ok && len(name) >= len(before)+len(after) && strings.HasPrefix(name, before) && strings.HasSuffix(name, after)
}
