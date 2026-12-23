package extractor

import (
	"path"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// The facts of the config key check (LP2-59a). Each carries a name, never a
// value. A key name is written in the Value, so a credential-shaped name is not
// read as a credential by the fact's key.
const (
	k8sConfigKeyRef      = "k8s.configkey.ref."
	k8sConfigKeyDeclared = "k8s.configkey.declared."
	k8sConfigKeyOpaque   = "k8s.configkey.opaque"
	k8sConfigKeyPatched  = "k8s.configkey.directive"
)

// k8sConfigKeyName is the key name Kubernetes' own validation accepts.
var k8sConfigKeyName = regexp.MustCompile(`^[-._a-zA-Z0-9]{1,253}$`)

// readK8sConfigKeys writes the keys a ConfigMap or Secret declares and the
// keys a pod asks for.
func readK8sConfigKeys(out *DocResult, root *yaml.Node, kind, apiVersion, owner string, offset int) {
	r := &k8sEnvReader{out: out, owner: owner, offset: offset}
	if apiVersion == "v1" && (kind == "ConfigMap" || kind == "Secret") {
		r.declaredKeys(root)
		return
	}
	// Only the built-in workload kinds: a custom resource's pod-shaped
	// fields mean what its controller says.
	group, _, qualified := strings.Cut(apiVersion, "/")
	if qualified && group != "apps" && group != "batch" && group != "extensions" {
		return
	}
	var pod *yaml.Node
	switch kind {
	case "Deployment", "StatefulSet", "DaemonSet", "ReplicaSet", "ReplicationController", "Job":
		pod = k8sYGet(root, "spec", "template", "spec")
	case "Pod":
		pod = k8sYGet(root, "spec")
	case "CronJob":
		pod = k8sYGet(root, "spec", "jobTemplate", "spec", "template", "spec")
	case "PodTemplate":
		pod = k8sYGet(root, "template", "spec")
	}
	// A patch directive may remove a reference the base writes.
	if line := k8sPatchDirective(pod, 0); line > 0 {
		r.fact(k8sConfigKeyPatched, "true", line+offset)
	}
	for _, list := range k8sContainerLists {
		for _, container := range k8sYSeq(k8sYGet(pod, list)) {
			for _, env := range k8sYSeq(k8sYGet(container, "env")) {
				for _, source := range []struct{ field, kind string }{{"configMapKeyRef", "ConfigMap"}, {"secretKeyRef", "Secret"}} {
					if ref := k8sYGet(env, "valueFrom", source.field); ref != nil {
						r.keyRef(source.kind, k8sYGet(ref, "name"), k8sYGet(ref, "key"), k8sYGet(ref, "optional"))
					}
				}
			}
		}
	}
	for _, volume := range k8sYSeq(k8sYGet(pod, "volumes")) {
		r.volumeKeys("ConfigMap", k8sYGet(volume, "configMap"), "name")
		r.volumeKeys("Secret", k8sYGet(volume, "secret"), "secretName")
		for _, source := range k8sYSeq(k8sYGet(volume, "projected", "sources")) {
			r.volumeKeys("ConfigMap", k8sYGet(source, "configMap"), "name")
			r.volumeKeys("Secret", k8sYGet(source, "secret"), "name")
		}
	}
}

// k8sPatchDirective is the line of the first `$patch` key in a pod, or 0.
func k8sPatchDirective(node *yaml.Node, depth int) int {
	if node == nil || depth > 16 {
		return 0
	}
	for i, child := range node.Content {
		if node.Kind == yaml.MappingNode && i%2 == 0 && child.Value == "$patch" {
			return child.Line
		}
		if line := k8sPatchDirective(child, depth+1); line > 0 {
			return line
		}
	}
	return 0
}

func (r *k8sEnvReader) volumeKeys(kind string, source *yaml.Node, nameField string) {
	items := k8sYSeq(k8sYGet(source, "items"))
	// A volume with no items asks for no key. Its object name is kept, since
	// a patch may use it to move the items of a base to another object.
	if name := k8sYGet(source, nameField); name != nil && len(items) == 0 {
		id := k8sConfigKeyRef + strconv.Itoa(name.Line+r.offset) + "-" + strconv.Itoa(name.Column)
		r.fact(id+".kind", kind, name.Line+r.offset)
		r.fact(id+".mount", "true", name.Line+r.offset)
		if value := k8sYScalar(name); k8sEnvObjectName.MatchString(value) {
			r.fact(id+".name", value, name.Line+r.offset)
		}
	}
	for _, item := range items {
		r.keyRef(kind, k8sYGet(source, nameField), k8sYGet(item, "key"), k8sYGet(source, "optional"))
	}
}

// keyRef writes one reference, at the line of the object's name. A name or a
// key that is not literal is left out, which the check reads as unknown.
func (r *k8sEnvReader) keyRef(kind string, nameNode, keyNode, optional *yaml.Node) {
	// A patch may write the key alone or the name alone.
	at, named := keyNode, nameNode
	if at == nil {
		at = nameNode
	}
	if named == nil {
		named = keyNode
	}
	if at == nil {
		return
	}
	if r.entries++; r.entries > maxK8sEnvEntries {
		return
	}
	id := k8sConfigKeyRef + strconv.Itoa(at.Line+r.offset) + "-" + strconv.Itoa(at.Column)
	line := named.Line + r.offset
	r.fact(id+".kind", kind, line)
	if name := k8sYScalar(nameNode); k8sEnvObjectName.MatchString(name) {
		r.fact(id+".name", name, line)
	}
	if key := k8sYScalar(keyNode); k8sConfigKeyName.MatchString(key) {
		r.fact(id+".key", key, line)
	}
	if value := yamlResolve(optional); value != nil && value.Tag != "!!null" {
		// Anything but a literal false may let the container start.
		if !strings.EqualFold(value.Value, "false") {
			r.fact(id+".optional", "true", line)
		}
	}
}

func (r *k8sEnvReader) declaredKeys(root *yaml.Node) {
	// The token controller writes token, ca.crt and namespace into this type,
	// so the written keys are not all of them.
	if name, value := k8sYEntry(root, "type"); k8sYScalar(value) == "kubernetes.io/service-account-token" {
		r.fact(k8sConfigKeyOpaque, "controller-written", name.Line+r.offset)
	}
	for _, field := range []string{"data", "binaryData", "stringData"} {
		name, value := k8sYEntry(root, field)
		data := yamlResolve(value)
		if name == nil || data != nil && data.Tag == "!!null" {
			continue
		}
		if data == nil || data.Kind != yaml.MappingNode {
			r.fact(k8sConfigKeyOpaque, "unreadable", name.Line+r.offset)
			continue
		}
		for i := 0; i+1 < len(data.Content); i += 2 {
			key := yamlKeyNode(data.Content[i])
			if key == nil || key.Tag == "!!merge" || !k8sConfigKeyName.MatchString(key.Value) {
				r.fact(k8sConfigKeyOpaque, "unreadable", data.Content[i].Line+r.offset)
				continue
			}
			r.fact(k8sConfigKeyDeclared+strconv.Itoa(key.Line+r.offset)+"-"+strconv.Itoa(key.Column), key.Value, key.Line+r.offset)
		}
	}
}

// configKeys writes each generator's object and key names. The check reads
// patches and replacements from the other declaration facts.
func (m kustomizeDeclarations) configKeys(root *docNode) {
	for _, generator := range []struct{ field, kind string }{{"configMapGenerator", "configmap"}, {"secretGenerator", "secret"}} {
		m.list(root, generator.field, func(key string, node *docNode) {
			_, index, _ := strings.Cut(key, ".")
			m.generatorKeys("keys."+generator.kind+"."+index, node)
		})
	}
}

// generatorKeys writes a generator's names. A literal's value is never read
// past its `=`.
func (m kustomizeDeclarations) generatorKeys(prefix string, node *docNode) {
	opaque := func(reason string) { m.fact(prefix+".opaque", reason, node.line) }
	if node.kind != docMap {
		opaque("unreadable")
		return
	}
	for _, field := range []string{"name", "namespace"} {
		if value := node.get(field); value != nil && value.kind == docScalar && k8sEnvObjectName.MatchString(value.scalar) {
			m.fact(prefix+"."+field, value.scalar, value.line)
		} else if value != nil {
			opaque("unreadable")
		}
	}
	if value := node.get("type"); value != nil && value.scalar == "kubernetes.io/service-account-token" {
		opaque("controller-written")
	}
	if value := node.get("behavior"); value != nil && value.scalar != "create" && value.scalar != "replace" && value.scalar != "" {
		opaque("behavior")
	}
	for _, field := range []string{"env", "envs"} {
		if node.get(field) != nil {
			opaque("envs")
		}
	}
	declared := 0
	for _, field := range []string{"literals", "files"} {
		list := node.get(field)
		if list == nil || list.kind == docNull {
			continue
		}
		if list.kind != docSeq {
			opaque("unreadable")
			continue
		}
		for _, item := range list.items {
			if item == nil || item.kind != docScalar {
				opaque("unreadable")
				continue
			}
			name, _, assigned := strings.Cut(item.scalar, "=")
			if field == "files" && !assigned {
				name = path.Base(name)
			}
			if !k8sConfigKeyName.MatchString(name) || field == "literals" && !assigned {
				opaque("unreadable")
				continue
			}
			m.fact(prefix+".declared."+strconv.Itoa(declared), name, item.line)
			declared++
		}
	}
}
