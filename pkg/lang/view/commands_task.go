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
	// bodies are the task definitions whose calls -calls reads.
	bodies []taskBody
	// spellings counts the names built from aliases.
	spellings int
}

// taskContext is what the includes above a file give its tasks.
type taskContext struct {
	namespace []string
	hidden    bool
}

// taskLeaf is a task with its directory still relative to an include. names
// are what it answers to there, its own name first. An absent leaf stands for an
// optional include that is not in the tree: its names are those the missing file
// could declare, and one ending in ":" or empty is a prefix. A global leaf
// stands for the variables of a whole file.
type taskLeaf struct {
	command Command
	dir     taskDir
	names   []string
	absent  bool
	body    taskBody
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
		if leaf.absent {
			entry.absent = append(entry.absent, leaf.names...)
			continue
		}
		command := leaf.command
		dir := entryDir.join(leaf.dir)
		body := leaf.body
		body.from, body.dir = command.Name, dir
		if body.global {
			walk.bodies = append(walk.bodies, body)
			continue
		}
		command.Dir, command.DirUnknown = dir.path, dir.unknown
		if command.Name != "" {
			if seen[command.Name] {
				walk.gap(command.File, command.Line, "duplicate-task")
				continue
			}
			seen[command.Name] = true
		}
		if len(leaf.names) > 1 {
			command.Aliases = slices.Clone(leaf.names[1:])
			slices.Sort(command.Aliases)
			command.Aliases = slices.DeleteFunc(slices.Compact(command.Aliases), func(alias string) bool { return alias == command.Name })
		}
		walk.commands = append(walk.commands, command)
		walk.bodies = append(walk.bodies, body)
	}
	for i, include := range entry.Includes {
		if include.Dir == "" && include.DirUnknown == "" {
			entry.Includes[i].Dir = entryDir.path
		}
	}
	source.tasks = append(source.tasks, walk.bodies...)
	return walk.commands, ""
}

// file lists the tasks of one Taskfile and of the files it includes.
func (w *taskWalk) file(name string, members [][2]*yaml.Node, context taskContext) []taskLeaf {
	body := taskBody{entry: w.entry.Path, file: name, namespace: context.namespace}
	global := body
	global.global, global.node = true, members
	out := []taskLeaf{{body: global}}
	if tasks := yamlField(members, "tasks"); tasks != nil && tasks.Tag != "!!null" {
		pairs, ok := yamlMembers(tasks, &w.budget)
		if !ok {
			w.gap(name, tasks.Line, "tasks-not-read")
		}
		for _, pair := range pairs {
			key, value := pair[0], yamlTarget(pair[1])
			command := Command{
				Tool: ToolTask, Entry: w.entry.Path, File: name, Line: key.Line,
				Namespace: strings.Join(context.namespace, ":"), Callable: !context.hidden,
			}
			if strings.Contains(key.Value, "{{") {
				command.NameUnknown = "variable"
				w.gap(name, key.Line, "variable-name")
			} else {
				command.Name = strings.Join(append(slices.Clone(context.namespace), key.Value), ":")
			}
			dir := taskDir{}
			var names []string
			if command.Name != "" {
				names = []string{key.Value}
			}
			if value != nil && value.Kind == yaml.MappingNode {
				fields, _ := yamlMembers(value, &w.budget)
				if yamlTrue(yamlField(fields, "internal")) {
					command.Callable = false
				}
				if node := yamlField(fields, "aliases"); node != nil && names != nil {
					names = append(names, w.aliases(name, key.Line, node)...)
				}
				if written := yamlField(fields, "dir"); written != nil && written.Value != "" {
					if reason := writtenPath(written.Value); reason != "" {
						dir.unknown = reason
					} else {
						dir.path = path.Clean(written.Value)
					}
				}
			}
			own := body
			own.line, own.task = key.Line, value
			out = append(out, taskLeaf{command: command, dir: dir, names: names, body: own})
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
	flatten, internal, advanced, optional := false, false, false, false
	var aliases *yaml.Node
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
		optional, aliases = yamlTrue(yamlField(fields, "optional")), yamlField(fields, "aliases")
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
		if !optional {
			w.gap(from, line, "include-not-in-tree")
			return nil
		}
		spaces, ok := w.spaces(from, key, aliases, flatten)
		if !ok {
			return nil
		}
		leaf := taskLeaf{names: []string{"default", ""}, absent: true}
		if !flatten {
			leaf.names = nil
			for _, space := range spaces {
				leaf.names = append(leaf.names, space+":", space)
			}
		}
		return []taskLeaf{leaf}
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
	next := taskContext{namespace: slices.Clone(context.namespace), hidden: context.hidden || internal}
	spaces, ok := w.spaces(from, key, aliases, flatten)
	if !ok {
		return nil
	}
	if !flatten {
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
	for i := range leaves {
		if advanced {
			leaves[i].dir = base.join(leaves[i].dir)
		}
		if !flatten {
			leaves[i].names = w.prefixed(from, line, spaces, leaves[i].names)
		}
	}
	return leaves
}

// aliases reads a list of names a task or a namespace also answers to.
func (w *taskWalk) aliases(file string, line int, node *yaml.Node) []string {
	if node.Tag == "!!null" {
		return nil
	}
	if node.Kind != yaml.SequenceNode {
		w.gap(file, line, "aliases-not-read")
		return nil
	}
	var out []string
	for _, item := range node.Content {
		switch item = yamlTarget(item); {
		case item == nil || item.Kind != yaml.ScalarNode:
			w.gap(file, line, "aliases-not-read")
		case strings.Contains(item.Value, "{{"):
			w.gap(file, line, "variable-alias")
		default:
			out = append(out, item.Value)
		}
	}
	return out
}

// spaces lists the spellings of an include's namespace, its key first. A
// flattened include has none.
func (w *taskWalk) spaces(from string, key, aliases *yaml.Node, flatten bool) ([]string, bool) {
	if flatten {
		return nil, true
	}
	if strings.Contains(key.Value, "{{") {
		w.gap(from, key.Line, "variable-namespace")
		return nil, false
	}
	out := []string{key.Value}
	if aliases != nil {
		out = append(out, w.aliases(from, key.Line, aliases)...)
	}
	return out, true
}

// prefixed spells names below each namespace spelling, as go-task's include
// merge does. A default task also answers to the namespace alone.
func (w *taskWalk) prefixed(from string, line int, spaces, names []string) []string {
	if len(names) == 0 {
		return nil
	}
	// Each level multiplies the spellings, so their total is bounded.
	if w.spellings += len(spaces) * len(names); w.spellings > maxTaskNodes {
		w.gap(from, line, "aliases-not-read")
		spaces, names = spaces[:1], names[:1]
	}
	var out []string
	for _, space := range spaces {
		for _, name := range names {
			out = append(out, space+":"+name)
		}
	}
	if names[0] == "default" {
		out = append(out, spaces...)
	}
	return out
}
