package view

import (
	"bytes"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// releaseObjects names the API group of each object whose pins are listed, and
// the kind of an entry for a document of it that cannot be decoded.
var releaseObjects = map[string]struct {
	group string
	kind  InputKind
}{
	"HelmRelease":    {"helm.toolkit.fluxcd.io", InputHelmChart},
	"OCIRepository":  {"source.toolkit.fluxcd.io", InputOCIArtifact},
	"GitRepository":  {"source.toolkit.fluxcd.io", InputGitSource},
	"Application":    {"argoproj.io", InputGitSource},
	"ApplicationSet": {"argoproj.io", InputGitSource},
}

var (
	documentStart    = regexp.MustCompile(`^---(\s|$)`)
	writtenGroup     = regexp.MustCompile(`(?m)^apiVersion:[ \t]*["']?([a-z0-9.]+)/`)
	writtenKind      = regexp.MustCompile(`(?m)^kind:[ \t]*["']?([A-Za-z]+)`)
	objectCommit     = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	exactRevision    = regexp.MustCompile(`^v?\d+\.\d+\.\d+([-+][0-9A-Za-z.+-]+)?$`)
	rangedRevision   = regexp.MustCompile(`[*^~<>=| ]|\.[xX]$`)
	refClassByPrefix = map[string]string{"refs/heads/": "branch", "refs/tags/": "tag"}
)

// releaseReader lists the pins of one document. base is the count of lines of
// the file before the document.
type releaseReader struct {
	out  []InventoryEntry
	file FileResult
	base int
	// lists holds the items of each List already entered, true once read.
	// An alias can reach one twice, or from inside itself.
	lists map[*yaml.Node]bool
}

// releaseField is one key of a mapping. A nil value means the key is absent.
type releaseField struct {
	value *yaml.Node
	line  int
}

// text is the scalar written at the field. It is not read when the value is
// templated or is not a scalar. A null or absent value reads as empty.
func (f releaseField) text() (string, bool) {
	switch {
	case f.value == nil || f.value.Tag == "!!null":
		return "", true
	case f.value.Kind != yaml.ScalarNode || strings.Contains(f.value.Value, "{{") || strings.Contains(f.value.Value, "${"):
		return "", false
	}
	return f.value.Value, true
}

func resolved(n *yaml.Node) *yaml.Node {
	if n != nil && n.Kind == yaml.AliasNode {
		return n.Alias
	}
	return n
}

// lookup reads one key of a mapping. A key that is written twice, or that a
// merge could supply, is present with a value that cannot be read.
func lookup(n *yaml.Node, key string) releaseField {
	var out releaseField
	n = resolved(n)
	if n == nil || n.Kind != yaml.MappingNode {
		return out
	}
	var merged releaseField
	for i := 0; i+1 < len(n.Content); i += 2 {
		switch n.Content[i].Value {
		case key:
			if out.value != nil {
				return releaseField{value: &yaml.Node{Kind: yaml.SequenceNode}, line: out.line}
			}
			out = releaseField{value: resolved(n.Content[i+1]), line: n.Content[i].Line}
		case "<<":
			merged = releaseField{value: &yaml.Node{Kind: yaml.SequenceNode}, line: n.Content[i].Line}
		}
	}
	if out.value == nil {
		return merged
	}
	return out
}

func unreadableMapping(f releaseField) bool {
	return f.value != nil && f.value.Tag != "!!null" && f.value.Kind != yaml.MappingNode
}

// descend follows keys. It adds an unknown entry and reports false where a
// written value on the way is not a mapping.
func (r *releaseReader) descend(n *yaml.Node, kind InputKind, fact string, keys ...string) (*yaml.Node, bool) {
	for _, key := range keys {
		f := lookup(n, key)
		if f.value == nil || f.value.Tag == "!!null" {
			return nil, false
		}
		if unreadableMapping(f) {
			r.add(InventoryEntry{Kind: kind, PinClass: "unknown"}, fact, f.line)
			return nil, false
		}
		n = f.value
	}
	return n, true
}

func (r *releaseReader) add(entry InventoryEntry, fact string, line int) {
	line += r.base
	entry.Source = InputSite{Path: r.file.Path, Fact: fact, Line: line}
	// The innermost object that holds the line.
	start := 0
	for _, symbol := range r.file.Result.Symbols {
		if symbol.Kind == "K8sWorkload" && symbol.Line <= line && line <= symbol.EndLine && symbol.Line > start {
			start, entry.Source.Entity = symbol.Line, symbol.Key
		}
	}
	r.out = append(r.out, entry)
}

// appendReleasePins lists the chart and source versions that Flux and Argo CD
// objects pin. It reads the file's bytes, since no fact carries these values.
func appendReleasePins(out []InventoryEntry, file FileResult) []InventoryEntry {
	if !bytes.Contains(file.Src, []byte("apiVersion")) {
		return out
	}
	r := releaseReader{out: out, file: file, lists: map[*yaml.Node]bool{}}
	lines := strings.SplitAfter(string(file.Src), "\n")
	start := 0
	for i := 1; i <= len(lines); i++ {
		if i < len(lines) && !documentStart.MatchString(lines[i]) {
			continue
		}
		text := strings.Join(lines[start:i], "")
		r.base = start
		var doc yaml.Node
		if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
			r.undecoded(text)
		} else if len(doc.Content) == 1 {
			r.object(doc.Content[0])
		}
		start = i
	}
	return r.out
}

// undecoded adds one unknown entry for a document that names a listed object.
func (r *releaseReader) undecoded(text string) {
	group, kind := writtenGroup.FindStringSubmatch(text), writtenKind.FindStringSubmatchIndex(text)
	if group == nil || kind == nil {
		return
	}
	if object, ok := releaseObjects[text[kind[2]:kind[3]]]; ok && object.group == group[1] {
		r.add(InventoryEntry{Kind: object.kind, PinClass: "unknown"}, "kind", 1+strings.Count(text[:kind[0]], "\n"))
	}
}

func (r *releaseReader) object(n *yaml.Node) {
	n = resolved(n)
	kind, _ := lookup(n, "kind").text()
	version, _ := lookup(n, "apiVersion").text()
	if items := lookup(n, "items"); kind == "List" && items.value != nil {
		r.list(items)
		return
	}
	object, ok := releaseObjects[kind]
	if group, _, _ := strings.Cut(version, "/"); !ok || group != object.group {
		return
	}
	switch kind {
	case "HelmRelease":
		r.helmRelease(n)
	case "OCIRepository":
		r.fluxSource(n, object.kind, "digest", "semver", "tag")
	case "GitRepository":
		r.fluxSource(n, object.kind, "commit", "name", "semver", "tag", "branch")
	case "Application":
		r.argoSources(n, "spec")
	case "ApplicationSet":
		r.argoSources(n, "spec", "template", "spec")
	}
}

// list reads each item once. A List that holds itself adds an unknown entry.
func (r *releaseReader) list(items releaseField) {
	read, entered := r.lists[items.value]
	switch {
	case read:
		return
	case entered:
		r.add(InventoryEntry{Kind: InputGitSource, PinClass: "unknown"}, "items", items.line)
		return
	}
	r.lists[items.value] = false
	for _, item := range items.value.Content {
		r.object(item)
	}
	r.lists[items.value] = true
}

func (r *releaseReader) helmRelease(n *yaml.Node) {
	const prefix = "spec.chart.spec."
	spec, ok := r.descend(n, InputHelmChart, "spec.chart", "spec", "chart", "spec")
	if !ok {
		return
	}
	chart, version := lookup(spec, "chart"), lookup(spec, "version")
	if chart.value == nil && version.value == nil {
		return
	}
	name, _ := chart.text()
	r.chartPin(InventoryEntry{Kind: InputHelmChart, Reference: name}, prefix, "version", version, chart.line)
}

// chartPin adds the entry of a chart whose version is the field named key.
func (r *releaseReader) chartPin(entry InventoryEntry, prefix, key string, version releaseField, chartLine int) {
	fact, line := prefix+key, version.line
	switch value, read := version.text(); {
	case !read:
		entry.PinClass = "unknown"
	case value == "":
		entry.PinClass = "untagged"
		if version.value == nil {
			fact, line = prefix+"chart", chartLine
		}
	default:
		entry.PinClass, entry.Constraint = "constraint", value
	}
	r.add(entry, fact, line)
}

// fluxSource adds one entry for each written key of spec.ref.
func (r *releaseReader) fluxSource(n *yaml.Node, kind InputKind, keys ...string) {
	spec, ok := r.descend(n, kind, "spec", "spec")
	if !ok {
		return
	}
	address, ref := lookup(spec, "url"), lookup(spec, "ref")
	written, _ := address.text()
	entry := InventoryEntry{Kind: kind, Reference: publicAddress(written), PinClass: "unknown"}
	if unreadableMapping(ref) {
		r.add(entry, "spec.ref", ref.line)
		return
	}
	found := false
	for _, key := range keys {
		field := lookup(ref.value, key)
		value, read := field.text()
		if field.value == nil || (read && value == "") {
			continue
		}
		found = true
		row := entry
		switch {
		case !read:
		case key == "semver":
			row.PinClass, row.Constraint = "constraint", value
		default:
			switch key {
			case "name":
				row.PinClass = refClass(value)
			default:
				row.PinClass = key
			}
			row.Reference = revisionReference(entry.Reference, value, key == "tag" && kind == InputOCIArtifact)
		}
		r.add(row, "spec.ref."+key, field.line)
	}
	if found {
		return
	}
	entry.PinClass = "untagged"
	switch {
	case ref.value != nil:
		r.add(entry, "spec.ref", ref.line)
	case address.value != nil:
		r.add(entry, "spec.url", address.line)
	}
}

func (r *releaseReader) argoSources(n *yaml.Node, path ...string) {
	prefix := strings.Join(path, ".")
	spec, ok := r.descend(n, InputGitSource, prefix, path...)
	if !ok {
		return
	}
	if source := lookup(spec, "source"); source.value != nil && source.value.Tag != "!!null" {
		r.argoSource(source.value, prefix+".source", source.line)
	}
	sources := lookup(spec, "sources")
	switch {
	case sources.value == nil || sources.value.Tag == "!!null":
	case sources.value.Kind != yaml.SequenceNode || sources.value.Line == 0:
		r.add(InventoryEntry{Kind: InputGitSource, PinClass: "unknown"}, prefix+".sources", sources.line)
	default:
		for _, item := range sources.value.Content {
			r.argoSource(resolved(item), prefix+".sources", item.Line)
		}
	}
}

func (r *releaseReader) argoSource(n *yaml.Node, prefix string, at int) {
	if n.Kind != yaml.MappingNode {
		r.add(InventoryEntry{Kind: InputGitSource, PinClass: "unknown"}, prefix, at)
		return
	}
	prefix += "."
	address, chart, revision := lookup(n, "repoURL"), lookup(n, "chart"), lookup(n, "targetRevision")
	written, _ := address.text()
	if chart.value != nil {
		name, _ := chart.text()
		r.chartPin(InventoryEntry{Kind: InputHelmChart, Reference: name, Repository: publicAddress(written)},
			prefix, "targetRevision", revision, chart.line)
		return
	}
	entry := InventoryEntry{Kind: InputGitSource, Reference: publicAddress(written), PinClass: "unknown"}
	fact, line := prefix+"targetRevision", revision.line
	switch value, read := revision.text(); {
	case !read:
	case value == "":
		entry.PinClass = "untagged"
		if revision.value == nil {
			if address.value == nil {
				return
			}
			fact, line = prefix+"repoURL", address.line
		}
	default:
		entry.PinClass = revisionClass(value)
		if entry.PinClass == "constraint" {
			entry.Constraint = value
		} else {
			entry.Reference = revisionReference(entry.Reference, value, false)
		}
	}
	r.add(entry, fact, line)
}

// refClass reads a full Git ref name.
func refClass(value string) string {
	for prefix, class := range refClassByPrefix {
		if strings.HasPrefix(value, prefix) {
			return class
		}
	}
	return "unknown"
}

// revisionClass reads an Argo CD Git revision. A short name can be a tag or a
// branch, so only the default branch names read as a branch.
func revisionClass(value string) string {
	switch {
	case objectCommit.MatchString(value):
		return "commit"
	case slices.Contains([]string{"HEAD", "main", "master"}, value):
		return "branch"
	case rangedRevision.MatchString(value):
		return "constraint"
	case exactRevision.MatchString(value):
		return "tag"
	}
	return refClass(value)
}

func revisionReference(address, revision string, tag bool) string {
	switch {
	case address == "":
		return ""
	case tag:
		return address + ":" + revision
	}
	return address + "@" + revision
}

// publicAddress drops the user, the query and the fragment of a repository
// address, since each can carry a credential.
func publicAddress(address string) string {
	if strings.Contains(address, "://") {
		u, err := url.Parse(address)
		if err != nil {
			return ""
		}
		u.User, u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = nil, "", false, "", ""
		return u.String()
	}
	address, _, _ = strings.Cut(address, "?")
	address, _, _ = strings.Cut(address, "#")
	host, _, _ := strings.Cut(address, "/")
	return address[strings.LastIndex(host, "@")+1:]
}
