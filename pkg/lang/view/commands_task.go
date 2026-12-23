package view

import (
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	maxTaskIncludes = 256
	maxTaskDepth    = 16
	maxTaskNodes    = 1 << 16
)

// taskDir is a directory as go-task carries it through includes. A rooted
// value is from the tree root. Any other is from the entry file's directory.
type taskDir struct {
	path    string
	rooted  bool
	unknown string
}

// join places dir below base, as go-task's include merge does.
func (base taskDir) join(dir taskDir) taskDir {
	if dir.rooted || dir.unknown != "" {
		return dir
	}
	if base.unknown != "" {
		return base
	}
	out := taskDir{path: path.Join(base.path, dir.path), rooted: base.rooted}
	if out.rooted && (out.path == ".." || strings.HasPrefix(out.path, "../")) {
		return taskDir{unknown: "outside-root"}
	}
	return out
}

// writtenPath is why a path written in a Taskfile cannot be followed.
func writtenPath(value string) string {
	switch {
	case strings.Contains(value, "{{"), strings.Contains(value, "$"):
		return "variable"
	case strings.Contains(value, "://"), strings.HasPrefix(value, "git@"):
		return "remote"
	case strings.HasPrefix(value, "~"), path.IsAbs(value):
		return "outside-root"
	}
	return ""
}

// yamlMembers lists a mapping's pairs with aliases and merge keys applied.
func yamlMembers(node *yaml.Node, budget *int) ([][2]*yaml.Node, bool) {
	node = yamlTarget(node)
	if node == nil || node.Kind != yaml.MappingNode {
		return nil, false
	}
	var out [][2]*yaml.Node
	at := map[string]int{}
	ok := true
	var visit func(*yaml.Node, bool, int)
	visit = func(mapping *yaml.Node, merged bool, depth int) {
		for i := 0; i+1 < len(mapping.Content); i += 2 {
			if *budget--; *budget < 0 || depth > maxTaskDepth {
				ok = false
				return
			}
			key, value := mapping.Content[i], mapping.Content[i+1]
			if key.Tag == "!!merge" {
				sources := []*yaml.Node{value}
				if value.Kind == yaml.SequenceNode {
					sources = value.Content
				}
				for _, source := range sources {
					if source = yamlTarget(source); source != nil && source.Kind == yaml.MappingNode {
						visit(source, true, depth+1)
					}
				}
				continue
			}
			name := yamlTarget(key).Value
			if j, seen := at[name]; seen {
				if !merged {
					out[j] = [2]*yaml.Node{key, value}
				}
				continue
			}
			at[name] = len(out)
			out = append(out, [2]*yaml.Node{key, value})
		}
	}
	visit(node, false, 0)
	return out, ok
}

func yamlTarget(node *yaml.Node) *yaml.Node {
	for i := 0; node != nil && node.Kind == yaml.AliasNode && i < maxTaskDepth; i++ {
		node = node.Alias
	}
	return node
}

func yamlField(members [][2]*yaml.Node, name string) *yaml.Node {
	for _, member := range members {
		if member[0].Value == name {
			return yamlTarget(member[1])
		}
	}
	return nil
}

func yamlTrue(node *yaml.Node) bool {
	var value bool
	return node != nil && node.Decode(&value) == nil && value
}

// taskDocument returns the top-level members of a Taskfile.
func taskDocument(src []byte, budget *int) ([][2]*yaml.Node, string) {
	var document yaml.Node
	if yaml.Unmarshal(src, &document) != nil || len(document.Content) != 1 {
		return nil, "invalid-yaml"
	}
	members, ok := yamlMembers(document.Content[0], budget)
	if !ok {
		return nil, "invalid-yaml"
	}
	return members, ""
}

type taskWalk struct {
	source   *commandSource
	entry    *CommandFile
	reads    int
	budget   int
	stack    []string
	commands []Command
}

// taskContext is what the includes above a file give its tasks.
type taskContext struct {
	namespace []string
	internal  bool
}

// taskLeaf is a task with its directory still relative to an include.
type taskLeaf struct {
	command Command
	dir     taskDir
}

func (w *taskWalk) gap(file string, line int, reason string) {
	w.entry.Gaps = append(w.entry.Gaps, CommandGap{File: file, Line: line, Reason: reason})
}

func readTaskCommands(source *commandSource, entry *CommandFile, src []byte) ([]Command, string) {
	walk := &taskWalk{source: source, entry: entry, budget: maxTaskNodes}
	members, reason := taskDocument(src, &walk.budget)
	if reason != "" {
		return nil, reason
	}
	leaves := walk.file(entry.Path, members, taskContext{})
	seen := map[string]bool{}
	entryDir := taskDir{path: path.Dir(entry.Path), rooted: true}
	for _, leaf := range leaves {
		command := leaf.command
		dir := entryDir.join(leaf.dir)
		command.Dir, command.DirUnknown = dir.path, dir.unknown
		if command.Name != "" {
			if seen[command.Name] {
				walk.gap(command.File, command.Line, "duplicate-task")
				continue
			}
			seen[command.Name] = true
		}
		walk.commands = append(walk.commands, command)
	}
	for i, include := range entry.Includes {
		if include.Dir == "" && include.DirUnknown == "" {
			entry.Includes[i].Dir = entryDir.path
		}
	}
	return walk.commands, ""
}

// file lists the tasks of one Taskfile and of the files it includes.
func (w *taskWalk) file(name string, members [][2]*yaml.Node, context taskContext) []taskLeaf {
	var out []taskLeaf
	if tasks := yamlField(members, "tasks"); tasks != nil && tasks.Tag != "!!null" {
		pairs, ok := yamlMembers(tasks, &w.budget)
		if !ok {
			w.gap(name, tasks.Line, "tasks-not-read")
		}
		for _, pair := range pairs {
			key, value := pair[0], yamlTarget(pair[1])
			command := Command{
				Tool: ToolTask, Entry: w.entry.Path, File: name, Line: key.Line,
				Namespace: strings.Join(context.namespace, ":"), Callable: !context.internal,
			}
			if strings.Contains(key.Value, "{{") {
				command.NameUnknown = "variable"
				w.gap(name, key.Line, "variable-name")
			} else {
				command.Name = strings.Join(append(slices.Clone(context.namespace), key.Value), ":")
			}
			dir := taskDir{}
			if value != nil && value.Kind == yaml.MappingNode {
				fields, _ := yamlMembers(value, &w.budget)
				if yamlTrue(yamlField(fields, "internal")) {
					command.Callable = false
				}
				if written := yamlField(fields, "dir"); written != nil && written.Value != "" {
					if reason := writtenPath(written.Value); reason != "" {
						dir.unknown = reason
					} else {
						dir.path = path.Clean(written.Value)
					}
				}
			}
			out = append(out, taskLeaf{command: command, dir: dir})
		}
	}
	includes := yamlField(members, "includes")
	if includes == nil || includes.Tag == "!!null" {
		return out
	}
	pairs, ok := yamlMembers(includes, &w.budget)
	if !ok {
		w.gap(name, includes.Line, "includes-not-read")
	}
	w.stack = append(w.stack, name)
	for _, pair := range pairs {
		out = append(out, w.include(name, pair[0], yamlTarget(pair[1]), context)...)
	}
	w.stack = w.stack[:len(w.stack)-1]
	return out
}

// include follows one include of the file from.
func (w *taskWalk) include(from string, key, value *yaml.Node, context taskContext) []taskLeaf {
	line := key.Line
	written, writtenDir := "", ""
	flatten, internal, advanced := false, false, false
	var excludes []string
	switch {
	case value != nil && value.Kind == yaml.ScalarNode:
		written = value.Value
	case value != nil && value.Kind == yaml.MappingNode:
		fields, _ := yamlMembers(value, &w.budget)
		advanced = true
		if node := yamlField(fields, "taskfile"); node != nil {
			written = node.Value
		}
		if node := yamlField(fields, "dir"); node != nil {
			writtenDir = node.Value
		}
		flatten, internal = yamlTrue(yamlField(fields, "flatten")), yamlTrue(yamlField(fields, "internal"))
		if node := yamlField(fields, "excludes"); node != nil {
			_ = node.Decode(&excludes)
		}
	}
	if written == "" {
		w.gap(from, line, "include-not-read")
		return nil
	}
	if reason := writtenPath(written); reason != "" {
		w.gap(from, line, "include-"+reason)
		return nil
	}
	target := path.Join(path.Dir(from), written)
	if target == ".." || strings.HasPrefix(target, "../") {
		w.gap(from, line, "include-outside-root")
		return nil
	}
	if !w.source.listed[target] {
		target = w.source.first(target, taskfileNames)
	}
	if target == "" {
		w.gap(from, line, "include-not-in-tree")
		return nil
	}
	if slices.Contains(w.stack, target) || len(w.stack) > maxTaskDepth || w.reads >= maxTaskIncludes {
		w.gap(from, line, "include-limit")
		return nil
	}
	w.reads++
	src, reason := w.source.read(target)
	var members [][2]*yaml.Node
	if reason == "" {
		members, reason = taskDocument(src, &w.budget)
	}
	if reason != "" {
		w.gap(from, line, "include-"+reason)
		return nil
	}
	if yamlField(members, "dotenv") != nil {
		w.gap(from, line, "include-dotenv")
	}
	base := taskDir{}
	if writtenDir != "" {
		if reason := writtenPath(writtenDir); reason != "" {
			base.unknown = reason
		} else {
			base = taskDir{path: path.Dir(from), rooted: true}.join(taskDir{path: writtenDir})
		}
	}
	next := taskContext{namespace: slices.Clone(context.namespace), internal: context.internal || internal}
	if !flatten {
		if strings.Contains(key.Value, "{{") {
			w.gap(from, line, "variable-namespace")
			return nil
		}
		next.namespace = append(next.namespace, key.Value)
	}
	record := CommandInclude{File: from, Line: line, Namespace: strings.Join(next.namespace, ":"), Target: target, DirUnknown: base.unknown}
	if base.rooted {
		record.Dir = base.path
	}
	w.entry.Includes = append(w.entry.Includes, record)
	leaves := w.file(target, members, next)
	// excludes names a task as the included file lists it, nested ones too.
	prefix := ""
	if record.Namespace != "" {
		prefix = record.Namespace + ":"
	}
	leaves = slices.DeleteFunc(leaves, func(leaf taskLeaf) bool {
		name := strings.TrimPrefix(leaf.command.Name, prefix)
		return slices.ContainsFunc(excludes, func(excluded string) bool {
			if under, ok := strings.CutSuffix(excluded, "*"); ok && strings.HasSuffix(under, ":") {
				return strings.HasPrefix(name, under)
			}
			return name == excluded
		})
	})
	if advanced {
		for i := range leaves {
			leaves[i].dir = base.join(leaves[i].dir)
		}
	}
	return leaves
}
