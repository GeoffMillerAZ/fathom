package extractor

import (
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// maxComposeEnvEntries bounds one file's slots: aliased blocks multiply.
const maxComposeEnvEntries = 10_000

type composeEnvReader struct {
	out     *DocResult
	entries int
}

// readComposeEnvironment writes the environment slots of one service as facts:
// `compose.env.<index>.<NAME>.value_class`, `.cleartext` for a literal under a
// credential-shaped name, and per env_file entry
// `compose.envfile.<index>.value_class` and `.path` for a literal path. A slot
// reached through a merge key, an alias or extends is unknown. No value of a
// slot is written.
func (r *composeEnvReader) readComposeEnvironment(owner string, service *yaml.Node, aliased bool) {
	merge := composeField(service, "<<")
	extends := composeField(service, "extends")
	if extends != nil {
		composeUnknown(r.out, owner, "compose.env", "merged-configuration", extends.Line)
		composeUnknown(r.out, owner, "compose.envfile", "merged-configuration", extends.Line)
	}
	for _, field := range []string{"environment", "env_file"} {
		node := composeField(service, field)
		if node == nil {
			if merge != nil && composeMergedField(composeMergeKey(service), field) {
				edge := "compose.env"
				if field == "env_file" {
					edge = "compose.envfile"
				}
				composeUnknown(r.out, owner, edge, "merged-configuration", merge.Line)
			}
			continue
		}
		indirect := aliased || yamlIsAlias(composeRawField(service, field))
		if field == "environment" {
			r.environment(owner, node, indirect)
		} else {
			r.envFiles(owner, node, indirect)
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

func (r *composeEnvReader) environment(owner string, node *yaml.Node, indirect bool) {
	switch {
	case node.Kind == yaml.SequenceNode:
		for i, raw := range node.Content {
			key, line := "compose.env."+strconv.Itoa(i), raw.Line
			if indirect {
				line = node.Line
			}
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
			if indirect || yamlIsAlias(raw) {
				class, reason = "unknown", "merged-configuration"
			}
			r.slot(owner, key, name, class, reason, value != "", line)
		}
	case node.Kind == yaml.MappingNode:
		index := 0
		for i := 0; i+1 < len(node.Content); i += 2 {
			name, raw := node.Content[i], node.Content[i+1]
			if name.Value == "<<" {
				composeUnknown(r.out, owner, "compose.env", "merged-configuration", name.Line)
				continue
			}
			key, line := "compose.env."+strconv.Itoa(index), name.Line
			if indirect {
				line = node.Line
			}
			index++
			if !r.room(owner, "compose.env", line) {
				return
			}
			value := composeNode(raw, line)
			class, reason, filled := "unknown", "unsupported-source-shape", false
			switch {
			case indirect || yamlIsAlias(raw):
				reason = "merged-configuration"
			case value == nil || value.Kind != yaml.ScalarNode:
			case value.Tag == "!!null":
				class, reason = "inherited", ""
			default:
				class, reason = composeTemplateClass(value.Value)
				filled = value.Value != ""
			}
			r.slot(owner, key, name.Value, class, reason, filled, line)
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

func (r *composeEnvReader) envFiles(owner string, node *yaml.Node, indirect bool) {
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
		if indirect {
			line = node.Line
		}
		if !r.room(owner, "compose.envfile", line) {
			return
		}
		item, through := composeNode(raw, line), indirect || yamlIsAlias(raw)
		if item != nil && item.Kind == yaml.MappingNode {
			through = through || yamlIsAlias(composeRawField(item, "path")) ||
				composeRawField(item, "path") == nil && composeField(item, "<<") != nil
			item = composeField(item, "path")
		}
		class, reason := "unknown", "unsupported-source-shape"
		switch {
		case through:
			reason = "merged-configuration"
		case composeString(item):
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
