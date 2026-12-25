package view

import (
	"bytes"
	"errors"
	"io"
	"maps"
	"math"
	"path"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// gitlabReserved are the top-level keys that are not jobs.
var gitlabReserved = []string{"default", "include", "stages", "variables", "workflow", "spec", "image", "services",
	"cache", "before_script", "after_script", "types"}

func gitlabFile(name string) bool {
	base := path.Base(name)
	return !installedPath(name) && (strings.HasSuffix(base, ".gitlab-ci.yml") || strings.HasSuffix(base, ".gitlab-ci.yaml") ||
		strings.HasPrefix(name, ".gitlab/ci/") && (path.Ext(name) == ".yml" || path.Ext(name) == ".yaml"))
}

// gitlabPipeline is one CI file. Its jobs, templates and anchors are resolved
// inside it, so what another file defines reads as a gap.
type gitlabPipeline struct {
	r    *callReader
	name string
	src  []byte
	top  [][2]*yaml.Node
	// holder is the top-level key a script item is written under.
	holder map[*yaml.Node]string
	lines  map[*yaml.Node]func(int) int
	// read holds the items a job's script has taken, and at the place of each
	// call in the report.
	read map[*yaml.Node]bool
	at   map[gitlabCall]int
	// includes holds the files this one includes that are read.
	included []string
	// unread is true with an include that is not read, and foreign when another
	// file, read or not, could give a job its before_script.
	unread, foreign bool
	// others holds the other files of the same pipelines, and root is true
	// when no file includes this one.
	others []*gitlabPipeline
	root   bool
	// broken is the number of items before the first one that was not resolved.
	broken int
}

type gitlabCall struct {
	line, nth  int
	tool, name string
}

// readGitLabCommandCalls reads before_script, script and after_script of each
// job of the CI files and of the local files they include. A script a job takes
// from extends, default, an anchor or !reference is listed where it is written,
// with that key as From.
func (r *callReader) readGitLabCommandCalls(names []string) {
	var queue []string
	for _, name := range names {
		if gitlabFile(name) {
			queue = append(queue, name)
		}
	}
	var pipelines []*gitlabPipeline
	queued := map[string]bool{}
	for _, name := range queue {
		queued[name] = true
	}
	for i := 0; i < len(queue); i++ {
		name := queue[i]
		src, reason := r.source.read(name)
		if reason != "" {
			r.gap(name, 0, reason)
			continue
		}
		root := lastDocument(src)
		r.budget = maxTaskNodes
		top, ok := yamlMembers(root, &r.budget)
		if !ok {
			r.gap(name, 0, "invalid-yaml")
			continue
		}
		p := &gitlabPipeline{r: r, name: name, src: src, top: top, holder: map[*yaml.Node]string{},
			lines: map[*yaml.Node]func(int) int{}, read: map[*yaml.Node]bool{}, at: map[gitlabCall]int{}}
		for _, file := range p.includes(names) {
			if file == "" {
				p.unread = true
				continue
			}
			p.included = append(p.included, file)
			if !queued[file] {
				queued[file] = true
				queue = append(queue, file)
			}
		}
		pipelines = append(pipelines, p)
	}
	findForeign(pipelines)
	for _, p := range pipelines {
		p.r.budget = maxTaskNodes
		p.jobs()
	}
}

// fallback is the value a job of this file takes when it has none.
func (p *gitlabPipeline) fallback(key string) *yaml.Node {
	if value := p.field(yamlField(p.top, "default"), key); value != nil {
		return value
	}
	return yamlField(p.top, key)
}

var shellMove = regexp.MustCompile(`(^|[^\w-])(cd|pushd|popd)($|[^\w-])`)

func mentionsMove(node *yaml.Node, budget *int) bool {
	if *budget--; *budget <= 0 {
		return false
	}
	node = yamlTarget(node)
	if node.Tag == "!reference" || node.Kind == yaml.ScalarNode && shellMove.MatchString(node.Value) {
		return true
	}
	return slices.ContainsFunc(node.Content, func(child *yaml.Node) bool { return mentionsMove(child, budget) })
}

// findForeign marks the files whose jobs may take, from outside them, a
// before_script that moves the shell: one that another file of the same
// pipeline writes, or that a file which is not read could write. A file that no other includes wins over its includes.
func findForeign(pipelines []*gitlabPipeline) {
	byName := map[string]*gitlabPipeline{}
	includers := map[string][]string{}
	for _, p := range pipelines {
		byName[p.name] = p
		for _, file := range p.included {
			includers[file] = append(includers[file], p.name)
		}
	}
	// reach adds to seen every file that next leads to.
	reach := func(seen map[string]bool, next func(string) []string) {
		queue := slices.Sorted(maps.Keys(seen))
		for i := 0; i < len(queue); i++ {
			for _, name := range next(queue[i]) {
				if !seen[name] {
					seen[name] = true
					queue = append(queue, name)
				}
			}
		}
	}
	has, moves := map[string]bool{}, map[string]bool{}
	for _, p := range pipelines {
		p.r.budget = maxTaskNodes
		before := p.fallback("before_script")
		has[p.name] = before != nil
		// A !reference is taken to move the shell, since its items are elsewhere.
		moves[p.name] = before != nil && (mentionsMove(before, &p.r.budget) || p.r.budget <= 0)
	}
	for _, p := range pipelines {
		all := map[string]bool{p.name: true}
		reach(all, func(name string) []string { return includers[name] })
		reach(all, func(name string) []string {
			if file := byName[name]; file != nil {
				return file.included
			}
			return nil
		})
		p.root = len(includers[p.name]) == 0
		for _, name := range slices.Sorted(maps.Keys(all)) {
			if file := byName[name]; name != p.name && file != nil {
				p.others = append(p.others, file)
			}
		}
		related := map[string]bool{p.name: true}
		reach(related, func(name string) []string { return includers[name] })
		// The before_script of a file that no other includes wins over all it
		// includes, so when every such file has one, those are the candidates.
		var tops []string
		won := true
		for name := range related {
			if len(includers[name]) == 0 {
				tops, won = append(tops, name), won && has[name]
			}
		}
		if won && len(tops) != 0 {
			p.foreign = slices.ContainsFunc(tops, func(name string) bool { return name != p.name && moves[name] })
			continue
		}
		reach(related, func(name string) []string {
			if file := byName[name]; file != nil {
				return file.included
			}
			return nil
		})
		p.foreign = p.unread && !has[p.name]
		for name := range related {
			if file := byName[name]; name != p.name && file != nil && (file.unread || moves[name]) {
				p.foreign = true
			}
		}
	}
}

// lastDocument is the configuration of a CI file, which may follow a spec header.
func lastDocument(src []byte) *yaml.Node {
	decoder := yaml.NewDecoder(bytes.NewReader(src))
	var last *yaml.Node
	for {
		var document yaml.Node
		if err := decoder.Decode(&document); err != nil {
			if !errors.Is(err, io.EOF) {
				return nil
			}
			return last
		}
		if len(document.Content) == 1 {
			last = document.Content[0]
		}
	}
}

// includes returns one entry per include, the file of a local one that is read
// or the empty string with a gap.
func (p *gitlabPipeline) includes(names []string) []string {
	node := yamlField(p.top, "include")
	if node == nil {
		return nil
	}
	entries := []*yaml.Node{node}
	if node.Kind == yaml.SequenceNode {
		entries = node.Content
	}
	var out []string
	for _, entry := range entries {
		entry = yamlTarget(entry)
		local := entry
		if entry.Kind == yaml.MappingNode {
			local = p.field(entry, "local")
		}
		if local == nil || local.Kind != yaml.ScalarNode || strings.Contains(local.Value, "://") {
			p.r.gap(p.name, entry.Line, "include-not-read")
			out = append(out, "")
			continue
		}
		pattern := strings.TrimPrefix(local.Value, "/")
		found := false
		for _, name := range names {
			if ok, _ := path.Match(pattern, name); (ok || name == pattern) && !strings.Contains(pattern, "**") {
				out, found = append(out, name), true
			}
		}
		if !found {
			p.r.gap(p.name, entry.Line, "include-not-in-tree")
			out = append(out, "")
		}
	}
	return out
}

func (p *gitlabPipeline) field(node *yaml.Node, name string) *yaml.Node {
	return p.r.field(node, name)
}

// lookup returns a job's value of key after extends: its own, or that of the
// last parent that has one. missing is true when a parent that could give it is
// not in the file.
func (p *gitlabPipeline) lookup(job *yaml.Node, key string, depth int) (value *yaml.Node, missing bool) {
	if value = p.field(job, key); value != nil || depth > maxTaskDepth {
		return value, depth > maxTaskDepth
	}
	extends := p.field(job, "extends")
	if extends == nil {
		return nil, false
	}
	parents := []*yaml.Node{extends}
	if extends.Kind == yaml.SequenceNode {
		parents = extends.Content
	}
	for _, parent := range slices.Backward(parents) {
		node := yamlField(p.top, yamlTarget(parent).Value)
		if node == nil {
			return nil, true
		}
		if value, missing = p.lookup(node, key, depth+1); value != nil || missing {
			return value, missing
		}
	}
	return nil, false
}

// items flattens a script value into its lines, following !reference.
func (p *gitlabPipeline) items(node *yaml.Node, depth int, out []*yaml.Node) []*yaml.Node {
	node = yamlTarget(node)
	if p.r.budget--; node == nil || depth > maxTaskDepth || p.r.budget < 0 {
		if node != nil {
			p.r.gap(p.name, node.Line, "not-read")
			p.broken = min(p.broken, len(out))
		}
		return out
	}
	switch {
	case node.Tag == "!reference":
		// Another file may give the referenced key other items.
		if len(node.Content) != 0 && slices.ContainsFunc(p.others, func(other *gitlabPipeline) bool {
			written := yamlField(other.top, node.Content[0].Value)
			return written != nil && yamlField(p.top, node.Content[0].Value) != nil && mentionsMove(written, &p.r.budget)
		}) {
			p.broken = min(p.broken, len(out))
		}
		var target *yaml.Node
		for i, key := range node.Content {
			switch {
			case i == 0:
				target = yamlField(p.top, key.Value)
			case i == 1 && target != nil:
				target, _ = p.lookup(target, key.Value, 0)
			default:
				target = p.field(target, key.Value)
			}
		}
		if target == nil {
			p.r.gap(p.name, node.Line, "reference-not-in-file")
			p.broken = min(p.broken, len(out))
			return out
		}
		return p.items(target, depth+1, out)
	case node.Kind == yaml.SequenceNode:
		for _, child := range node.Content {
			out = p.items(child, depth+1, out)
		}
	case node.Kind == yaml.ScalarNode:
		out = append(out, node)
	}
	return out
}

func (p *gitlabPipeline) hold(node *yaml.Node, key string, depth int) {
	if node.Kind == yaml.ScalarNode {
		p.holder[node] = key
	}
	if depth > maxTaskDepth {
		return
	}
	for _, child := range node.Content {
		p.hold(child, key, depth+1)
	}
}

// inherits reports whether a job takes a default of this key.
func (p *gitlabPipeline) inherits(job *yaml.Node, key string) bool {
	inherit, _ := p.lookup(job, "inherit", 0)
	only := p.field(inherit, "default")
	switch {
	case only == nil:
		return true
	case only.Kind == yaml.SequenceNode:
		return slices.ContainsFunc(only.Content, func(n *yaml.Node) bool { return n.Value == key })
	}
	return yamlTrue(only)
}

// shell runs a job's before_script and script, which share one shell. reason
// says why its before_script is not known.
func (p *gitlabPipeline) shell(before, script *yaml.Node, shell, reason string, leftover bool) {
	p.broken = math.MaxInt
	items := p.items(script, 0, p.items(before, 0, nil))
	switch {
	case reason != "":
		p.run(items, shell, leftover, 0, reason)
	default:
		p.run(items, shell, leftover, p.broken, "reference-not-in-file")
	}
}

// merged reports whether another file writes the job, or a parent of it, so
// that its script may start elsewhere. GitLab merges the two key by key. moves
// is true when the before_script read here moves the shell.
func (p *gitlabPipeline) merged(name string, job *yaml.Node, moves bool) bool {
	// What a file no other includes writes itself wins.
	if p.root && p.field(job, "before_script") != nil {
		return false
	}
	names, seen := []string{name}, map[string]bool{name: true}
	add := func(extends *yaml.Node) {
		if extends == nil {
			return
		}
		parents := []*yaml.Node{extends}
		if extends.Kind == yaml.SequenceNode {
			parents = extends.Content
		}
		for _, parent := range parents {
			if value := yamlTarget(parent).Value; !seen[value] {
				seen[value], names = true, append(names, value)
			}
		}
	}
	for i := 0; i < len(names); i++ {
		add(p.field(yamlField(p.top, names[i]), "extends"))
		for _, other := range p.others {
			node := yamlField(other.top, names[i])
			if p.field(node, "extends") != nil {
				return true
			}
			before := p.field(node, "before_script")
			if before != nil && (moves || mentionsMove(before, &p.r.budget)) {
				return true
			}
		}
	}
	return false
}

// before returns the before_script of a job and why it is not known.
func (p *gitlabPipeline) before(name string, job *yaml.Node) (*yaml.Node, string) {
	value, reason := p.ownBefore(job)
	if reason == "" && p.merged(name, job, value != nil && mentionsMove(value, &p.r.budget)) {
		reason = "before-script-not-in-file"
	}
	return value, reason
}

// ownBefore is before as this file alone, and the defaults, give it.
func (p *gitlabPipeline) ownBefore(job *yaml.Node) (*yaml.Node, string) {
	value, missing := p.lookup(job, "before_script", 0)
	switch {
	case missing:
		return nil, "extends-not-in-file"
	case value != nil || !p.inherits(job, "before_script"):
		return value, ""
	case p.foreign:
		return p.fallback("before_script"), "before-script-not-in-file"
	}
	return p.fallback("before_script"), ""
}

func (p *gitlabPipeline) jobs() {
	for _, pair := range p.top {
		p.hold(pair[1], pair[0].Value, 0)
	}
	defaults := yamlField(p.top, "default")
	var templates [][2]*yaml.Node
	for _, pair := range p.top {
		name, job := pair[0].Value, yamlTarget(pair[1])
		if slices.Contains(gitlabReserved, name) || job.Kind != yaml.MappingNode {
			continue
		}
		if strings.HasPrefix(name, ".") {
			templates = append(templates, [2]*yaml.Node{pair[0], job})
			continue
		}
		p.r.budget = maxTaskNodes
		sections := map[string]*yaml.Node{}
		unread := false
		for _, key := range []string{"script", "after_script"} {
			value, missing := p.lookup(job, key, 0)
			if value == nil && !missing && key != "script" && p.inherits(job, key) {
				value = p.fallback(key)
			}
			sections[key], unread = value, unread || missing
		}
		before, reason := p.before(name, job)
		unread = unread || reason == "extends-not-in-file"
		if unread {
			p.r.gap(p.name, pair[0].Line, "extends-not-in-file")
		}
		trigger, _ := p.lookup(job, "trigger", 0)
		run, _ := p.lookup(job, "run", 0)
		if sections["script"] == nil && trigger == nil && run == nil && (unread || p.unread || len(p.included) != 0) {
			p.r.gap(p.name, pair[0].Line, "script-not-in-file")
		}
		tags, _ := p.lookup(job, "tags", 0)
		shell := ""
		if mentions(tags, "windows", &p.r.budget) {
			shell = "pwsh"
		}
		p.shell(before, sections["script"], shell, reason, false)
		p.shell(nil, sections["after_script"], shell, "", false)
	}
	// What no job took is still written here: a template another file extends,
	// or a default every job replaces.
	for _, pair := range templates {
		p.r.budget = maxTaskNodes
		node := pair[1]
		before, reason := p.before(pair[0].Value, node)
		p.shell(before, p.field(node, "script"), "", reason, true)
		p.shell(nil, p.field(node, "after_script"), "", "", true)
	}
	p.r.budget = maxTaskNodes
	p.shell(p.field(defaults, "before_script"), nil, "", "", true)
	p.shell(nil, p.field(defaults, "after_script"), "", "", true)
	for _, key := range []string{"before_script", "after_script"} {
		p.r.budget = maxTaskNodes
		p.shell(nil, yamlField(p.top, key), "", "", true)
	}
}

// run reads the items of one shell, which share its directory. A call that two
// jobs run in different directories reads unknown, and so does one in an item
// from the index from on, with reason. leftover adds only the calls no job has.
func (p *gitlabPipeline) run(items []*yaml.Node, shell string, leftover bool, from int, reason string) {
	if len(items) == 0 || leftover && !slices.ContainsFunc(items, func(n *yaml.Node) bool { return !p.read[n] }) {
		return
	}
	var text strings.Builder
	starts := make([]int, len(items))
	for i, item := range items {
		p.read[item] = true
		starts[i] = text.Len()
		text.WriteString(item.Value)
		text.WriteByte('\n')
	}
	item := func(at int) int {
		i, exact := slices.BinarySearch(starts, at)
		if !exact {
			i--
		}
		return max(i, 0)
	}
	// From is known once the line is, so the line function records the item.
	holders := map[int]string{}
	last := map[int]int{}
	calls := p.r.collect(scriptSite{file: p.name, source: CallInGitLab, text: text.String(), shell: shell,
		dir: taskDir{path: ".", rooted: true}, line: func(at int) int {
			i := item(at)
			node := items[i]
			if p.lines[node] == nil {
				p.lines[node] = scalarLines(p.src, node)
			}
			line := p.lines[node](at - starts[i])
			holders[line], last[line] = p.holder[node], max(last[line], i)
			return line
		}})
	seen := map[gitlabCall]int{}
	for _, call := range calls {
		key := gitlabCall{line: call.Line, tool: call.Tool, name: call.Name}
		seen[key]++
		key.nth = seen[key]
		call.From = holders[call.Line]
		if last[call.Line] >= from {
			unknownCall(&call, reason)
		}
		i, ok := p.at[key]
		if !ok {
			p.at[key] = len(p.r.report.Calls)
			p.r.report.Calls = append(p.r.report.Calls, call)
			continue
		}
		old := &p.r.report.Calls[i]
		if !leftover && (old.Dir != call.Dir || old.Status != call.Status) {
			unknownCall(old, "directory-varies")
		}
	}
}

// unknownCall takes back what was read about where a call runs.
func unknownCall(call *CommandCall, reason string) {
	call.Status, call.Reason = CallUnknown, reason
	call.Dir, call.Entry, call.TargetFile, call.TargetLine = "", "", "", 0
}

// collect reads one site's calls into a list of their own.
func (r *callReader) collect(site scriptSite) []CommandCall {
	from := len(r.report.Calls)
	r.script(site)
	calls := slices.Clone(r.report.Calls[from:])
	r.report.Calls = r.report.Calls[:from]
	return calls
}
