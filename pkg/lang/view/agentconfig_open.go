package view

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// OpenFile is one file in the tree that can name commands that run by themselves. Commands is nil
// unless Status is "read".
type OpenFile struct {
	Path     string        `json:"path"`
	Status   string        `json:"status"` // read or unknown
	Reason   string        `json:"reason,omitempty"`
	Commands []OpenCommand `json:"commands,omitzero"`
	// InheritedUnknown says that a devcontainer file names an image or a Feature, which can add
	// lifecycle commands that Commands does not hold: image, feature or image-and-feature.
	InheritedUnknown string `json:"inherited_unknown,omitempty"`
	// HooksDisabled says the file sets disableAllHooks.
	HooksDisabled bool `json:"hooks_disabled,omitempty"`
}

// OpenCommand is one entry that runs by itself. It never carries command text.
type OpenCommand struct {
	Event         string `json:"event,omitempty"`
	EventWithheld bool   `json:"event_withheld,omitempty"`
	Line          int    `json:"line"`
	// Commands is how many commands the entry holds.
	Commands int `json:"commands"`
	// Where is host or container. A task and a hook read host. A folder opened inside a
	// container runs them there.
	Where string `json:"where"`
	// OtherHandlers counts the hook handlers that are not commands.
	OtherHandlers int `json:"other_handlers,omitempty"`
	// CommandsUnknown says why Commands may not be every command: bad-shape or depends-on.
	CommandsUnknown string `json:"commands_unknown,omitempty"`
}

var lifecycleKeys = []string{"initializeCommand", "onCreateCommand", "updateContentCommand",
	"postCreateCommand", "postStartCommand", "postAttachCommand"}

// ReadOpenCommands reads the devcontainer files, .vscode/tasks.json and .claude/settings.json
// under fsys. All are read as JSON with comments and trailing commas. A file that is not there has
// no row. It runs nothing and fetches nothing.
//
// Provisional: see the package comment.
func ReadOpenCommands(fsys fs.FS) []OpenFile {
	out := []OpenFile{}
	read := func(name string, parse func(*jsonNode, *OpenFile) bool) {
		src, reason := readMCPFile(fsys, name)
		if reason == "absent" {
			return
		}
		var root *jsonNode
		if reason == "" {
			root, reason = positionedJSON(src)
		}
		file := OpenFile{Path: name, Status: "read", Commands: []OpenCommand{}}
		if reason == "" && (root.keys == nil || !parse(root, &file)) {
			reason = "bad-shape"
		}
		if reason != "" {
			file = OpenFile{Path: name, Status: "unknown", Reason: reason}
		}
		slices.SortFunc(file.Commands, func(a, b OpenCommand) int {
			return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Event, b.Event),
				cmp.Compare(a.Commands, b.Commands), cmp.Compare(a.OtherHandlers, b.OtherHandlers),
				cmp.Compare(a.CommandsUnknown, b.CommandsUnknown))
		})
		out = append(out, file)
	}
	read(".claude/settings.json", readHooks)
	read(".devcontainer.json", readDevcontainer)
	read(".devcontainer/devcontainer.json", readDevcontainer)
	var folders []fs.DirEntry
	var err error
	if linkedOutside(fsys, ".devcontainer") {
		err = fs.ErrPermission
	} else {
		folders, err = fs.ReadDir(fsys, ".devcontainer")
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		out = append(out, OpenFile{Path: ".devcontainer", Status: "unknown", Reason: "unreadable"})
	}
	for _, folder := range folders {
		if folder.IsDir() || folder.Type()&fs.ModeSymlink != 0 {
			name := path.Join(".devcontainer", folder.Name(), "devcontainer.json")
			// A link to a file has nothing under it.
			if linkedOutside(fsys, path.Dir(name)) {
				read(name, readDevcontainer)
			} else if info, err := fs.Stat(fsys, path.Dir(name)); err != nil || info.IsDir() {
				read(name, readDevcontainer)
			}
		}
	}
	read(".vscode/tasks.json", readTasks)
	slices.SortFunc(out, func(a, b OpenFile) int { return strings.Compare(a.Path, b.Path) })
	return out
}

func readDevcontainer(root *jsonNode, file *OpenFile) bool {
	for _, key := range lifecycleKeys {
		v, ok := root.keys[key]
		if !ok || v.value.scalar == nil && v.value.keys == nil && v.value.items == nil {
			continue
		}
		c := OpenCommand{Event: key, Line: v.line, Where: "container"}
		if key == "initializeCommand" {
			c.Where = "host"
		}
		forms := []*jsonNode{v.value}
		if v.value.keys != nil {
			forms = forms[:0]
			for _, member := range v.value.keys {
				forms = append(forms, member.value)
			}
		}
		for _, form := range forms {
			switch s, isString := form.scalar.(string); {
			case isString && s != "", len(form.items) > 0:
				c.Commands++
			case !isString && form.items == nil:
				c.CommandsUnknown = "bad-shape"
			}
		}
		file.Commands = append(file.Commands, c)
	}
	image := root.has("image") || root.has("build") || root.has("dockerFile") || root.has("dockerComposeFile")
	features := root.has("features") && len(root.keys["features"].value.keys) > 0
	switch {
	case image && features:
		file.InheritedUnknown = "image-and-feature"
	case image:
		file.InheritedUnknown = "image"
	case features:
		file.InheritedUnknown = "feature"
	}
	return true
}

var taskSystems = []string{"linux", "osx", "windows"}

// readTasks reads the tasks of the file and those of each operating system block.
func readTasks(root *jsonNode, file *OpenFile) bool {
	blocks := []*jsonNode{root}
	for _, system := range taskSystems {
		if block, ok := root.keys[system]; ok {
			blocks = append(blocks, block.value)
		}
	}
	for _, block := range blocks {
		tasks, ok := block.keys["tasks"]
		if !ok {
			continue
		}
		if tasks.value.items == nil {
			return false
		}
		for _, task := range tasks.value.items {
			if task.keys == nil {
				return false
			}
			options, ok := task.keys["runOptions"]
			if !ok {
				continue
			}
			on, ok := options.value.keys["runOn"]
			if !ok || on.value.scalar != "folderOpen" {
				continue
			}
			c := OpenCommand{Event: "folderOpen", Line: on.line, Where: "host"}
			if taskHasCommand(root, task) {
				c.Commands = 1
			}
			if task.has("dependsOn") {
				c.CommandsUnknown = "depends-on"
			}
			file.Commands = append(file.Commands, c)
		}
	}
	return true
}

// taskHasCommand reports whether a task starts a command of its own. A task of a type that an
// extension provides starts one without writing it.
func taskHasCommand(root, task *jsonNode) bool {
	written := func(n *jsonNode) bool { return n.has("command") || n.has("script") || n.has("task") }
	if written(task) {
		return true
	}
	for _, system := range taskSystems {
		if block, ok := task.keys[system]; ok && written(block.value) {
			return true
		}
	}
	switch kind, ok := task.keys["type"]; {
	case ok && kind.value.scalar != "shell" && kind.value.scalar != "process":
		return true
	}
	return !task.has("dependsOn") && root.has("command")
}

// readHooks reads hooks as event, matcher group, hooks. Each group is one entry.
func readHooks(root *jsonNode, file *OpenFile) bool {
	if off, ok := root.keys["disableAllHooks"]; ok {
		file.HooksDisabled = off.value.scalar == true
	}
	events, ok := root.keys["hooks"]
	if !ok {
		return true
	}
	if events.value.keys == nil {
		return false
	}
	for name, groups := range events.value.keys {
		if groups.value.items == nil {
			return false
		}
		for _, group := range groups.value.items {
			handlers, ok := group.keys["hooks"]
			if !ok || handlers.value.items == nil {
				return false
			}
			c := OpenCommand{Line: group.line, Where: "host"}
			c.Event, c.EventWithheld = mcpName(name)
			for _, handler := range handlers.value.items {
				kind, ok := handler.keys["type"]
				switch {
				case !ok:
					return false
				case kind.value.scalar == "command":
					c.Commands++
				default:
					c.OtherHandlers++
				}
			}
			file.Commands = append(file.Commands, c)
		}
	}
	return true
}

// jsonNode is one JSON value and the line it starts on. keys is set for an object, items for an
// array and scalar for any other value but null.
type jsonNode struct {
	line   int
	keys   map[string]jsonMember
	items  []*jsonNode
	scalar any
}

// jsonMember is one member of an object and the line of its key.
type jsonMember struct {
	line  int
	value *jsonNode
}

func (n *jsonNode) has(key string) bool {
	_, ok := n.keys[key]
	return ok
}

// positionedJSON reads JSON with comments and trailing commas and keeps the lines.
func positionedJSON(src []byte) (*jsonNode, string) {
	src, ok := plainJSON(src)
	if !ok || !json.Valid(src) {
		return nil, "syntax-error"
	}
	dec := json.NewDecoder(bytes.NewReader(src))
	dec.UseNumber()
	// offset and line follow the decoder, so each line is counted once.
	offset, line := 0, 1
	at := func(end int) int {
		line += bytes.Count(src[offset:end], []byte("\n"))
		offset = end
		return line
	}
	duplicate := false
	var value func() *jsonNode
	value = func() *jsonNode {
		start := int(dec.InputOffset())
		start += len(src[start:]) - len(bytes.TrimLeft(src[start:], " \t\r\n,:"))
		n := &jsonNode{line: at(start)}
		switch tok, _ := dec.Token(); tok {
		case json.Delim('{'):
			n.keys = map[string]jsonMember{}
			for dec.More() {
				k, _ := dec.Token()
				name, _ := k.(string)
				duplicate = duplicate || n.has(name)
				on := at(int(dec.InputOffset()))
				n.keys[name] = jsonMember{on, value()}
			}
			_, _ = dec.Token()
		case json.Delim('['):
			n.items = []*jsonNode{}
			for dec.More() {
				n.items = append(n.items, value())
			}
			_, _ = dec.Token()
		default:
			n.scalar = tok
		}
		return n
	}
	root := value()
	if duplicate {
		return nil, "duplicate-key"
	}
	return root, ""
}
