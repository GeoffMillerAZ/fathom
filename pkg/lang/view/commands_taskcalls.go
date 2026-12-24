package view

import (
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// taskBody is one task definition as one include context reads it. A global
// body holds the members of a file instead.
type taskBody struct {
	entry, file string
	line        int
	global      bool
	task        *yaml.Node
	node        [][2]*yaml.Node
	namespace   []string
	from        string
	dir         taskDir
}

// calledTask spells a `task:` name as go-task merges it. Each include level
// prefixes its namespace, innermost first, and a leading colon is dropped in
// place of one prefix.
func calledTask(namespace []string, name string) string {
	levels := len(namespace)
	for levels > 0 && strings.HasPrefix(name, ":") {
		name, levels = name[1:], levels-1
	}
	if levels == 0 {
		return name
	}
	return strings.Join(namespace[:levels], ":") + ":" + name
}

// includedFiles are the files some Taskfile includes.
func (r *callReader) includedFiles() map[string]bool {
	out := map[string]bool{}
	for _, f := range r.report.Files {
		for _, include := range f.Includes {
			out[include.Target] = true
		}
	}
	return out
}

// taskfileCalls reads the calls of every task. A file that is included is read
// as its includers read it, and a call they answer differently is unknown.
func (r *callReader) taskfileCalls() {
	included := r.includedFiles()
	entries := map[string]CommandFile{}
	for _, f := range r.report.Files {
		if f.Tool != ToolTask {
			continue
		}
		entries[f.Path] = f
		for _, gap := range f.Gaps {
			if f.Status == CommandFileUnknown || strings.HasPrefix(gap.Reason, "include") || gap.Reason == "tasks-not-read" {
				r.gap(gap.File, gap.Line, gap.Reason)
			}
		}
	}
	type site struct {
		file   string
		line   int
		global bool
	}
	var order []site
	contexts := map[site][]taskBody{}
	for _, body := range r.source.tasks {
		key := site{body.file, body.line, body.global}
		if contexts[key] == nil {
			order = append(order, key)
		}
		contexts[key] = append(contexts[key], body)
	}
	for _, key := range order {
		if r.ctx.Err() != nil {
			r.gap(key.file, key.line, "time-limit")
			return
		}
		// The reading of an included entry on its own does not count.
		bodies := slices.DeleteFunc(slices.Clone(contexts[key]), func(body taskBody) bool { return included[body.entry] })
		if len(bodies) == 0 {
			bodies = contexts[key]
		}
		var merged []CommandCall
		for _, body := range bodies {
			start := len(r.report.Calls)
			r.taskBody(body, entries[body.entry])
			calls := r.report.Calls[start:]
			if merged == nil {
				merged = append(merged, calls...)
			} else {
				for i := range min(len(merged), len(calls)) {
					agree(&merged[i], calls[i])
				}
			}
			r.report.Calls = r.report.Calls[:start]
		}
		r.report.Calls = append(r.report.Calls, merged...)
	}
}

// agree keeps in call only what another includer's reading also says.
func agree(call *CommandCall, other CommandCall) {
	if call.Dir != other.Dir {
		call.Dir = ""
	}
	if call.Entry != other.Entry {
		call.Entry = ""
	}
	if call.Status != other.Status || call.Reason != other.Reason ||
		call.TargetFile != other.TargetFile || call.TargetLine != other.TargetLine {
		call.Status, call.Reason, call.TargetFile, call.TargetLine = CallUnknown, "several-includers", "", 0
	}
}

// taskBody reads the calls of one task, or of a file's variables.
func (r *callReader) taskBody(body taskBody, entry CommandFile) {
	src, reason := r.source.read(body.file)
	if reason != "" {
		r.gap(body.file, body.line, reason)
		return
	}
	r.budget = maxTaskNodes
	dir := body.dir
	if dir.unknown != "" {
		dir = taskDir{unknown: "computed-directory"}
	}
	shell := func(node *yaml.Node) {
		if node = yamlTarget(node); node != nil && node.Kind == yaml.ScalarNode {
			r.script(scriptSite{file: body.file, source: CallInTaskfile, text: node.Value, dir: dir,
				line: scalarLines(src, node), from: body.from, templated: true})
		}
	}
	variables := func(members [][2]*yaml.Node) {
		for _, name := range []string{"vars", "env"} {
			for _, pair := range r.members(yamlField(members, name)) {
				shell(r.field(pair[1], "sh"))
			}
		}
	}
	// named reads a `task:` call, which stays in the Taskfile's own list.
	named := func(node *yaml.Node) {
		if node = yamlTarget(node); node == nil || node.Kind != yaml.ScalarNode || node.Value == "" {
			return
		}
		call := CommandCall{File: body.file, Line: node.Line, Source: CallInTaskfile, Tool: ToolTask, From: body.from}
		if strings.Contains(node.Value, "{{") {
			call.Entry, call.Status, call.Reason = entry.Path, CallUnknown, "computed-word"
		} else {
			call.Name = node.Value
			r.match(&call, calledName{tool: ToolTask, name: calledTask(body.namespace, node.Value)}, entry)
		}
		r.report.Calls = append(r.report.Calls, call)
	}
	command := func(node *yaml.Node) {
		if node = yamlTarget(node); node == nil || node.Kind != yaml.MappingNode {
			shell(node)
			return
		}
		if deferred := r.field(node, "defer"); deferred != nil {
			if node = deferred; node.Kind != yaml.MappingNode {
				shell(node)
				return
			}
		}
		if task := r.field(node, "task"); task != nil {
			named(task)
			return
		}
		shell(r.field(node, "cmd"))
	}
	list := func(node *yaml.Node, read func(*yaml.Node)) {
		if node = yamlTarget(node); node != nil && node.Kind == yaml.SequenceNode {
			for _, item := range node.Content {
				read(yamlTarget(item))
			}
		}
	}
	if body.global {
		variables(body.node)
		return
	}
	task := yamlTarget(body.task)
	switch {
	case task == nil:
	case task.Kind == yaml.ScalarNode:
		shell(task)
	case task.Kind == yaml.SequenceNode:
		list(task, command)
	default:
		fields := r.members(task)
		variables(fields)
		list(yamlField(fields, "deps"), func(node *yaml.Node) {
			if node.Kind == yaml.MappingNode {
				node = r.field(node, "task")
			}
			named(node)
		})
		command(yamlField(fields, "cmd"))
		list(yamlField(fields, "cmds"), command)
		list(yamlField(fields, "preconditions"), func(node *yaml.Node) {
			if node.Kind == yaml.MappingNode {
				node = r.field(node, "sh")
			}
			shell(node)
		})
		list(yamlField(fields, "status"), shell)
	}
}
