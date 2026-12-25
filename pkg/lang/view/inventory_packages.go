package view

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

const (
	// InputNPMPackage is a dependency a package.json declares.
	InputNPMPackage InputKind = "npm-package"
	// InputPythonPackage is a requirement a pyproject.toml declares.
	InputPythonPackage InputKind = "python-package"
	// InputGoModule is a module a go.mod requires.
	InputGoModule InputKind = "go-module"
)

var (
	declaredNPMName         = regexp.MustCompile(`^(@[A-Za-z0-9~*._-]+/)?[A-Za-z0-9~*._-]+$`)
	declaredPythonNameShape = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?$`)
	declaredNPMExact        = regexp.MustCompile(`^=?v?\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)
	declaredNPMRange        = regexp.MustCompile(`^([\^~<>=]|v?\d)[0-9A-Za-z.*^~<>=|+ -]*$`)
	declaredNPMCommit       = regexp.MustCompile(`#[0-9a-f]{40}$`)
	declaredPythonExact     = regexp.MustCompile(`^===?\s*[^,*\s]+$`)
	declaredPythonCommit    = regexp.MustCompile(`^@\s*git\+\S*@[0-9a-f]{40}(#\S*)?$`)
	declaredPoetryExact     = regexp.MustCompile(`^(==)?\s*\d+(\.\d+)*((a|b|rc)\d+)?(\.(post|dev)\d+)?$`)
	declaredFullCommit      = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// InventoryWithPackages is Inventory and the packages that the package.json,
// pyproject.toml and go.mod files declare, in one order. A package entry names
// the package and its group. It never holds the written version or URL, so a
// range reads constraint with no constraint text. A manifest or a form that is
// not read is one entry with value class unknown and a reason.
func InventoryWithPackages(files []FileResult) []InventoryEntry {
	out := appendDeclaredPackages(Inventory(files), files)
	sortInventory(out)
	return out
}

func appendDeclaredPackages(out []InventoryEntry, files []FileResult) []InventoryEntry {
	for _, file := range files {
		// A file with no bytes was not read, and the caller lists it as skipped.
		if file.Src == nil || !fs.ValidPath(file.Path) {
			continue
		}
		r := packageRead{file: file, out: out}
		switch path.Base(file.Path) {
		case "go.mod":
			r.kind = InputGoModule
			r.goMod()
		case "package.json":
			r.kind = InputNPMPackage
			r.npm()
		case "pyproject.toml":
			r.kind = InputPythonPackage
			r.pyproject()
		}
		out = r.out
	}
	return out
}

type packageRead struct {
	file FileResult
	kind InputKind
	out  []InventoryEntry
}

func (r *packageRead) add(name, group, pin string, line int) {
	r.out = append(r.out, InventoryEntry{Kind: r.kind, Reference: name, Group: group, PinClass: pin,
		Source: InputSite{Path: r.file.Path, Entity: name, Fact: group, Line: line}})
}

// gap records what was not read. The field is "manifest" where the whole file
// was not.
func (r *packageRead) gap(group, reason string, line int) {
	field := group
	if field == "" {
		field = "manifest"
	}
	r.out = append(r.out, InventoryEntry{Kind: r.kind, Group: group, PinClass: "unknown", ValueClass: "unknown", Reason: reason,
		Source: InputSite{Path: r.file.Path, Fact: field, Line: line}})
}

func (r *packageRead) goMod() {
	keep := func(_, v string) (string, error) { return v, nil }
	parsed, err := modfile.Parse("go.mod", r.file.Src, keep)
	if err != nil {
		r.gap("", "parse-error", 1)
		return
	}
	for _, require := range parsed.Require {
		name, version, line := require.Mod.Path, require.Mod.Version, require.Syntax.Start.Line
		group := "direct"
		if require.Indirect {
			group = "indirect"
		}
		if module.CheckImportPath(name) != nil {
			r.gap(group, "invalid-name", line)
			continue
		}
		pin := "tag"
		switch {
		// A replaced requirement is not built at the written version.
		case slices.ContainsFunc(parsed.Replace, func(x *modfile.Replace) bool {
			return x.Old.Path == name && (x.Old.Version == "" || x.Old.Version == version)
		}):
			pin = "unknown"
		case module.IsPseudoVersion(version):
			pin = "commit"
		}
		r.add(name, group, pin, line)
	}
}

func (r *packageRead) npm() {
	var root map[string]json.RawMessage
	if json.Unmarshal(r.file.Src, &root) != nil || root == nil {
		r.gap("", "parse-error", 1)
		return
	}
	type declared struct {
		pin  string
		line int
	}
	// As JSON.parse does, the last of two equal keys wins.
	groups := map[string]map[string]declared{}
	unread := map[string]int{}
	decoder := json.NewDecoder(bytes.NewReader(r.file.Src))
	line := func() int { return 1 + bytes.Count(r.file.Src[:decoder.InputOffset()], []byte("\n")) }
	// The whole file parsed above, so no token or value below fails.
	_, _ = decoder.Token()
	for decoder.More() {
		key, _ := decoder.Token()
		group, _ := key.(string)
		switch group {
		case "dependencies", "devDependencies", "peerDependencies", "optionalDependencies":
		default:
			var skip json.RawMessage
			_ = decoder.Decode(&skip)
			continue
		}
		delete(groups, group)
		delete(unread, group)
		at := line()
		if value := bytes.TrimLeft(r.file.Src[decoder.InputOffset():], " \t\r\n:"); len(value) == 0 || value[0] != '{' {
			var skip json.RawMessage
			_ = decoder.Decode(&skip)
			unread[group] = at
			continue
		}
		_, _ = decoder.Token()
		names := map[string]declared{}
		for decoder.More() {
			token, _ := decoder.Token()
			name, _ := token.(string)
			at := line()
			var value any
			_ = decoder.Decode(&value)
			pin := "unknown"
			if written, ok := value.(string); ok {
				pin = npmPin(strings.TrimSpace(written))
			}
			names[name] = declared{pin, at}
		}
		_, _ = decoder.Token()
		groups[group] = names
	}
	for group, at := range unread {
		r.gap(group, "unread-form", at)
	}
	for group, names := range groups {
		for name, d := range names {
			if !declaredNPMName.MatchString(name) {
				r.gap(group, "invalid-name", d.line)
				continue
			}
			r.add(name, group, d.pin, d.line)
		}
	}
}

func npmPin(written string) string {
	switch {
	case written == "" || written == "*" || written == "x" || written == "latest":
		return "unpinned"
	case declaredNPMExact.MatchString(written):
		return "tag"
	case declaredNPMRange.MatchString(written):
		return "constraint"
	case declaredNPMCommit.MatchString(written):
		return "commit"
	default:
		return "unknown"
	}
}

// poetryDependency gathers one Poetry dependency, which may be written as a
// string, an inline table or a table of its own.
type poetryDependency struct {
	name, group string
	line        int
	fields      map[string]string
}

type pyprojectRead struct {
	packageRead
	poetry []*poetryDependency
}

func (r *packageRead) pyproject() {
	var whole map[string]any
	if toml.Unmarshal(r.file.Src, &whole) != nil {
		r.gap("", "parse-error", 1)
		return
	}
	py := pyprojectRead{packageRead: *r}
	var parser unstable.Parser
	parser.Reset(r.file.Src)
	table := []string{}
	for parser.NextExpression() {
		switch e := parser.Expression(); e.Kind {
		case unstable.Table, unstable.ArrayTable:
			var line int
			table, line = py.key(e)
			// A dependency's own table declares it, also when it is empty.
			py.poetryAt(table, line)
		case unstable.KeyValue:
			py.keyValue(table, e)
		}
	}
	for _, d := range py.poetry {
		py.add(d.name, d.group, poetryPin(d.fields), d.line)
	}
	r.out = py.out
}

// key is the parts of a table header or a key-value, and the line they are on.
func (r *pyprojectRead) key(n *unstable.Node) ([]string, int) {
	parts, line := []string{}, 0
	for it := n.Key(); it.Next(); {
		if line == 0 {
			line = r.line(it.Node())
		}
		parts = append(parts, string(it.Node().Data))
	}
	return parts, line
}

func (r *pyprojectRead) line(n *unstable.Node) int {
	return 1 + bytes.Count(r.file.Src[:n.Raw.Offset], []byte("\n"))
}

// poetryAt is the Poetry dependency that the key path names or is below, and
// the rest of the path. It is nil for any other path and for the interpreter.
func (r *pyprojectRead) poetryAt(key []string, line int) (*poetryDependency, []string) {
	var size int
	switch {
	case len(key) > 3 && key[0] == "tool" && key[1] == "poetry" && (key[2] == "dependencies" || key[2] == "dev-dependencies"):
		size = 3
	case len(key) > 5 && key[0] == "tool" && key[1] == "poetry" && key[2] == "group" && key[4] == "dependencies":
		size = 5
	default:
		return nil, nil
	}
	name, group := key[size], strings.Join(key[:size], ".")
	if name == "python" {
		return nil, nil
	}
	if !declaredPythonNameShape.MatchString(name) {
		r.gap(group, "invalid-name", line)
		return nil, nil
	}
	for _, d := range r.poetry {
		if d.name == name && d.group == group {
			return d, key[size+1:]
		}
	}
	d := &poetryDependency{name: name, group: group, line: line, fields: map[string]string{}}
	r.poetry = append(r.poetry, d)
	return d, key[size+1:]
}

func (r *pyprojectRead) keyValue(table []string, n *unstable.Node) {
	parts, line := r.key(n)
	key := append(slices.Clone(table), parts...)
	value := n.Value()
	if d, rest := r.poetryAt(key, line); d != nil {
		switch {
		case len(rest) == 1:
			d.fields[rest[0]] = string(value.Data)
		case value.Kind == unstable.String:
			d.fields["version"] = string(value.Data)
		case value.Kind == unstable.InlineTable:
			for it := value.Children(); it.Next(); {
				r.keyValue(key, it.Node())
			}
		default:
			d.fields["multiple"] = ""
		}
		return
	}
	group := strings.Join(key, ".")
	switch {
	case group == "project.dependencies", group == "build-system.requires",
		len(key) == 3 && key[0] == "project" && key[1] == "optional-dependencies",
		len(key) == 2 && key[0] == "dependency-groups":
		r.requirements(group, value, line)
	case group == "project.dynamic":
		for it := value.Children(); it.Next(); {
			if field := string(it.Node().Data); field == "dependencies" || field == "optional-dependencies" {
				r.gap("project."+field, "dynamic", line)
			}
		}
	case group == "tool.uv.dev-dependencies", group == "tool.rye.dev-dependencies",
		len(key) == 5 && key[0] == "tool" && key[1] == "hatch" && key[2] == "envs" && (key[4] == "dependencies" || key[4] == "extra-dependencies"),
		len(key) >= 3 && key[0] == "tool" && key[1] == "pdm" && key[2] == "dev-dependencies":
		r.gap(group, "unread-form", line)
	case value.Kind == unstable.InlineTable:
		for it := value.Children(); it.Next(); {
			r.keyValue(key, it.Node())
		}
	}
}

// requirements reads an array of PEP 508 strings. A dependency group also
// holds include-group tables, which name no package.
func (r *pyprojectRead) requirements(group string, value *unstable.Node, line int) {
	if value.Kind != unstable.Array {
		r.gap(group, "unread-form", line)
		return
	}
	for it := value.Children(); it.Next(); {
		item := it.Node()
		if item.Kind != unstable.String {
			if item.Kind != unstable.InlineTable || !strings.HasPrefix(group, "dependency-groups.") {
				r.gap(group, "unread-form", line)
			}
			continue
		}
		written := strings.TrimSpace(string(item.Data))
		name, rest := written, ""
		if end := strings.IndexAny(written, "[(<>=!~;@ \t\r\n"); end >= 0 {
			name, rest = written[:end], written[end:]
		}
		if !declaredPythonNameShape.MatchString(name) {
			r.gap(group, "invalid-name", r.line(item))
			continue
		}
		r.add(name, group, pythonPin(rest), r.line(item))
	}
}

// pythonPin classes what a PEP 508 requirement writes after its name.
func pythonPin(rest string) string {
	rest = strings.TrimSpace(rest)
	if strings.HasPrefix(rest, "[") {
		_, rest, _ = strings.Cut(rest, "]")
		rest = strings.TrimSpace(rest)
	}
	if strings.HasPrefix(rest, "@") {
		// A marker after a URL needs a space, so a ; inside the URL stays.
		url, _, _ := strings.Cut(rest, " ;")
		if declaredPythonCommit.MatchString(strings.TrimSpace(url)) {
			return "commit"
		}
		return "unknown"
	}
	rest, _, _ = strings.Cut(rest, ";")
	rest = strings.TrimSpace(strings.Trim(strings.TrimSpace(rest), "()"))
	switch {
	case rest == "":
		return "unpinned"
	case declaredPythonExact.MatchString(rest):
		return "tag"
	case strings.ContainsRune("<>=!~", rune(rest[0])):
		return "constraint"
	default:
		return "unknown"
	}
}

func poetryPin(fields map[string]string) string {
	version, hasVersion := fields["version"]
	_, git := fields["git"]
	switch {
	case git && declaredFullCommit.MatchString(fields["rev"]):
		return "commit"
	case git && fields["tag"] != "":
		return "tag"
	case git && fields["branch"] != "":
		return "branch"
	case git || !hasVersion:
		return "unknown"
	case version == "*":
		return "unpinned"
	case declaredPoetryExact.MatchString(version):
		return "tag"
	case version != "" && strings.ContainsRune("^~<>=!0123456789", rune(version[0])):
		return "constraint"
	default:
		return "unknown"
	}
}
