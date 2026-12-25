package view

import (
	"bytes"
	"errors"
	"io"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const (
	// reasonNoName is a name that the file it is used in does not declare.
	reasonNoName = "name-not-declared"
	// reasonOptional is a dependency that may be undeclared by its own words.
	reasonOptional = "optional-dependency"
	nameStrategyIn = "in-file-name"
)

// nameUse is one use of a name. A nil declared set, or an empty name with a
// reason, is a use that cannot be decided.
type nameUse struct {
	edge, from, name, reason string
	line                     int
}

// inFileNameLinks joins the names a workflow, an action or a Compose file uses
// to the names the same file declares. It reads FileResult.Src.
func inFileNameLinks(file FileResult, byPath map[string][]FileResult, out []Link) []Link {
	// A file whose declarations the dialect reader could not all read is still
	// read here, because the names come from its own bytes.
	if file.Src == nil || file.Result.Skipped != "" || !utf8.Valid(file.Src) {
		return out
	}
	family := file.Result.Dialect
	link := func(u nameUse, declared string) Link {
		l := Link{
			Family: family, Edge: u.edge, From: LinkEnd{Path: file.Path, Key: u.from},
			Strategy: nameStrategyIn, Line: u.line, Status: "unknown", Reason: u.reason,
		}
		switch {
		case u.reason != "":
		case declared != "":
			l.Status, l.To = "linked", &LinkEnd{Path: file.Path, Key: declared}
		default:
			l.Status, l.Reason, l.Target = "missing", reasonNoName, &LinkEnd{Path: file.Path, Key: u.name}
		}
		return l
	}
	var docs []*yaml.Node
	decoder := yaml.NewDecoder(bytes.NewReader(file.Src))
	for {
		doc := &yaml.Node{}
		if err := decoder.Decode(doc); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			edge := "needs"
			if family == "docker-compose" {
				edge = "depends_on"
			}
			return append(out, link(nameUse{edge: edge, line: 1, reason: "parse-error"}, ""))
		}
		docs = append(docs, doc)
	}
	if len(docs) == 0 {
		return out
	}
	if family == "docker-compose" {
		return composeNameLinks(file, byPath, docs, link, out)
	}
	return actionsNameLinks(file, docs[0], link, out)
}

// yamlDeref follows an alias to what it names.
func yamlDeref(n *yaml.Node) *yaml.Node {
	if n != nil && n.Kind == yaml.DocumentNode && len(n.Content) > 0 {
		n = n.Content[0]
	}
	if n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

// yamlPairs calls each with every key and written value of a mapping.
func yamlPairs(n *yaml.Node, each func(key, value *yaml.Node)) {
	if n = yamlDeref(n); n == nil || n.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		each(n.Content[i], n.Content[i+1])
	}
}

// yamlGet returns the written value of a mapping key, or nil.
func yamlGet(n *yaml.Node, name string) (found *yaml.Node) {
	yamlPairs(n, func(key, value *yaml.Node) {
		if key.Value == name {
			found = value
		}
	})
	return found
}

// yamlItems is the entries of a sequence.
func yamlItems(n *yaml.Node) []*yaml.Node {
	if n = yamlDeref(n); n == nil || n.Kind != yaml.SequenceNode {
		return nil
	}
	return n.Content
}

// yamlMerges reports a merge key anywhere in the tree, through aliases.
func yamlMerges(n *yaml.Node) bool {
	seen := map[*yaml.Node]bool{}
	var walk func(*yaml.Node) bool
	walk = func(n *yaml.Node) bool {
		if n.Kind == yaml.AliasNode {
			n = n.Alias
		}
		if seen[n] {
			return false
		}
		seen[n] = true
		if n.Kind == yaml.MappingNode {
			for i := 0; i < len(n.Content); i += 2 {
				if n.Content[i].Value == "<<" {
					return true
				}
			}
		}
		return slices.ContainsFunc(n.Content, walk)
	}
	return walk(n)
}

// namedSymbolKey is the key of the file's symbol of one kind and name, or the name.
func namedSymbolKey(file FileResult, kind, name string) string {
	for _, s := range file.Result.Symbols {
		if s.Kind == kind && s.Name == name {
			return s.Key
		}
	}
	return name
}

// actionsNames is the state of one workflow or action file.
type actionsNames struct {
	read *actionsRead
	link func(nameUse, string) Link
	out  []Link
	// aliased counts the nodes read through aliases, over the whole file.
	aliased int
}

// maxAliasedNodes stops a file whose aliases multiply what its scopes read.
const maxAliasedNodes = 1 << 16

// actionsScope is what one job, or one composite action, may name. Keys are
// lowercased because expressions and needs read job and step ids without case.
type actionsScope struct {
	from          string
	needs, steps  map[string]string
	computedNeeds bool
	merged        bool
	// seen holds the nodes already read, as a plain value and as a condition.
	seen map[actionsVisit]bool
	cut  bool
}

type actionsVisit struct {
	node      *yaml.Node
	condition bool
}

func actionsNameLinks(file FileResult, doc *yaml.Node, link func(nameUse, string) Link, out []Link) []Link {
	a := &actionsNames{link: link, out: out, read: &actionsRead{src: file.Src, lines: []int{0}, index: lang.NewSourceIndex(file.Src)}}
	for i, c := range string(file.Src) {
		// The line breaks yaml.v3 counts.
		if c == '\n' || c == 0x85 || c == 0x2028 || c == 0x2029 || (c == '\r' && (i+1 == len(file.Src) || file.Src[i+1] != '\n')) {
			a.read.lines = append(a.read.lines, i+utf8.RuneLen(c))
		}
	}
	a.read.starts = a.read.collect(doc, nil)
	slices.Sort(a.read.starts)

	root := yamlDeref(doc)
	jobs := yamlGet(root, "jobs")
	declared := map[string]string{}
	yamlPairs(jobs, func(key, _ *yaml.Node) { declared[strings.ToLower(key.Value)] = key.Value })
	mergedJobs := yamlGet(jobs, "<<") != nil || yamlGet(root, "<<") != nil
	yamlPairs(jobs, func(key, job *yaml.Node) {
		if key.Value == "<<" {
			return
		}
		scope := actionsScope{
			from: namedSymbolKey(file, "GHAJob", key.Value), needs: map[string]string{},
			steps: actionsStepIDs(yamlGet(job, "steps")), merged: mergedJobs || yamlMerges(yamlDeref(job)),
		}
		a.needs(&scope, yamlGet(job, "needs"), declared)
		a.scan(&scope, job, []string{"jobs", key.Value}, false)
	})
	if runs := yamlGet(root, "runs"); runs != nil {
		scope := actionsScope{steps: actionsStepIDs(yamlGet(runs, "steps")), merged: yamlMerges(root)}
		a.scan(&scope, root, nil, false)
	}
	return a.out
}

func actionsStepIDs(steps *yaml.Node) map[string]string {
	ids := map[string]string{}
	for _, step := range yamlItems(steps) {
		if id := yamlDeref(yamlGet(step, "id")); id != nil && id.Kind == yaml.ScalarNode {
			ids[strings.ToLower(id.Value)] = id.Value
		}
	}
	return ids
}

// needs joins the needs of one job and records them in the scope.
func (a *actionsNames) needs(scope *actionsScope, needs *yaml.Node, declared map[string]string) {
	entries := yamlItems(needs)
	if value := yamlDeref(needs); value != nil && value.Kind == yaml.ScalarNode && value.Tag != "!!null" {
		entries = []*yaml.Node{needs}
	}
	for _, entry := range entries {
		value := yamlDeref(entry)
		u := nameUse{edge: "needs", from: scope.from, name: value.Value, line: entry.Line}
		name := ""
		switch {
		case value.Kind != yaml.ScalarNode || strings.Contains(value.Value, "${{"):
			u.reason, scope.computedNeeds = "computed-name", true
		default:
			name = declared[strings.ToLower(value.Value)]
			scope.needs[strings.ToLower(value.Value)] = name
			if name == "" && scope.merged {
				u.reason = "merged-configuration"
			}
		}
		a.out = append(a.out, a.link(u, name))
	}
}

// scan reads the expressions of every value below n. It follows aliases, so
// that each scope reads what it names, and reads each node once per scope.
func (a *actionsNames) scan(scope *actionsScope, n *yaml.Node, keys []string, aliased bool) {
	if n.Kind == yaml.AliasNode {
		n, aliased = n.Alias, true
	}
	visit := actionsVisit{n, actionsCondition(keys)}
	if scope.cut || scope.seen[visit] {
		return
	}
	if scope.seen == nil {
		scope.seen = map[actionsVisit]bool{}
	}
	scope.seen[visit] = true
	if aliased {
		if a.aliased++; a.aliased > maxAliasedNodes {
			scope.cut = true
			a.out = append(a.out, a.link(nameUse{edge: "needs_context", from: scope.from, line: n.Line, reason: "too-many-definitions"}, ""))
			return
		}
	}
	switch n.Kind {
	case yaml.SequenceNode:
		for _, child := range n.Content {
			a.scan(scope, child, append(keys, "-"), aliased)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			a.scan(scope, n.Content[i+1], append(keys, n.Content[i].Value), aliased)
		}
	case yaml.ScalarNode:
		a.context(scope, n, keys, "needs", "needs_context", scope.needs)
		a.context(scope, n, keys, "steps", "step_context", scope.steps)
	}
}

// context joins the names one scalar reads from a context. The occurrence
// scanner finds each read of the context itself, and the name follows it.
func (a *actionsNames) context(scope *actionsScope, n *yaml.Node, keys []string, root, edge string, declared map[string]string) {
	// A job of a reusable workflow has no jobs context to read here, and an
	// action has no needs.
	if root == "needs" && scope.needs == nil {
		return
	}
	a.read.name, a.read.spell, a.read.out = []string{root}, root, &OccurrenceResult{}
	a.read.scalar(n, keys)
	for _, unknown := range a.read.out.Unknown {
		if unknown.Reason == reasonUnplaced {
			a.out = append(a.out, a.link(nameUse{edge: edge, from: scope.from, line: int(unknown.Range.Line), reason: "parse-error"}, ""))
		}
	}
	for _, at := range a.read.out.Ranges {
		// The scanner also answers the jobs context for needs.
		if !strings.EqualFold(string(a.read.src[at.StartByte:at.EndByte]), root) {
			continue
		}
		name, computed := contextMember(a.read.src[at.EndByte:])
		u := nameUse{edge: edge, from: scope.from, name: name, line: int(at.Line)}
		found := declared[strings.ToLower(name)]
		switch {
		case computed:
			u.reason = "computed-name"
		case name == "":
			continue
		case found != "":
		case scope.merged:
			u.reason = "merged-configuration"
		case root == "needs" && scope.computedNeeds:
			u.reason = "computed-name"
		}
		a.out = append(a.out, a.link(u, found))
	}
}

// contextMember reads the member written after a context: .name or ['name'].
// An index that is not a string is computed. Anything else names no member.
func contextMember(src []byte) (name string, computed bool) {
	space := func(b []byte) []byte { return bytes.TrimLeft(b, " \t\r\n") }
	word := func(b []byte) string {
		i := 0
		for i < len(b) && actionsWord(b[i]) {
			i++
		}
		return string(b[:i])
	}
	src = space(src)
	switch {
	case len(src) == 0:
	case src[0] == '.':
		return word(space(src[1:])), false
	case src[0] == '[':
		// A single quoted YAML scalar writes each quote twice.
		rest := space(src[1:])
		inner := bytes.TrimLeft(rest, "'")
		if len(inner) == len(rest) {
			return "", true
		}
		name = word(inner)
		if after := inner[len(name):]; !bytes.HasPrefix(after, []byte("'")) || !bytes.HasPrefix(space(bytes.TrimLeft(after, "'")), []byte("]")) {
			return "", true
		}
		return name, false
	}
	return "", false
}

// composeKinds maps a service field to the top-level section that declares
// what it names.
var composeKinds = []struct{ field, section, edge string }{
	{"networks", "networks", "uses_network"},
	{"secrets", "secrets", "uses_secret"},
	{"configs", "configs", "uses_config"},
}

func composeNameLinks(file FileResult, byPath map[string][]FileResult, docs []*yaml.Node, link func(nameUse, string) Link, out []Link) []Link {
	declared := map[string]map[string]bool{"services": {}, "volumes": {}, "networks": {"default": true}, "secrets": {}, "configs": {}}
	merged := len(docs) > 1 || composeOverrideFile(file.Path) || composeSibling(file, byPath)
	for _, doc := range docs {
		for section, names := range declared {
			yamlPairs(yamlGet(doc, section), func(key, _ *yaml.Node) { names[key.Value] = true })
		}
		merged = merged || yamlMerges(doc) || yamlGet(doc, "include") != nil
		yamlPairs(yamlGet(doc, "services"), func(_, service *yaml.Node) {
			merged = merged || yamlGet(service, "extends") != nil
		})
	}
	for _, doc := range docs {
		yamlPairs(yamlGet(doc, "services"), func(key, service *yaml.Node) {
			from := namedSymbolKey(file, "ComposeService", key.Value)
			use := func(section, edge string, at *yaml.Node, reason string) {
				value := yamlDeref(at)
				u := nameUse{edge: edge, from: from, line: at.Line, reason: reason}
				found := ""
				switch {
				case value == nil || value.Kind != yaml.ScalarNode || strings.Contains(value.Value, "$"):
					u.reason = "computed-name"
				case declared[section][value.Value]:
					u.name, found, u.reason = value.Value, value.Value, ""
				default:
					u.name = value.Value
					if merged {
						u.reason = "merged-configuration"
					}
				}
				out = append(out, link(u, found))
			}
			depends := yamlGet(service, "depends_on")
			for _, item := range yamlItems(depends) {
				use("services", "depends_on", item, "")
			}
			yamlPairs(depends, func(name, spec *yaml.Node) {
				if name.Value == "<<" {
					return
				}
				reason := ""
				if required := yamlDeref(yamlGet(spec, "required")); required != nil && required.Value != "true" {
					reason = reasonOptional
				}
				use("services", "depends_on", name, reason)
			})
			for _, item := range yamlItems(yamlGet(service, "volumes")) {
				if source := composeVolumeName(item); source != nil {
					use("volumes", "uses_volume", source, "")
				}
			}
			for _, kind := range composeKinds {
				written := yamlGet(service, kind.field)
				items := yamlItems(written)
				if kind.field == "secrets" {
					items = append(slices.Clone(items), yamlItems(yamlGet(yamlGet(service, "build"), "secrets"))...)
				}
				for _, item := range items {
					if value := yamlDeref(item); value.Kind == yaml.MappingNode {
						item = yamlGet(value, "source")
					}
					if item != nil {
						use(kind.section, kind.edge, item, "")
					}
				}
				yamlPairs(written, func(name, _ *yaml.Node) {
					if name.Value != "<<" {
						use(kind.section, kind.edge, name, "")
					}
				})
			}
		})
	}
	return out
}

// composeVolumeName is the node that names the volume of one service volume
// entry, or nil where the entry is a bind, an anonymous volume or another type.
func composeVolumeName(item *yaml.Node) *yaml.Node {
	value := yamlDeref(item)
	if value.Kind == yaml.MappingNode {
		if kind := yamlDeref(yamlGet(value, "type")); kind == nil || kind.Value != "volume" {
			return nil
		}
		return yamlGet(value, "source")
	}
	source, _, mounted := strings.Cut(value.Value, ":")
	// A source that starts as a path, or is a drive letter, is a bind. One
	// that is interpolated may be either, so it stays a computed name.
	switch {
	case !mounted || source == "" || strings.ContainsRune("./~\\", rune(source[0])):
		return nil
	case len(source) == 1 && strings.HasPrefix(value.Value[2:], "\\"):
		return nil
	}
	named := *value
	named.Value, named.Line = source, item.Line
	return &named
}

// composeSibling reports an override file beside a file, which Compose merges
// into it.
func composeSibling(file FileResult, byPath map[string][]FileResult) bool {
	dir := path.Dir(file.Path)
	for _, name := range []string{"compose.override.yml", "compose.override.yaml", "docker-compose.override.yml", "docker-compose.override.yaml"} {
		if len(byPath[path.Join(dir, name)]) > 0 {
			return true
		}
	}
	return false
}
