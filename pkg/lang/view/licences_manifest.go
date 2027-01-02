package view

import (
	"bytes"
	"encoding/json"
	"path"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
)

// Further states of a declared licence. The others are those of a file and a tag.
const (
	// LicenceByFile is a licence that a manifest gives by naming a file.
	LicenceByFile = "by-file"
	// LicenceLegacyForm is a form the ecosystem accepts that is not an SPDX expression.
	LicenceLegacyForm = "legacy-form"
)

// ManifestLicence is what one package.json or Cargo.toml declares for its package. Line is the line of the field.
// FromPath and FromLine locate the workspace field an inherited Cargo licence comes from. Reason is set for unknown.
type ManifestLicence struct {
	Expression string `json:"expression,omitempty"`
	State      string `json:"state"`
	Reason     string `json:"reason,omitempty"`
	Line       int    `json:"line,omitempty"`
	FromPath   string `json:"from_path,omitempty"`
	FromLine   int    `json:"from_line,omitempty"`
}

// ReadNPMLicence classes the license field of a decoded package.json or npm lockfile entry. The expression is set only
// when the state is listed, and no other written text is returned.
func ReadNPMLicence(fields map[string]any) (expression, state string) {
	value := fields["license"]
	if value == nil {
		if fields["licenses"] != nil {
			return "", LicenceLegacyForm
		}
		return "", LicenceNoneWritten
	}
	switch value := value.(type) {
	case map[string]any, []any:
		return "", LicenceLegacyForm
	case string:
		upper := strings.ToUpper(strings.TrimSpace(value))
		switch {
		case upper == "UNLICENSED":
			return "", LicenceLegacyForm
		case strings.HasPrefix(upper, "SEE LICENSE IN"):
			return "", LicenceByFile
		}
		return declaredLicence(value)
	}
	return "", LicenceCustom
}

func declaredLicence(value string) (expression, state string) {
	if len(value) <= maxLicenceValue {
		if expression = canonicalLicence(value); expression != "" {
			return expression, LicenceListed
		}
	}
	return "", LicenceCustom
}

// cargoLicence also reads the old MIT/Apache-2.0 spelling, which Cargo accepts.
func cargoLicence(value string) (expression, state string) {
	if len(value) <= maxLicenceValue && strings.Contains(value, "/") {
		ids, _ := spdxIDs()
		for part := range strings.SplitSeq(value, "/") {
			if ids[strings.ToLower(strings.TrimSpace(part))] == "" {
				return "", LicenceCustom
			}
		}
		return "", LicenceLegacyForm
	}
	return declaredLicence(value)
}

// manifestSource is what the walk keeps of one manifest until every file is read.
type manifestSource struct {
	npm   *ManifestLicence
	cargo map[string]any
	lines map[string]int // By dotted key, for license and license-file.
	bad   string
}

func readManifestSource(name string, source []byte) *manifestSource {
	source = withoutByteOrderMark(source)
	switch path.Base(name) {
	case "package.json":
		read := readPackageJSONLicence(source)
		return &manifestSource{npm: &read}
	case "Cargo.toml":
		out := &manifestSource{lines: map[string]int{}}
		if toml.Unmarshal(source, &out.cargo) != nil {
			out.bad = "syntax-error"
			return out
		}
		var p unstable.Parser
		p.Reset(source)
		var table []string
		for p.NextExpression() {
			e := p.Expression()
			var key []string
			offset := -1
			for it := e.Key(); it.Next(); {
				if offset < 0 {
					offset = int(it.Node().Raw.Offset)
				}
				key = append(key, string(it.Node().Data))
			}
			if e.Kind == unstable.KeyValue {
				key = append(slices.Clone(table), key...)
			} else {
				table = key
			}
			for _, field := range []string{"package.license", "package.license-file", "project.license", "project.license-file", "workspace.package.license", "workspace.package.license-file"} {
				joined := strings.Join(key, ".")
				if out.lines[field] == 0 && (joined == field || strings.HasPrefix(joined, field+".")) {
					out.lines[field] = 1 + bytes.Count(source[:offset], []byte("\n"))
				}
			}
		}
		return out
	}
	return nil
}

func readPackageJSONLicence(source []byte) ManifestLicence {
	var fields map[string]any
	if json.Unmarshal(source, &fields) != nil || fields == nil {
		return ManifestLicence{State: LicenceUnknown, Reason: "syntax-error"}
	}
	var out ManifestLicence
	out.Expression, out.State = ReadNPMLicence(fields)
	// The last of two equal keys wins, as in the decode above.
	d := json.NewDecoder(bytes.NewReader(source))
	_, _ = d.Token()
	at := map[string]int{}
	for d.More() {
		key, err := d.Token()
		var value json.RawMessage
		if err != nil {
			break
		}
		name, _ := key.(string)
		at[name] = int(d.InputOffset())
		if d.Decode(&value) != nil {
			break
		}
	}
	offset, ok := at["license"]
	if !ok || fields["license"] == nil {
		offset, ok = at["licenses"]
	}
	if ok && out.State != LicenceNoneWritten {
		out.Line = 1 + bytes.Count(source[:offset], []byte("\n"))
	}
	return out
}

// readManifestLicences sets the declared licence of every manifest, following license.workspace inside the tree.
func readManifestLicences(files []LicenceFile) {
	cargo := map[string]*LicenceFile{} // By directory.
	var pathDependencies []string
	for i := range files {
		f := &files[i]
		if path.Base(f.Path) == "Cargo.toml" {
			cargo[path.Dir(f.Path)] = f
			if f.source != nil {
				pathDependencies = appendPathDependencies(pathDependencies, path.Dir(f.Path), f.source.cargo, false)
			}
		}
	}
	for i := range files {
		f := &files[i]
		name := path.Base(f.Path)
		switch {
		case name != "package.json" && name != "Cargo.toml":
		case f.source == nil:
			f.Manifest = &ManifestLicence{State: LicenceUnknown, Reason: f.Reason}
		case f.source.npm != nil:
			f.Manifest = f.source.npm
		case f.source.bad != "":
			f.Manifest = &ManifestLicence{State: LicenceUnknown, Reason: f.source.bad}
		default:
			f.Manifest = cargoManifestLicence(path.Dir(f.Path), f.source, cargo, pathDependencies)
		}
	}
}

// cargoManifestLicence returns nil for a manifest with no package, such as a virtual workspace root.
func cargoManifestLicence(dir string, m *manifestSource, cargo map[string]*LicenceFile, pathDependencies []string) *ManifestLicence {
	// Cargo prefers [package] when both tables are present.
	table := "package"
	if _, present := m.cargo[table]; !present {
		table = "project"
	}
	pkg, ok := m.cargo[table].(map[string]any)
	if !ok {
		return nil
	}
	if table == "project" {
		// Since edition 2024 this alias is rejected. A workspace
		// edition is not known from this table alone.
		switch pkg["edition"] {
		case nil, "2015", "2018", "2021":
		default:
			return &ManifestLicence{State: LicenceUnknown, Reason: "unsupported-project-edition"}
		}
	}
	for _, field := range []string{"license", "license-file"} {
		value, written := pkg[field]
		if !written {
			continue
		}
		out := &ManifestLicence{State: LicenceCustom, Line: m.lines[table+"."+field]}
		if table, ok := value.(map[string]any); ok && table["workspace"] == true {
			root, reason := cargoWorkspace(dir, pkg, cargo, pathDependencies)
			if reason == "" {
				workspace, _ := root.source.cargo["workspace"].(map[string]any)
				shared, _ := workspace["package"].(map[string]any)
				value = shared[field]
				if value == nil {
					reason = "workspace-field-missing"
				} else {
					out.FromPath, out.FromLine = root.Path, root.source.lines["workspace.package."+field]
				}
			}
			if reason != "" {
				out.State, out.Reason = LicenceUnknown, reason
				return out
			}
		}
		if text, ok := value.(string); ok {
			if field == "license" {
				out.Expression, out.State = cargoLicence(text)
			} else {
				out.State = LicenceByFile
			}
		}
		return out
	}
	return &ManifestLicence{State: LicenceNoneWritten}
}

// cargoWorkspace finds the manifest the package inherits from: the one package.workspace names, or the nearest one at
// or above the package with a workspace table that does not exclude it. That table must hold the package: as its own,
// by a members pattern, or as a path dependency.
func cargoWorkspace(dir string, pkg map[string]any, cargo map[string]*LicenceFile, pathDependencies []string) (*LicenceFile, string) {
	if named, ok := pkg["workspace"].(string); ok {
		root := cargo[path.Join(dir, named)]
		if root == nil || root.source == nil || root.source.cargo["workspace"] == nil {
			return nil, "workspace-root-not-found"
		}
		return root, ""
	}
	for at := dir; ; at = path.Dir(at) {
		if root := cargo[at]; root != nil {
			if root.source == nil || root.source.bad != "" {
				return nil, "workspace-root-unread"
			}
			if workspace, ok := root.source.cargo["workspace"].(map[string]any); ok {
				// As in Cargo, only a members entry written as a path overrides exclude, not one that is a pattern.
				if at == dir || !underPaths(at, dir, workspace["exclude"]) || underPaths(at, dir, workspace["members"]) {
					if at == dir || matchesPattern(at, dir, workspace["members"]) || slices.Contains(pathDependencies, dir) {
						return root, ""
					}
					return nil, "not-a-workspace-member"
				}
			}
		}
		if at == "." {
			return nil, "workspace-root-not-found"
		}
	}
}

// underPaths says whether dir is at or below a listed path of the workspace at root.
func underPaths(root, dir string, list any) bool {
	entries, _ := list.([]any)
	return slices.ContainsFunc(entries, func(entry any) bool {
		text, ok := entry.(string)
		at := path.Join(root, text)
		return ok && (dir == at || strings.HasPrefix(dir, at+"/"))
	})
}

// matchesPattern says whether a members pattern of the workspace at root names dir.
func matchesPattern(root, dir string, list any) bool {
	entries, _ := list.([]any)
	return slices.ContainsFunc(entries, func(entry any) bool {
		text, ok := entry.(string)
		return ok && matchSegments(strings.Split(path.Join(root, text), "/"), strings.Split(dir, "/"))
	})
}

// matchSegments matches as path.Match does, segment by segment. A "**" segment stands for any number of
// directories, and for at least one when it ends the pattern.
func matchSegments(pattern, dir []string) bool {
	for len(pattern) > 0 && pattern[0] != "**" {
		if len(dir) == 0 {
			return false
		}
		if matched, _ := path.Match(pattern[0], dir[0]); !matched {
			return false
		}
		pattern, dir = pattern[1:], dir[1:]
	}
	if len(pattern) == 0 {
		return len(dir) == 0
	}
	if len(pattern) == 1 {
		return len(dir) > 0
	}
	for i := range dir {
		if matchSegments(pattern[1:], dir[i:]) {
			return true
		}
	}
	return false
}

// appendPathDependencies collects the directories that any dependencies table of a manifest points to.
func appendPathDependencies(out []string, dir string, table map[string]any, dependencies bool) []string {
	for key, value := range table {
		child, ok := value.(map[string]any)
		if !ok {
			continue
		}
		if target, ok := child["path"].(string); ok && dependencies {
			out = append(out, path.Join(dir, target))
			continue
		}
		out = appendPathDependencies(out, dir, child, strings.HasSuffix(key, "dependencies") || key == "patch" || key == "replace" || dependencies)
	}
	return out
}
