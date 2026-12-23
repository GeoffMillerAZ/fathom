package extractor

import (
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// maxK8sEnvEntries bounds one object's environment slots: aliased lists
// multiply, so a small file could otherwise write millions of facts.
const maxK8sEnvEntries = 10_000

var (
	// k8sEnvName is the variable name Kubernetes' own validation accepts.
	k8sEnvName = regexp.MustCompile(`^[-._a-zA-Z][-._a-zA-Z0-9]{0,255}$`)
	// k8sEnvObjectName is a ConfigMap or Secret name (a DNS subdomain).
	k8sEnvObjectName = regexp.MustCompile(`^[a-z0-9]([-.a-z0-9]{0,251}[a-z0-9])?$`)
	// k8sEnvExpression is a `$(NAME)` use, the only form Kubernetes expands.
	// `${X}` and `{{ x }}` reach the container as written.
	k8sEnvExpression = regexp.MustCompile(`\$\([-._a-zA-Z][-._a-zA-Z0-9]*\)`)
)

type k8sEnvReader struct {
	out     *DocResult
	owner   string
	offset  int
	entries int
}

// readK8sEnvironment writes the environment slots of each container as facts:
// `k8s.env.<list>.<container>.<index>.<NAME>.value_class`, `.cleartext` for a
// literal under a credential-shaped name, and per envFrom entry
// `k8s.envfrom.<list>.<container>.<index>.value_class` and `.object`. A
// container with no DNS-label name is `_<index>`. No value is written.
func readK8sEnvironment(out *DocResult, root *yaml.Node, kind, owner string, offset int) {
	pod := k8sPodSpec(root)
	if kind == "PodTemplate" {
		pod = k8sYGet(root, "template", "spec")
	}
	r := &k8sEnvReader{out: out, owner: owner, offset: offset}
	r.unreadLists(root, kind)
	for _, list := range k8sContainerLists {
		for i, container := range k8sYSeq(k8sYGet(pod, list)) {
			name := k8sYScalar(k8sYGet(container, "name"))
			if !k8sNoteContainerName(name) {
				name = "_" + strconv.Itoa(i)
			}
			suffix := list + "." + name
			r.each(container, "env", "k8s.env."+suffix, r.env)
			r.each(container, "envFrom", "k8s.envfrom."+suffix, r.envFrom)
		}
	}
}

// unreadLists discloses a container list of another shape. k8sPodSpec passes
// over it, so its slots would otherwise read as none.
func (r *k8sEnvReader) unreadLists(root *yaml.Node, kind string) {
	paths := k8sPodPaths
	if kind == "PodTemplate" {
		paths = [][]string{{"template", "spec"}}
	}
	for _, path := range paths {
		for _, list := range k8sContainerLists {
			key, value := k8sYEntry(k8sYGet(root, path...), list)
			if seq := yamlResolve(value); key != nil && (seq == nil || seq.Kind != yaml.SequenceNode && seq.Tag != "!!null") {
				r.unknown("k8s.env."+list, "unsupported-source-shape", key.Line+r.offset)
			}
		}
	}
}

// each reads the entries of one list field. A field or an entry of another
// shape hides slots, so it is disclosed as unsupported-source-shape.
func (r *k8sEnvReader) each(container *yaml.Node, field, prefix string, read func(*yaml.Node, string, int)) {
	key, value := k8sYEntry(container, field)
	seq := yamlResolve(value)
	if key == nil || seq != nil && seq.Tag == "!!null" {
		return
	}
	if seq == nil || seq.Kind != yaml.SequenceNode {
		r.unknown(prefix, "unsupported-source-shape", key.Line+r.offset)
		return
	}
	for i, item := range seq.Content {
		key, line := prefix+"."+strconv.Itoa(i), item.Line+r.offset
		if r.entries++; r.entries > maxK8sEnvEntries {
			if r.entries == maxK8sEnvEntries+1 {
				r.unknown(key, "unsupported-source-shape", line)
			}
			return
		}
		if entry := yamlResolve(item); entry != nil && entry.Kind == yaml.MappingNode {
			read(entry, key, line)
		} else {
			r.unknown(key, "unsupported-source-shape", line)
		}
	}
}

func (r *k8sEnvReader) env(entry *yaml.Node, key string, line int) {
	name := k8sYScalar(k8sYGet(entry, "name"))
	if !k8sEnvName.MatchString(name) {
		r.unknown(key, "name-withheld", line)
		return
	}
	key += "." + name
	class, reason, filled := k8sEnvClass(entry)
	r.fact(key+".value_class", class, line)
	if reason != "" {
		r.unknown(key, reason, line)
	}
	// CredentialKey reads the last dotted segment, and here the whole name counts.
	if class == "literal" && filled && CredentialKey(strings.ReplaceAll(name, ".", "_")) {
		r.fact(key+".cleartext", "true", line)
	}
}

// k8sEnvClass is the class of one env entry, the reason when it is unknown,
// and whether a written value is not empty.
func k8sEnvClass(entry *yaml.Node) (class, reason string, filled bool) {
	value := yamlResolve(k8sYGet(entry, "value"))
	from := yamlResolve(k8sYGet(entry, "valueFrom"))
	if value != nil && (value.Tag == "!!null" || value.Kind == yaml.ScalarNode && value.Value == "") {
		value = nil
	}
	if from != nil && from.Tag == "!!null" {
		from = nil
	}
	switch {
	case value != nil && from != nil:
		return "unknown", "value-and-value-from", false
	case value != nil:
		if value.Kind != yaml.ScalarNode {
			return "unknown", "unsupported-source-shape-value", false
		}
		if k8sEnvExpression.MatchString(strings.ReplaceAll(value.Value, "$$", "")) {
			return "expression", "", true
		}
		return "literal", "", true
	case from == nil:
		return "literal", "", false
	}
	var found []string
	for _, source := range []struct{ key, class string }{
		{"secretKeyRef", "secret-reference"}, {"configMapKeyRef", "config-reference"},
		{"fieldRef", "field-reference"}, {"resourceFieldRef", "field-reference"},
	} {
		if k8sYGet(from, source.key) != nil {
			found = append(found, source.class)
		}
	}
	if len(found) != 1 {
		return "unknown", "unsupported-value-source", false
	}
	return found[0], "", false
}

func (r *k8sEnvReader) envFrom(entry *yaml.Node, key string, line int) {
	secret, config := k8sYGet(entry, "secretRef"), k8sYGet(entry, "configMapRef")
	class, source := "secret-reference", secret
	if secret == nil {
		class, source = "config-reference", config
	}
	if (secret == nil) == (config == nil) {
		r.fact(key+".value_class", "unknown", line)
		r.unknown(key, "unsupported-value-source", line)
		return
	}
	r.fact(key+".value_class", class, line)
	if name := k8sYScalar(k8sYGet(source, "name")); k8sEnvObjectName.MatchString(name) {
		r.fact(key+".object", name, line)
	} else {
		r.unknown(key, "name-withheld", line)
	}
}

func (r *k8sEnvReader) fact(key, value string, line int) {
	r.out.Facts = append(r.out.Facts, DocFact{Entity: r.owner, Key: key, Value: value, Line: line})
}

func (r *k8sEnvReader) unknown(edge, reason string, line int) {
	k8sDoorUnknown(r.out, r.owner, edge, reason, line)
}
