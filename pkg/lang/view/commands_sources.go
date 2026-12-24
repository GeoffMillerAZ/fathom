package view

import (
	"cmp"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// The statuses of a task whose sources a change may hold.
const (
	TaskAffected = "affected"
	TaskUnknown  = "unknown"
)

// CommandTask places one task.
type CommandTask struct {
	Entry string `json:"entry"`
	Name  string `json:"name,omitempty"`
	File  string `json:"file"`
	Line  int    `json:"line"`
}

// TaskChange is a task that a change reaches or may reach. Path is one changed
// path and PatternLine the line of the pattern that decides or blocks it.
type TaskChange struct {
	CommandTask
	Status      string `json:"status"`
	Reason      string `json:"reason,omitempty"`
	Path        string `json:"path,omitempty"`
	PatternLine int    `json:"pattern_line,omitempty"`
}

// CommandTaskChanges says which tasks a set of changed paths reaches. A task
// in neither list has sources that hold none of the paths. AlwaysRun has the
// tasks with no sources.
type CommandTaskChanges struct {
	Changed   []TaskChange  `json:"changed"`
	AlwaysRun []CommandTask `json:"always_run"`
}

// ChangedTasks matches changed paths, relative to the tree root, against the
// sources of every read task. A path need not exist.
func (r CommandsReport) ChangedTasks(paths []string) CommandTaskChanges {
	out := CommandTaskChanges{Changed: []TaskChange{}, AlwaysRun: []CommandTask{}}
	paths = slices.Clone(paths)
	slices.Sort(paths)
	paths = slices.Compact(paths)
	partial, ignoring := map[string]bool{}, map[string]bool{}
	for _, file := range r.Files {
		partial[file.Path] = file.Status != CommandFileRead
	}
	for _, body := range r.tasks {
		if body.global && yamlTrue(yamlField(body.node, "use_gitignore")) {
			ignoring[body.entry] = true
		}
	}
	for _, body := range r.tasks {
		if body.global {
			continue
		}
		task := CommandTask{Entry: body.entry, Name: body.from, File: body.file, Line: body.line}
		budget := maxTaskNodes
		fields, _ := yamlMembers(body.task, &budget)
		sources := yamlField(fields, "sources")
		if sources == nil || sources.Tag == "!!null" || sources.Kind == yaml.SequenceNode && len(sources.Content) == 0 {
			out.AlwaysRun = append(out.AlwaysRun, task)
			continue
		}
		ignore := ignoring[body.entry]
		if node := yamlField(fields, "use_gitignore"); node != nil {
			ignore = yamlTrue(node)
		}
		change := matchTaskSources(body.dir, sources, paths)
		switch {
		case change.Status == TaskAffected && ignore:
			change.Status, change.Reason = TaskUnknown, "gitignore"
		case change.Status == "" && partial[body.entry]:
			change = TaskChange{Status: TaskUnknown, Reason: "partial-taskfile"}
		case change.Status == "":
			continue
		}
		change.CommandTask = task
		out.Changed = append(out.Changed, change)
	}
	order := func(a, b CommandTask) int {
		return cmp.Or(cmp.Compare(a.Entry, b.Entry), cmp.Compare(a.Name, b.Name), cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line))
	}
	slices.SortFunc(out.Changed, func(a, b TaskChange) int { return order(a.CommandTask, b.CommandTask) })
	slices.SortFunc(out.AlwaysRun, order)
	return out
}

type sourcePattern struct {
	words   []sourceWord
	line    int
	exclude bool
	unknown string
}

// matchTaskSources applies a sources list in order, as go-task does, so the
// last pattern that matches a path decides it. The status is empty when no
// path is a source.
func matchTaskSources(dir taskDir, sources *yaml.Node, paths []string) TaskChange {
	switch {
	case dir.unknown == "variable":
		return TaskChange{Status: TaskUnknown, Reason: "templated-folder"}
	case dir.unknown != "":
		return TaskChange{Status: TaskUnknown, Reason: "folder-outside-root"}
	case sources.Kind != yaml.SequenceNode:
		return TaskChange{Status: TaskUnknown, Reason: "pattern-not-read", PatternLine: sources.Line}
	}
	patterns := make([]sourcePattern, len(sources.Content))
	for i, item := range sources.Content {
		patterns[i] = readSourcePattern(dir.path, item)
	}
	var unknown TaskChange
	for _, name := range paths {
		var yes, maybe *sourcePattern
		// included is whether the path may be in the list so far.
		included := false
		for i := range patterns {
			pattern := &patterns[i]
			switch {
			case pattern.unknown != "":
				// It matters only if it could change what is known.
				if pattern.exclude && included || !pattern.exclude && yes == nil {
					maybe, included = pattern, true
				}
			case !slices.ContainsFunc(pattern.words, func(word sourceWord) bool { return word.matches(name) }):
			case pattern.exclude:
				yes, maybe, included = nil, nil, false
			default:
				yes, maybe, included = pattern, nil, true
			}
		}
		switch {
		case maybe != nil && unknown.Status == "":
			unknown = TaskChange{Status: TaskUnknown, Reason: maybe.unknown, Path: name, PatternLine: maybe.line}
		case maybe == nil && yes != nil:
			return TaskChange{Status: TaskAffected, Path: name, PatternLine: yes.line}
		}
	}
	return unknown
}

func readSourcePattern(dir string, item *yaml.Node) sourcePattern {
	out := sourcePattern{line: item.Line}
	item = yamlTarget(item)
	if item != nil && item.Kind == yaml.MappingNode && len(item.Content) == 2 && item.Content[0].Value == "exclude" {
		out.exclude, item = true, yamlTarget(item.Content[1])
	}
	if item == nil || item.Kind != yaml.ScalarNode || item.Value == "" {
		out.unknown = "pattern-not-read"
		return out
	}
	switch writtenPath(item.Value) {
	case "variable":
		out.unknown = "templated-pattern"
		return out
	case "outside-root":
		out.unknown = "pattern-outside-root"
		return out
	}
	// A pattern that leaves the root could come back in by the root's name.
	joined := path.Join(dir, item.Value)
	if joined == ".." || strings.HasPrefix(joined, "../") {
		out.unknown = "pattern-outside-root"
		return out
	}
	// The shell that expands a pattern gives these a meaning of its own.
	words, ok := expandBraces(joined)
	if !ok || strings.ContainsAny(joined, "\\'\"`;|<>\n\r\t") {
		out.unknown = "pattern-not-read"
		return out
	}
	// go-task walks the whole folder for `dir/**/name`, hidden files too.
	parts := strings.Split(joined, "/")
	star := slices.Index(parts, "**")
	walked := star >= 0 && star == len(parts)-2 && !strings.ContainsAny(joined, "{}") &&
		!strings.ContainsAny(strings.Join(parts[:star], "/"), "*?[]")
	for _, word := range words {
		// A brace word with no wildcard must exist, or go-task drops the
		// whole pattern, so the answer depends on the disk.
		if len(words) > 1 && !strings.ContainsAny(word, "*?[") || !classesRead(word) {
			out.unknown = "pattern-not-read"
			return out
		}
		out.words = append(out.words, sourceWord{parts: strings.Split(word, "/"), walked: walked})
	}
	return out
}

// expandBraces expands {a,b} lists. Nested, empty and one-item braces are not
// read.
func expandBraces(pattern string) ([]string, bool) {
	before, rest, found := strings.Cut(pattern, "{")
	if !found {
		return []string{pattern}, !strings.Contains(pattern, "}")
	}
	list, after, closed := strings.Cut(rest, "}")
	items := strings.Split(list, ",")
	if !closed || len(items) < 2 || slices.Contains(items, "") || strings.ContainsAny(list, "{/") || strings.Contains(before, "}") {
		return nil, false
	}
	tails, ok := expandBraces(after)
	if !ok || len(items)*len(tails) > maxTaskIncludes {
		return nil, false
	}
	var out []string
	for _, item := range items {
		for _, tail := range tails {
			out = append(out, before+item+tail)
		}
	}
	return out, true
}

// classesRead reports whether every [] in a word lists only letters, digits,
// "_" and "-". Other classes differ between go-task's two matchers.
func classesRead(word string) bool {
	for _, part := range strings.Split(word, "/") {
		for {
			before, rest, found := strings.Cut(part, "[")
			if strings.Contains(before, "]") {
				return false
			}
			if !found {
				break
			}
			class, after, closed := strings.Cut(rest, "]")
			if !closed || class == "" || strings.ContainsFunc(class, func(r rune) bool {
				return !(r == '_' || r == '-' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z')
			}) {
				return false
			}
			if _, err := path.Match("["+class+"]", "a"); err != nil {
				return false
			}
			part = after
		}
	}
	return true
}

// sourceWord is one pattern after brace expansion, split on "/".
type sourceWord struct {
	parts  []string
	walked bool
}

func (w sourceWord) matches(name string) bool {
	names := strings.Split(name, "/")
	if w.walked {
		root := len(w.parts) - 2
		if len(names) <= root || !slices.Equal(names[:root], w.parts[:root]) {
			return false
		}
		ok, err := path.Match(w.parts[root+1], names[len(names)-1])
		return ok && err == nil
	}
	// reached[j] is whether the parts so far can match names[:j].
	reached := make([]bool, len(names)+1)
	reached[0] = true
	for i, part := range w.parts {
		next := make([]bool, len(names)+1)
		for j := range reached {
			switch {
			case part == "**":
				// Any depth of names that do not start with a dot. As the
				// last part it takes at least one.
				next[j] = reached[j] && i < len(w.parts)-1 ||
					j > 0 && (next[j-1] || i == len(w.parts)-1 && reached[j-1]) && !strings.HasPrefix(names[j-1], ".")
			case j > 0:
				next[j] = reached[j-1] && shellMatch(part, names[j-1])
			}
		}
		reached = next
	}
	return reached[len(names)]
}

// shellMatch matches one name. A "*" that starts the part takes nothing of a
// name that starts with a dot.
func shellMatch(part, name string) bool {
	if !strings.ContainsAny(part, "*?[") {
		return part == name
	}
	if strings.HasPrefix(name, ".") {
		part = strings.TrimLeft(part, "*")
	}
	ok, err := path.Match(part, name)
	return ok && err == nil
}
