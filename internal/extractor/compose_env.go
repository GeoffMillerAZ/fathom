package extractor

import (
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// maxComposeEnvEntries bounds one file's slots: aliased blocks multiply.
const maxComposeEnvEntries = 10_000

// Merges are bounded in nesting, and per file in the pairs they visit.
const maxComposeMergeDepth, maxComposeMergeWork = 64, 1 << 20

type composeEnvReader struct {
	out     *DocResult
	entries int
	work    int
	merged  map[*yaml.Node]composeMapping
}

// composePair is one entry of a mapping as written, at its own position.
type composePair struct{ key, value *yaml.Node }

// composeMapping is a mapping with its merge keys resolved. A reason says that
// a merge was not resolved, so pairs holds only what is certain, and line is
// where that merge is written.
type composeMapping struct {
	pairs  []composePair
	reason string
	line   int
}

func (m composeMapping) value(name string) *yaml.Node {
	for _, pair := range m.pairs {
		if pair.key.Value == name {
			return pair.value
		}
	}
	return nil
}

// composeKey is the key an alias names, at the position it is written. One that
// cannot be followed has no name.
func composeKey(key *yaml.Node) *yaml.Node {
	if named := composeNode(key, key.Line); named != nil {
		return named
	}
	return &yaml.Node{Kind: yaml.ScalarNode, Line: key.Line}
}

// resolve reads mapping as YAML merges it: a written key wins over a merged
// one, and in a merge list the earlier source wins. A quoted "<<" is an
// ordinary key.
func (r *composeEnvReader) resolve(mapping *yaml.Node, depth int) composeMapping {
	if done, ok := r.merged[mapping]; ok {
		if done.line < 0 {
			return composeMapping{reason: "merged-configuration"} // still being resolved: a cycle
		}
		return done
	}
	if depth >= maxComposeMergeDepth {
		return composeMapping{reason: "read-limit"}
	}
	if r.merged == nil {
		r.merged = make(map[*yaml.Node]composeMapping)
	}
	r.merged[mapping] = composeMapping{line: -1}
	var out composeMapping
	seen := make(map[string]bool)
	merges := 0
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if key := mapping.Content[i]; key.Tag != "!!merge" {
			seen[composeKey(key).Value] = true
		}
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		key, value := mapping.Content[i], mapping.Content[i+1]
		if key.Tag != "!!merge" {
			out.pairs = append(out.pairs, composePair{composeKey(key), value})
			continue
		}
		merges++
		sources := []*yaml.Node{value}
		if list := composeNode(value, 0); list != nil && list.Kind == yaml.SequenceNode {
			sources = list.Content
		}
		var pairs []composePair
		reason := ""
		for _, raw := range sources {
			source := composeNode(raw, 0)
			if source == nil || source.Kind != yaml.MappingNode {
				reason = "merged-configuration"
				break
			}
			if r.work >= maxComposeMergeWork {
				reason = "read-limit"
				break
			}
			inner := r.resolve(source, depth+1)
			if reason = inner.reason; reason != "" {
				break
			}
			r.work += len(inner.pairs) + 1
			for _, pair := range inner.pairs {
				if !seen[pair.key.Value] {
					seen[pair.key.Value] = true
					pairs = append(pairs, pair)
				}
			}
		}
		// Two merge keys are not YAML. A source that was not read may override
		// any later one, so nothing merged here is certain.
		if merges > 1 && reason == "" {
			reason = "merged-configuration"
		}
		if reason != "" {
			out.reason, out.line = reason, key.Line
			continue
		}
		out.pairs = append(out.pairs, pairs...)
	}
	r.merged[mapping] = out
	return out
}

// environments reads the environment slots of every service of the file, those
// a merge key brings in included.
func (r *composeEnvReader) environments(owner string, root *yaml.Node) {
	if root == nil || root.Kind != yaml.MappingNode {
		return
	}
	top := r.resolve(root, 0)
	r.unresolved(owner, top)
	if include := top.value("include"); include != nil {
		composeUnknown(r.out, owner, "compose.env", "merged-configuration", include.Line)
		composeUnknown(r.out, owner, "compose.envfile", "merged-configuration", include.Line)
	}
	services := composeNode(top.value("services"), 0)
	if services == nil || services.Kind != yaml.MappingNode {
		return
	}
	all := r.resolve(services, 0)
	// A service that an unresolved merge hides has no name to say it under.
	r.unresolved(owner, all)
	for _, pair := range all.pairs {
		if service := composeNode(pair.value, 0); service != nil && service.Kind == yaml.MappingNode {
			r.readComposeEnvironment(pair.key.Value, service)
		}
	}
}

func (r *composeEnvReader) unresolved(owner string, mapping composeMapping) {
	if mapping.reason != "" {
		composeUnknown(r.out, owner, "compose.env", mapping.reason, mapping.line)
		composeUnknown(r.out, owner, "compose.envfile", mapping.reason, mapping.line)
	}
}

// readComposeEnvironment writes the environment slots of one service as facts:
// `compose.env.<index>.<NAME>.value_class`, `.cleartext` for a literal under a
// credential-shaped name, and per env_file entry
// `compose.envfile.<index>.value_class` and `.path` for a literal path. Aliases
// and merge keys are resolved inside the file, and a slot keeps the line it is
// written on. What extends or an unresolved merge would give is unknown. No
// value of a slot is written.
func (r *composeEnvReader) readComposeEnvironment(owner string, service *yaml.Node) {
	resolved := r.resolve(service, 0)
	r.unresolved(owner, resolved)
	if extends := resolved.value("extends"); extends != nil {
		composeUnknown(r.out, owner, "compose.env", "merged-configuration", extends.Line)
		composeUnknown(r.out, owner, "compose.envfile", "merged-configuration", extends.Line)
	}
	for _, field := range []struct{ name, set string }{{"environment", "compose.env"}, {"env_file", "compose.envfile"}} {
		raw := resolved.value(field.name)
		switch node := composeNode(raw, 0); {
		case raw == nil:
		case node == nil:
			composeUnknown(r.out, owner, field.set, "unsupported-source-shape", raw.Line)
		case field.name == "environment":
			r.environment(owner, node)
		default:
			r.envFiles(owner, node)
		}
	}
}

// room counts one entry. Past the bound it says that this service's set is not
// all read. Each caller then stops, so a set says so once.
func (r *composeEnvReader) room(owner, set string, line int) bool {
	if r.entries == maxComposeEnvEntries {
		composeUnknown(r.out, owner, set, "read-limit", line)
		return false
	}
	r.entries++
	return true
}

func (r *composeEnvReader) environment(owner string, node *yaml.Node) {
	switch {
	case node.Kind == yaml.SequenceNode:
		for i, raw := range node.Content {
			key, line := "compose.env."+strconv.Itoa(i), raw.Line
			if !r.room(owner, "compose.env", line) {
				return
			}
			item := composeNode(raw, line)
			if item == nil || item.Kind != yaml.ScalarNode || item.Tag != "!!str" {
				composeUnknown(r.out, owner, key, "unsupported-source-shape", line)
				continue
			}
			name, value, written := strings.Cut(item.Value, "=")
			class, reason := "inherited", ""
			if written {
				class, reason = composeTemplateClass(value)
			}
			r.slot(owner, key, name, class, reason, value != "", line)
		}
	case node.Kind == yaml.MappingNode:
		resolved := r.resolve(node, 0)
		if resolved.reason != "" {
			composeUnknown(r.out, owner, "compose.env", resolved.reason, resolved.line)
		}
		for index, pair := range resolved.pairs {
			key, line := "compose.env."+strconv.Itoa(index), pair.key.Line
			if !r.room(owner, "compose.env", line) {
				return
			}
			value := composeNode(pair.value, line)
			class, reason, filled := "unknown", "unsupported-source-shape", false
			switch {
			case value == nil || value.Kind != yaml.ScalarNode:
			case value.Tag == "!!null":
				class, reason = "inherited", ""
			default:
				class, reason = composeTemplateClass(value.Value)
				filled = value.Value != ""
			}
			r.slot(owner, key, pair.key.Value, class, reason, filled, line)
		}
	case node.Tag != "!!null":
		composeUnknown(r.out, owner, "compose.env", "unsupported-source-shape", node.Line)
	}
}

func (r *composeEnvReader) slot(owner, key, name, class, reason string, filled bool, line int) {
	if !k8sEnvName.MatchString(name) {
		composeUnknown(r.out, owner, key, "name-withheld", line)
		return
	}
	key += "." + name
	composeFact(r.out, owner, key+".value_class", class, line)
	if reason != "" {
		composeUnknown(r.out, owner, key, reason, line)
	}
	// CredentialKey reads the last dotted segment, and here the whole name counts.
	if class == "literal" && filled && CredentialKey(strings.ReplaceAll(name, ".", "_")) {
		composeFact(r.out, owner, key+".cleartext", "true", line)
	}
}

func (r *composeEnvReader) envFiles(owner string, node *yaml.Node) {
	items := []*yaml.Node{node}
	switch {
	case node.Kind == yaml.SequenceNode:
		items = node.Content
	case node.Tag == "!!null":
		return
	case node.Kind != yaml.ScalarNode:
		composeUnknown(r.out, owner, "compose.envfile", "unsupported-source-shape", node.Line)
		return
	}
	for i, raw := range items {
		key, line := "compose.envfile."+strconv.Itoa(i), raw.Line
		if !r.room(owner, "compose.envfile", line) {
			return
		}
		item := composeNode(raw, line)
		missing := "unsupported-source-shape"
		if item != nil && item.Kind == yaml.MappingNode {
			resolved := r.resolve(item, 0)
			if item = composeNode(resolved.value("path"), 0); item == nil && resolved.reason != "" {
				missing = resolved.reason
			}
		}
		class, reason := "unknown", missing
		if composeString(item) {
			class, reason = composeTemplateClass(item.Value)
		}
		composeFact(r.out, owner, key+".value_class", class, line)
		switch {
		case class == "literal":
			composeFact(r.out, owner, key+".path", strings.ReplaceAll(item.Value, "$$", "$"), line)
			continue
		case reason == "":
			reason = "interpolation"
		}
		composeUnknown(r.out, owner, key+".path", reason, line)
	}
}

// composeTemplateClass classes a scalar by Compose interpolation: `$$` is an
// escape, and the value is defaulted when every variable it reads, those inside
// a default included, has a default.
func composeTemplateClass(value string) (class, reason string) {
	used, required, ok := composeTemplate(value, 0, nil)
	switch {
	case !ok:
		return "unknown", "invalid-interpolation"
	case required:
		return "expression", ""
	case used:
		return "defaulted", ""
	}
	return "literal", ""
}

// composeUnbracedLowercase is the state composeTemplate gives a `$name` it must not name.
const composeUnbracedLowercase = "unbraced-lowercase"

// composeTemplate reports whether value reads a variable, whether one of them
// has no default, and whether every `${` is well formed. A visit that is not
// nil is told each variable read and what happens where it is not set.
func composeTemplate(value string, depth int, visit func(name, state string)) (used, required, ok bool) {
	see := func(name, state string) {
		if visit != nil {
			visit(name, state)
		}
	}
	for i := 0; i+1 < len(value); i++ {
		if value[i] != '$' {
			continue
		}
		switch next := value[i+1]; {
		case next == '$':
			i++
		case composeNameByte(next) && (next < '0' || next > '9'):
			used, required = true, true
			n := i + 1
			for n < len(value) && composeNameByte(value[n]) {
				n++
			}
			if name := value[i+1 : n]; name == strings.ToUpper(name) {
				see(name, "empty")
			} else {
				see(name, composeUnbracedLowercase)
			}
		case next == '{':
			end, open := -1, 0
			for j := i + 1; j < len(value) && end < 0; j++ {
				switch value[j] {
				case '{':
					open++
				case '}':
					if open--; open == 0 {
						end = j
					}
				}
			}
			if end < 0 || depth >= 64 {
				return used, required, false
			}
			body := value[i+2 : end]
			n := 0
			for n < len(body) && composeNameByte(body[n]) {
				n++
			}
			if n == 0 || body[0] >= '0' && body[0] <= '9' {
				return used, required, false
			}
			used = true
			rest := strings.TrimPrefix(body[n:], ":")
			switch {
			case body[n:] == "":
				required = true
				see(body, "empty")
			case rest == "":
				return used, required, false
			case rest[0] == '-':
				see(body[:n], "defaulted")
				_, inner, valid := composeTemplate(rest[1:], depth+1, visit)
				if !valid {
					return used, required, false
				}
				required = required || inner
			case rest[0] == '?' || rest[0] == '+':
				required = true
				see(body[:n], map[byte]string{'?': "required", '+': "alternate"}[rest[0]])
				// The message or alternate may read variables of its own.
				if visit != nil {
					if _, _, valid := composeTemplate(rest[1:], depth+1, visit); !valid {
						visit("", "")
					}
				}
			default:
				return used, required, false
			}
			i = end
		}
	}
	return used, required, true
}

func composeNameByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c|0x20 >= 'a' && c|0x20 <= 'z'
}
