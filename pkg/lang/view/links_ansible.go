package view

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"gopkg.in/yaml.v3"
)

const ansibleFamily = "ansible"

// ansibleRoleParts are the role folders whose main file a role use loads, each
// with the parameter that names another file of the folder.
var ansibleRoleParts = [...]struct{ dir, from string }{
	{"defaults", "defaults_from"}, {"handlers", "handlers_from"}, {"meta", ""},
	{"tasks", "tasks_from"}, {"vars", "vars_from"},
}

type ansibleJoin struct {
	byPath map[string][]FileResult
	dirs   map[string]bool
	queue  []string
	seen   map[string]bool
	// items holds the plays and tasks of the file being read. An anchor can
	// hold itself.
	items map[*yaml.Node]bool
	out   []Link
	// unread holds the named files whose bytes the caller did not give.
	unread []string
}

// ansibleSite is one file being read.
type ansibleSite struct {
	file     string
	playbook bool
}

// ansibleLinks links each Ansible file to what it loads: imported playbooks,
// task files, variable files and roles. A file that is loaded as a playbook or a
// task file is read for its own loads even where no dialect claimed it, and a
// written path is read whatever its name. The reader's include
// symbols do not tell the key apart, so the bytes are parsed here.
func ansibleLinks(files []FileResult, byPath map[string][]FileResult, out []Link) []Link {
	return ansibleRun(files, byPath, out).out
}

// AnsibleUnread lists, sorted, the files that a playbook or a task file names
// and that came without bytes. NeedsSource cannot tell them by their names, so
// a reader of a tree loads them and asks again, until it has none left to
// load. Provisional.
func AnsibleUnread(files []FileResult) []string {
	byPath := make(map[string][]FileResult, len(files))
	for _, file := range files {
		byPath[file.Path] = append(byPath[file.Path], file)
	}
	unread := ansibleRun(files, byPath, nil).unread
	slices.Sort(unread)
	return unread
}

func ansibleRun(files []FileResult, byPath map[string][]FileResult, out []Link) *ansibleJoin {
	j := &ansibleJoin{byPath: byPath, seen: map[string]bool{}, out: out}
	for _, file := range files {
		if file.Result.Dialect == ansibleFamily {
			j.enqueueYAML(file.Path)
		}
	}
	if len(j.queue) == 0 {
		return j
	}
	j.dirs = map[string]bool{}
	for name := range byPath {
		for dir := path.Dir(name); dir != "." && dir != "/" && !j.dirs[dir]; dir = path.Dir(dir) {
			j.dirs[dir] = true
		}
	}
	for i := 0; i < len(j.queue); i++ {
		j.read(j.queue[i])
	}
	return j
}

// enqueueYAML queues a file that no written path names, so only by its name.
func (j *ansibleJoin) enqueueYAML(name string) {
	if ext := path.Ext(name); ext == ".yml" || ext == ".yaml" {
		j.enqueue(name)
	}
}

func (j *ansibleJoin) enqueue(name string) {
	if !j.seen[name] {
		j.seen[name] = true
		j.queue = append(j.queue, name)
	}
}

func (j *ansibleJoin) read(name string) {
	docs, ok := []*yaml.Node(nil), true
	for _, file := range j.byPath[name] {
		if unreadAnsible(file) || file.Src == nil {
			if !unreadAnsible(file) {
				j.unread = append(j.unread, name)
			}
			ok = false
			break
		}
		decoder := yaml.NewDecoder(bytes.NewReader(file.Src))
		for {
			var doc yaml.Node
			if err := decoder.Decode(&doc); err != nil {
				ok = errors.Is(err, io.EOF)
				break
			}
			docs = append(docs, doc.Content...)
		}
		break
	}
	if !ok {
		j.out = append(j.out, Link{Family: ansibleFamily, Edge: "loads", From: LinkEnd{Path: name}, Strategy: "repo-path", Status: "unknown", Reason: "unreadable"})
		return
	}
	j.items = map[*yaml.Node]bool{}
	for _, doc := range docs {
		switch doc.Kind {
		case yaml.SequenceNode:
			site := ansibleSite{file: name}
			site.playbook = slices.ContainsFunc(doc.Content, ansiblePlay)
			for _, item := range doc.Content {
				j.item(site, item)
			}
		case yaml.MappingNode:
			base := path.Base(name)
			if path.Base(path.Dir(name)) == "meta" && (base == "main.yml" || base == "main.yaml") {
				for _, role := range yamlItems(ansibleMap(doc)["dependencies"]) {
					j.roleEntry(ansibleSite{file: name}, "dependencies", role)
				}
			}
		}
	}
}

// ansiblePlay reports a top-level item that only a playbook holds.
func ansiblePlay(item *yaml.Node) bool {
	keys := ansibleMap(item)
	return keys["hosts"] != nil || ansibleKey(keys, "import_playbook") != nil
}

func (j *ansibleJoin) playbookFile(name string) bool {
	for _, file := range j.byPath[name] {
		var doc []yaml.Node
		if yaml.Unmarshal(file.Src, &doc) == nil && len(doc) > 0 && ansiblePlay(&doc[0]) {
			return true
		}
	}
	return false
}

// item reads one play or task.
func (j *ansibleJoin) item(site ansibleSite, node *yaml.Node) {
	node = yamlDeref(node)
	keys := ansibleMap(node)
	if keys == nil || j.items[node] {
		return
	}
	j.items[node] = true
	if value := ansibleKey(keys, "import_playbook"); value != nil {
		j.path(site, "import_playbook", value, ansibleWord(value.Value), false)
		return
	}
	for _, entry := range yamlItems(keys["vars_files"]) {
		j.varsFile(site, entry)
	}
	for _, role := range yamlItems(keys["roles"]) {
		j.roleEntry(site, "roles", role)
	}
	for _, list := range []string{"pre_tasks", "tasks", "post_tasks", "handlers", "block", "rescue", "always"} {
		for _, task := range yamlItems(keys[list]) {
			j.item(site, task)
		}
	}
	looped := keys["loop"] != nil
	for key := range keys {
		looped = looped || strings.HasPrefix(key, "with_")
	}
	for _, edge := range []string{"import_tasks", "include_tasks", "include_vars"} {
		value := ansibleKey(keys, edge)
		if value == nil {
			continue
		}
		written, at := "", value
		if params := ansibleMap(value); params != nil {
			if file := params["file"]; file != nil {
				written, at = file.Value, file
			} else if params["dir"] != nil {
				j.unknown(site, edge, "repo-path", value.Line, "directory")
				continue
			}
		} else {
			written = ansibleWord(value.Value)
		}
		j.path(site, edge, at, written, looped)
	}
	for _, edge := range []string{"import_role", "include_role"} {
		value := ansibleKey(keys, edge)
		if value == nil {
			continue
		}
		params := ansibleMap(value)
		if params == nil {
			params = map[string]*yaml.Node{}
			for field := range strings.FieldsSeq(value.Value) {
				if key, v, ok := strings.Cut(field, "="); ok {
					params[key] = &yaml.Node{Kind: yaml.ScalarNode, Value: v, Line: value.Line}
				}
			}
		}
		if looped {
			j.unknown(site, edge, "role-name", value.Line, "needs-render")
		} else {
			j.role(site, edge, params["name"], value.Line, params)
		}
	}
}

func (j *ansibleJoin) unknown(site ansibleSite, edge, strategy string, line int, reason string) {
	j.out = append(j.out, Link{Family: ansibleFamily, Edge: edge, From: LinkEnd{Path: site.file}, Strategy: strategy, Line: line, Status: "unknown", Reason: reason})
}

func (j *ansibleJoin) linked(site ansibleSite, edge, strategy string, line int, target string) {
	link := Link{Family: ansibleFamily, Edge: edge, From: LinkEnd{Path: site.file}, Strategy: strategy, Line: line, Status: "linked", To: &LinkEnd{Path: target}}
	for _, file := range j.byPath[target] {
		if unreadAnsible(file) {
			link.Status, link.Reason, link.To = "unknown", "unreadable", nil
		}
	}
	j.out = append(j.out, link)
}

// unreadAnsible is unreadableLinkFile for a loaded file: one that no dialect
// claimed, or that more than one could, is still read.
func unreadAnsible(file FileResult) bool {
	skip := file.Result.Skipped
	return file.Err != "" || file.Result.Incomplete || (skip != "" && skip != lang.SkipUnclassified && skip != lang.SkipAmbiguous)
}

// ansibleRefusal is the reason a written path cannot be looked up, or "".
func ansibleRefusal(written string) string {
	switch {
	case written == "":
		return "unreadable"
	case strings.Contains(written, "{{") || strings.Contains(written, "{%"):
		return "needs-render"
	case strings.HasPrefix(written, "/") || strings.HasPrefix(written, "~"):
		return "outside-tree"
	}
	return ""
}

// ansibleCollection reports a name of the form namespace.collection.name.
func ansibleCollection(name string) bool {
	switch path.Ext(name) {
	case ".yml", ".yaml", ".json":
		return false
	}
	return !strings.Contains(name, "/") && strings.Count(name, ".") >= 2
}

// searchDirs lists where Ansible looks for the file an edge names, in order.
func (site ansibleSite) searchDirs(edge string) []string {
	dir, role := path.Dir(site.file), ansibleRoleOf(site.file)
	var dirs []string
	switch edge {
	case "import_playbook":
		return []string{dir}
	case "include_vars", "vars_files":
		if role != "" {
			dirs = append(dirs, path.Join(role, "vars"))
		}
		dirs = append(dirs, path.Join(dir, "vars"), dir)
		if role != "" {
			dirs = append(dirs, path.Join(role, "tasks"), role)
		}
	default:
		dirs = append(dirs, dir)
		if role != "" {
			dirs = append(dirs, path.Join(role, "tasks"), role)
		}
	}
	return dirs
}

// ansibleRoleOf is the role folder that holds name, or "". A role may be
// nested in folders under roles/.
func ansibleRoleOf(name string) string {
	parts := strings.Split(name, "/")
	for i := len(parts) - 2; i >= 0; i-- {
		switch parts[i] {
		case "tasks", "handlers", "meta":
			return strings.Join(parts[:i], "/")
		case "defaults", "vars":
			if slices.Contains(parts[:i], "roles") {
				return strings.Join(parts[:i], "/")
			}
		}
	}
	return ""
}

// underRoles reports a folder below a roles folder.
func underRoles(dir string) bool {
	return strings.HasPrefix(dir, "roles/") || strings.Contains(dir, "/roles/")
}

// find returns the first search place that holds written. Without one it
// returns the reason, and the place a missing file was expected at.
func (j *ansibleJoin) find(site ansibleSite, edge, written string) (target, reason string) {
	dirs := site.searchDirs(edge)
	for _, dir := range dirs {
		if escapesTree(dir, written) {
			continue
		}
		candidate := path.Join(dir, written)
		if len(j.byPath[candidate]) > 0 {
			return candidate, ""
		}
	}
	if escapesTree(path.Dir(site.file), written) {
		return "", "outside-tree"
	}
	expected := path.Join(path.Dir(site.file), written)
	switch {
	case unreadableLinkParent(j.byPath, expected):
		return "", "unreadable"
	// A task file is also searched from the folder of the playbook that
	// loads it, which its own path does not say.
	case !site.playbook && j.elsewhere(site, path.Clean(written)):
		return "", "search-path"
	}
	return expected, reasonAbsent
}

// elsewhere reports a file that ends in written, outside every other role.
func (j *ansibleJoin) elsewhere(site ansibleSite, written string) bool {
	own := ansibleRoleOf(site.file)
	for name := range j.byPath {
		if name != written && !strings.HasSuffix(name, "/"+written) {
			continue
		}
		// A playbook is no task or variable file.
		if role := ansibleRoleOf(name); (!underRoles(role) || role == own) && !j.playbookFile(name) {
			return true
		}
	}
	return false
}

func (j *ansibleJoin) path(site ansibleSite, edge string, at *yaml.Node, written string, looped bool) {
	reason := ansibleRefusal(written)
	if reason == "" && looped {
		reason = "needs-render"
	}
	// A file of the tree with three dotted parts is no collection name.
	if reason == "" && edge == "import_playbook" && ansibleCollection(written) && len(j.byPath[path.Join(path.Dir(site.file), written)]) == 0 {
		reason = "collection"
	}
	if reason != "" {
		j.unknown(site, edge, "repo-path", at.Line, reason)
		return
	}
	target, reason := j.find(site, edge, written)
	switch reason {
	case "":
		j.linked(site, edge, "repo-path", at.Line, target)
		if edge == "import_playbook" || edge == "import_tasks" || edge == "include_tasks" {
			j.enqueue(target)
		}
	case reasonAbsent:
		link := Link{Family: ansibleFamily, Edge: edge, From: LinkEnd{Path: site.file}, Strategy: "repo-path", Line: at.Line}
		link.missing(target)
		j.out = append(j.out, link)
	default:
		j.unknown(site, edge, "repo-path", at.Line, reason)
	}
}

// varsFile reads one vars_files entry. A list entry loads the first of its
// files that exists.
func (j *ansibleJoin) varsFile(site ansibleSite, entry *yaml.Node) {
	choices := []*yaml.Node{entry}
	if entry.Kind == yaml.SequenceNode {
		choices = yamlItems(entry)
		for _, choice := range choices {
			if ansibleRefusal(choice.Value) != "" {
				break
			}
			if target, reason := j.find(site, "vars_files", choice.Value); reason == "" {
				j.linked(site, "vars_files", "repo-path", choice.Line, target)
				return
			}
		}
	}
	for _, choice := range choices {
		j.path(site, "vars_files", choice, choice.Value, false)
	}
}

// roleEntry reads one item of a roles or dependencies list.
func (j *ansibleJoin) roleEntry(site ansibleSite, edge string, node *yaml.Node) {
	name, params := node, ansibleMap(node)
	if params != nil {
		name = params["role"]
		if name == nil {
			name = params["name"]
		}
	}
	j.role(site, edge, name, node.Line, params)
}

// role links the files that one use of a role loads.
func (j *ansibleJoin) role(site ansibleSite, edge string, name *yaml.Node, line int, params map[string]*yaml.Node) {
	written := ""
	if name != nil {
		written, line = name.Value, name.Line
	}
	reason := ansibleRefusal(written)
	if reason == "" && ansibleCollection(written) {
		reason = "collection"
	}
	root := ""
	if reason == "" {
		if root = j.roleDir(site, written); root == "" {
			reason = reasonAbsent
		}
	}
	if reason != "" {
		j.unknown(site, edge, "role-name", line, reason)
		return
	}
	loaded := false
	for _, part := range ansibleRoleParts {
		file, from := "main", params[part.from]
		if from != nil {
			file = from.Value
			if reason := ansibleRefusal(file); reason != "" {
				j.unknown(site, edge, "role-name", from.Line, reason)
				loaded = true
				continue
			}
		}
		base := path.Join(root, part.dir, file)
		var targets []string
		for _, candidate := range []string{base + ".yml", base + ".yaml", base} {
			if len(j.byPath[candidate]) > 0 {
				targets = []string{candidate}
				break
			}
		}
		// A folder in place of a defaults or vars file loads each file in it.
		if targets == nil && (part.dir == "defaults" || part.dir == "vars") && j.dirs[base] {
			targets = j.yamlUnder(base)
		}
		for _, target := range targets {
			j.linked(site, edge, "role-name", line, target)
			loaded = true
			if part.dir == "tasks" || part.dir == "handlers" || part.dir == "meta" {
				j.enqueueYAML(target)
			}
		}
		switch {
		case targets != nil:
		case from != nil:
			expected := base
			if ext := path.Ext(file); ext != ".yml" && ext != ".yaml" {
				expected += ".yml"
			}
			link := Link{Family: ansibleFamily, Edge: edge, From: LinkEnd{Path: site.file}, Strategy: "role-name", Line: from.Line}
			if unreadableLinkParent(j.byPath, expected) {
				link.Status, link.Reason = "unknown", "unreadable"
			} else {
				link.missing(expected)
			}
			j.out = append(j.out, link)
			loaded = true
		}
	}
	if !loaded {
		j.unknown(site, edge, "role-name", line, "no-entry-file")
	}
}

// yamlUnder lists the YAML files below dir, sorted.
func (j *ansibleJoin) yamlUnder(dir string) []string {
	var out []string
	for name := range j.byPath {
		if ext := path.Ext(name); strings.HasPrefix(name, dir+"/") && (ext == ".yml" || ext == ".yaml") {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// roleDir is the folder of a role: beside the file's playbook first, then the
// repository roles folder. A role that only a configured path finds is not seen.
func (j *ansibleJoin) roleDir(site ansibleSite, name string) string {
	dir := path.Dir(site.file)
	var candidates []string
	if role := ansibleRoleOf(site.file); underRoles(role) {
		candidates = append(candidates, path.Join(path.Dir(role), name))
	} else {
		candidates = append(candidates, path.Join(dir, "roles", name))
		if path.Base(dir) == "tasks" {
			candidates = append(candidates, path.Join(path.Dir(dir), "roles", name))
		}
	}
	candidates = append(candidates, path.Join("roles", name))
	// A name with a slash may also be a path from the file's folder.
	if strings.Contains(name, "/") {
		candidates = append(candidates, path.Join(dir, name))
	}
	for _, candidate := range candidates {
		if fs.ValidPath(candidate) && j.dirs[candidate] {
			return candidate
		}
	}
	return ""
}

// ansibleKey is the value of a module key, written short or fully qualified.
func ansibleKey(keys map[string]*yaml.Node, name string) *yaml.Node {
	for _, prefix := range []string{"", "ansible.builtin.", "ansible.legacy."} {
		if value := keys[prefix+name]; value != nil {
			return value
		}
	}
	return nil
}

// ansibleWord is the file of a free-form value: its file= argument, or its
// first word. A templated value is kept whole.
func ansibleWord(value string) string {
	if strings.Contains(value, "{{") || strings.Contains(value, "{%") {
		return value
	}
	fields := strings.Fields(value)
	for _, field := range fields {
		if file, ok := strings.CutPrefix(field, "file="); ok {
			return file
		}
	}
	if len(fields) == 0 || strings.Contains(fields[0], "=") {
		return ""
	}
	return fields[0]
}

// ansibleMap is a mapping's values by key, or nil where node is no mapping.
func ansibleMap(node *yaml.Node) map[string]*yaml.Node {
	if node != nil && node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	out := map[string]*yaml.Node{}
	for i := 0; i+1 < len(node.Content); i += 2 {
		out[node.Content[i].Value] = node.Content[i+1]
	}
	return out
}
