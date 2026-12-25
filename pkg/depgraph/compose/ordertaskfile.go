package compose

import (
	"io/fs"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const taskfileDialect = "taskfile"

// taskfileRead is what the language reader does not say about one Taskfile.
type taskfileRead struct {
	// includes are the written targets, "" for one that may be any file.
	includes []string
	// unread is why the whole task list may not be what was read.
	unread string
	// stops are tasks whose own order or calls may not be what was read.
	stops []taskStop
}

type taskStop struct {
	task, reason string
	line         int
}

// readTaskfiles finds, in each Taskfile, the includes, the merge keys, the
// shapes and loops of deps the reader skips and the calls written under cmd.
func readTaskfiles(fsys fs.FS, results []view.FileResult) map[string]taskfileRead {
	out := map[string]taskfileRead{}
	for _, fr := range results {
		if fr.Result.Dialect != taskfileDialect {
			continue
		}
		src, err := fs.ReadFile(fsys, fr.Path)
		var doc yaml.Node
		// A file that does not decode may include any file.
		if err != nil || yaml.Unmarshal(src, &doc) != nil {
			out[fr.Path] = taskfileRead{includes: []string{""}, unread: "incomplete-read"}
			continue
		}
		var read taskfileRead
		if len(doc.Content) > 0 {
			read.document(doc.Content[0])
		}
		out[fr.Path] = read
	}
	return out
}

func (r *taskfileRead) document(root *yaml.Node) {
	top := yamlFields(root)
	if top["<<"] != nil {
		r.unread, r.includes = "merged-configuration", []string{""}
	}
	if n := top["includes"]; n != nil && n.Tag != "!!null" {
		entries := yamlFields(n)
		if n.Kind != yaml.MappingNode || entries["<<"] != nil {
			r.includes = append(r.includes, "")
		}
		for name, entry := range entries {
			if name == "<<" {
				continue
			}
			if entry.Kind == yaml.MappingNode {
				entry = yamlFields(entry)["taskfile"]
			}
			target := ""
			if entry != nil && entry.Kind == yaml.ScalarNode {
				target = entry.Value
			}
			r.includes = append(r.includes, target)
		}
	}
	tasks := top["tasks"]
	if tasks == nil || tasks.Tag == "!!null" {
		return
	}
	if tasks.Kind != yaml.MappingNode {
		r.unread = "unread-shape"
		return
	}
	for i := 0; i+1 < len(tasks.Content); i += 2 {
		name := tasks.Content[i].Value
		if name == "<<" {
			r.unread = "merged-configuration"
			continue
		}
		r.task(name, tasks.Content[i].Line, yamlValue(tasks.Content[i+1]))
	}
}

func (r *taskfileRead) task(name string, line int, n *yaml.Node) {
	stop := func(reason string) { r.stops = append(r.stops, taskStop{name, reason, line}) }
	items := func(n *yaml.Node) []*yaml.Node {
		if n == nil || n.Kind != yaml.SequenceNode {
			return nil
		}
		return n.Content
	}
	merged := func(n *yaml.Node) bool { return yamlFields(n)["<<"] != nil }
	// A task written as a list is its cmds.
	cmds, fields := items(n), yamlFields(n)
	cmds = append(cmds, items(fields["cmds"])...)
	if merged(n) || slices.ContainsFunc(cmds, func(c *yaml.Node) bool { return merged(yamlValue(c)) }) {
		stop("merged-configuration")
	}
	if cmd := yamlFields(fields["cmd"]); cmd["task"] != nil || cmd["defer"] != nil && yamlFields(cmd["defer"])["task"] != nil {
		stop("task-call")
	} else if cmd["<<"] != nil {
		stop("merged-configuration")
	}
	deps := fields["deps"]
	if deps != nil && deps.Kind == yaml.MappingNode {
		stop("unread-shape")
	}
	for _, item := range items(deps) {
		item = yamlValue(item)
		if merged(item) {
			stop("merged-configuration")
			continue
		}
		if item.Kind == yaml.MappingNode {
			// A loop over anything but a written list may name no task.
			if loop := yamlFields(item)["for"]; loop != nil && len(items(loop)) == 0 {
				stop("computed-loop")
			}
			item = yamlFields(item)["task"]
		}
		if item == nil || item.Kind != yaml.ScalarNode || item.Value == "" || item.Tag == "!!null" {
			stop("unread-shape")
		}
	}
}

func yamlValue(n *yaml.Node) *yaml.Node {
	if n != nil && n.Kind == yaml.AliasNode {
		return n.Alias
	}
	return n
}

// yamlFields maps the keys of a mapping to their values, aliases followed.
func yamlFields(n *yaml.Node) map[string]*yaml.Node {
	out := map[string]*yaml.Node{}
	if n = yamlValue(n); n != nil && n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			out[n.Content[i].Value] = yamlValue(n.Content[i+1])
		}
	}
	return out
}

// taskfileOrderStops stops the tasks of a seed's file that call another task,
// or whose deps may not be what was read.
func (b *Graph) taskfileOrderStops(fr view.FileResult) {
	if fr.Result.Dialect != taskfileDialect {
		return
	}
	stop := func(from, reason string, line int) {
		for _, id := range b.symbolNodes(fr.Path, from, line) {
			b.stop(id, "order-unresolved", line, reason)
		}
	}
	for _, r := range fr.Result.References {
		if r.Edge == "calls" || r.Edge == "defers" {
			stop(r.From, "task-call", r.Line)
		}
	}
	for _, u := range fr.Result.Unresolved {
		if u.Edge == "calls" || u.Edge == "defers" {
			stop(u.From, "task-call", u.Line)
		}
	}
	for _, s := range b.taskfiles[fr.Path].stops {
		// The reader prefixes a key with the file's stem, as for Compose.
		stop(composePrefix(fr.Path)+s.task, s.reason, s.line)
	}
}

// taskfileJoined lists the files whose includes join them to a Taskfile: the
// file itself when it includes another, and each file that includes it or may.
func (b *Graph) taskfileJoined(seed string, files map[string]view.FileResult) []string {
	if files[seed].Result.Dialect != taskfileDialect {
		return nil
	}
	var out []string
	for p, fr := range files {
		if fr.Result.Dialect != taskfileDialect {
			continue
		}
		includes := b.taskfiles[p].includes
		joined := p == seed && len(includes) > 0 || p != seed && unreadOrder(fr)
		for _, target := range includes {
			switch {
			// A remote file is not the seed's.
			case strings.Contains(target, "://"):
			case target == "" || strings.Contains(target, "{{") || strings.HasPrefix(target, "$") ||
				strings.HasPrefix(target, "~") || path.IsAbs(target):
				joined = true
			default:
				t := path.Join(path.Dir(p), target)
				joined = joined || t == seed || t == path.Dir(seed)
			}
		}
		if joined {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}
