package extractor

import (
	"fmt"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// k8sFact is one fact a workload's manifest writes (LB-F451): its key, the
// value as written and the key's line, relative to the document.
type k8sFact struct {
	key, value string
	line       int
}

// k8sPodPaths are the three places a pod spec lives (ADR-067 decision 12):
// a Pod's `spec`; the template of a Deployment, StatefulSet, DaemonSet,
// ReplicaSet, ReplicationController or Job; and a CronJob's job template.
var k8sPodPaths = [][]string{
	{"spec"},
	{"spec", "template", "spec"},
	{"spec", "jobTemplate", "spec", "template", "spec"},
}

// k8sReplicaKinds are the kinds whose `spec.replicas` sizes a pod template
// (apps/v1 Deployment, StatefulSet and ReplicaSet, core/v1
// ReplicationController).
var k8sReplicaKinds = map[string]bool{"Deployment": true, "StatefulSet": true, "ReplicaSet": true, "ReplicationController": true}

// k8sContainerLists are the pod spec's container lists, each a fact of its
// own: an init container is never merged into the container list.
var k8sContainerLists = []string{"initContainers", "containers"}

// k8sResourceNames are the compute resources a container requests and is
// limited to.
var k8sResourceNames = []string{"cpu", "memory", "ephemeral-storage"}

// k8sProbes are the three probes, k8sProbeHandlers the handler a probe names
// (the first present, in this order), k8sProbeTimings its numeric fields.
var (
	k8sProbes        = []string{"livenessProbe", "readinessProbe", "startupProbe"}
	k8sProbeHandlers = []string{"exec", "httpGet", "tcpSocket", "grpc"}
	k8sProbeTimings  = []string{"initialDelaySeconds", "periodSeconds", "timeoutSeconds", "successThreshold", "failureThreshold"}
)

// k8sContainerFacts (LB-F451, ADR-067 decision 12) reads the facts of one
// manifest document root: `replicas` for a kind that sizes a pod template;
// then, from the first of the three pod paths that holds a container list,
// each list as a fact of its own (`containers`, `initContainers`: the names
// in written order), and per named container `<list>.<name>.resources.
// {requests,limits}.{cpu,memory,ephemeral-storage}` and, per probe,
// `<list>.<name>.<probe>` (its handler: exec, httpGet, tcpSocket, grpc, or
// none) with its port, an httpGet path and its timings. A value is kept as
// written, and only when literal: a `$(VAR)`, `${VAR}` or `{{ }}` value is
// decided at deploy time and is no fact (TL-5's rule). It never reads env,
// envFrom, args, command or a probe's exec command or headers (ADR-069
// decision 2): their values are withheld.
func k8sContainerFacts(root *yaml.Node, kind string) []k8sFact {
	return scanK8sContainerFacts(root, kind, nil)
}

func scanK8sContainerFacts(root *yaml.Node, kind string, expression func(string, int)) []k8sFact {
	var out []k8sFact
	// scalar keeps val, a literal scalar, as fact k at its key's line.
	scalar := func(val, at *yaml.Node, k string) {
		if v := k8sYScalar(val); k8sLiteral(v) {
			out = append(out, k8sFact{key: k, value: v, line: at.Line})
		} else if v != "" && expression != nil {
			expression(k, at.Line)
		}
	}
	if k8sReplicaKinds[kind] {
		if spec := k8sYGet(root, "spec"); spec != nil {
			if k, v := k8sYEntry(spec, "replicas"); v != nil {
				scalar(v, k, "replicas")
			}
		}
	}
	pod := k8sPodSpec(root)
	for _, list := range k8sContainerLists {
		key, seq := k8sYEntry(pod, list)
		cs := k8sYSeq(seq)
		if len(cs) == 0 {
			continue
		}
		names := make([]string, 0, len(cs))
		for _, c := range cs {
			names = append(names, k8sYScalar(k8sYGet(c, "name")))
		}
		out = append(out, k8sFact{key: list, value: strings.Join(names, ","), line: key.Line})
		for i, c := range cs {
			if names[i] == "" {
				continue // an unnamed container has no stable key
			}
			prefix := list + "." + names[i] + "."
			if expression != nil && !k8sNoteContainerName(names[i]) {
				prefix = list + "." + strconv.Itoa(i) + "."
				if k8sHasExpression(names[i]) {
					expression(prefix+"name", key.Line)
				}
			}
			for _, bound := range []string{"requests", "limits"} {
				m := k8sYGet(c, "resources", bound)
				for _, r := range k8sResourceNames {
					if k, v := k8sYEntry(m, r); v != nil {
						scalar(v, k, prefix+"resources."+bound+"."+r)
					}
				}
			}
			for _, probe := range k8sProbes {
				pk, p := k8sYEntry(c, probe)
				if p == nil || p.Kind != yaml.MappingNode {
					continue
				}
				handler, h := "none", (*yaml.Node)(nil)
				for _, name := range k8sProbeHandlers {
					if n := k8sYGet(p, name); n != nil && n.Kind == yaml.MappingNode {
						handler, h = name, n
						break
					}
				}
				out = append(out, k8sFact{key: prefix + probe, value: handler, line: pk.Line})
				if handler != "exec" && h != nil {
					if handler == "httpGet" {
						if k, v := k8sYEntry(h, "path"); v != nil {
							scalar(v, k, prefix+probe+".path")
						}
					}
					if k, v := k8sYEntry(h, "port"); v != nil {
						scalar(v, k, prefix+probe+".port")
					}
				}
				for _, t := range k8sProbeTimings {
					if k, v := k8sYEntry(p, t); v != nil {
						scalar(v, k, prefix+probe+"."+t)
					}
				}
			}
		}
	}
	return out
}

// A note key may use a written container name only when it has a valid
// DNS-label shape. A malformed value cannot enter a diagnostic as a key.
func k8sNoteContainerName(name string) bool {
	if name == "" || len(name) > 63 || name[0] == '-' || name[len(name)-1] == '-' {
		return false
	}
	for _, ch := range name {
		if (ch < 'a' || ch > 'z') && (ch < '0' || ch > '9') && ch != '-' {
			return false
		}
	}
	return true
}

// k8sPodSpec is the first of the three pod paths whose spec holds a
// container list, nil for none.
func k8sPodSpec(root *yaml.Node) *yaml.Node {
	for _, p := range k8sPodPaths {
		spec := k8sYGet(root, p...)
		for _, list := range k8sContainerLists {
			if len(k8sYSeq(k8sYGet(spec, list))) > 0 {
				return spec
			}
		}
	}
	return nil
}

// maxYAMLHops bounds the aliases and merges a lookup follows, so a document
// whose anchor contains itself (yaml.v3 parses one, and refuses it only when it
// decodes) cannot loop the node reader.
const maxYAMLHops = 32

// yamlResolve follows an alias to the node it names, as yaml.v3's decode does; n
// is returned as it is when it is no alias, and nil when the chain is too long.
func yamlResolve(n *yaml.Node) *yaml.Node {
	for hops := 0; n != nil && n.Kind == yaml.AliasNode; hops++ {
		if hops >= maxYAMLHops {
			return nil
		}
		n = n.Alias
	}
	return n
}

// yamlKeyNode is the node a mapping key stands for: an alias key is the scalar it
// names, never its anchor's name (`*spec : x` is the key the anchor holds, which
// `q: &spec other` made `other`), and nil when the chain is too long.
func yamlKeyNode(n *yaml.Node) *yaml.Node {
	return yamlResolve(n)
}

// yamlLookup is a mapping's key node and value node for key, reading the mapping
// as YAML does: an alias is the node it names, and a `<<` merge supplies the keys
// the mapping does not write itself (a merged sequence of mappings lets the
// earlier one win). Of a key the mapping writes more than once, the last value
// wins when last is set and the first otherwise. It is nil, nil for none.
//
// A mapping is read at most once per lookup, so a document whose anchor merges
// itself, or whose merges fan out and meet again, costs the size of the document,
// not a step for every path through it: a mapping read twice would find the key
// in the same place, or not at all, both times. The depth bound stays for the
// recursion.
func yamlLookup(n *yaml.Node, key string, last bool, depth int) (k, v *yaml.Node) {
	return yamlLookupSeen(n, key, last, depth, map[*yaml.Node]struct{}{})
}

func yamlLookupSeen(n *yaml.Node, key string, last bool, depth int, seen map[*yaml.Node]struct{}) (k, v *yaml.Node) {
	n = yamlResolve(n)
	if n == nil || n.Kind != yaml.MappingNode || depth > maxYAMLHops {
		return nil, nil
	}
	if _, dup := seen[n]; dup {
		return nil, nil
	}
	seen[n] = struct{}{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if kt := yamlKeyNode(n.Content[i]); kt == nil || kt.Value != key || kt.Tag == "!!merge" {
			continue
		}
		k, v = n.Content[i], n.Content[i+1]
		if !last {
			return k, v
		}
	}
	if k != nil {
		return k, v
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if kt := yamlKeyNode(n.Content[i]); kt == nil || kt.Tag != "!!merge" {
			continue
		}
		src := yamlResolve(n.Content[i+1])
		if src == nil {
			continue
		}
		from := []*yaml.Node{src}
		if src.Kind == yaml.SequenceNode {
			from = src.Content
		}
		for _, m := range from {
			if k, v = yamlLookupSeen(m, key, last, depth+1, seen); k != nil {
				return k, v
			}
		}
	}
	return nil, nil
}

// k8sYEntry is a mapping's key node and value node for key, nil for none.
// A key the mapping repeats takes its last value, as Kubernetes' own decode
// reads it (sigs.k8s.io/yaml, kubectl). An alias and a merge are followed, as the
// decode follows them (yamlLookup).
func k8sYEntry(n *yaml.Node, key string) (k, v *yaml.Node) {
	return yamlLookup(n, key, true, 0)
}

// k8sYGet walks keys through nested mappings, each key's last value
// winning (k8sYEntry), nil when a step is missing.
func k8sYGet(n *yaml.Node, keys ...string) *yaml.Node {
	for _, key := range keys {
		_, n = k8sYEntry(n, key)
		if n == nil {
			return nil
		}
	}
	return n
}

// maxDecodeMapKeys is the widest mapping yaml.v3 is asked to decode into a Go
// value. Its decode compares every pair of a mapping's keys (uniqueKeys), so a
// mapping of n keys costs n*n comparisons, and for each pair of equal keys it
// builds an error string: 4,000 repeats of one key held 2.2 GB, 150,000 distinct
// keys took 80 s, both inside a 2 MiB file. A real mapping a struct decode reads
// has a few dozen keys.
const maxDecodeMapKeys = 1_000

// errYAMLDecodeUnsafe is why a document was not decoded into a Go value: a
// mapping in it is wide or repeats a key, and the extractor reads the fields it
// needs from the nodes instead.
var errYAMLDecodeUnsafe = fmt.Errorf("a mapping repeats a key or has more than %d keys", maxDecodeMapKeys)

// yamlMapDecodeSafe reports whether yaml.v3 can decode the mapping n into a Go
// value in linear time and memory: it is no mapping, or it has at most
// maxDecodeMapKeys keys and repeats none. The check is a hash of the keys, not
// the pairwise comparison the decode does.
func yamlMapDecodeSafe(n *yaml.Node) bool {
	if n == nil || n.Kind != yaml.MappingNode {
		return true
	}
	if len(n.Content)/2 > maxDecodeMapKeys {
		return false
	}
	type key struct {
		kind  yaml.Kind
		value string
	}
	seen := make(map[key]struct{}, len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		kt := yamlKeyNode(n.Content[i])
		if kt == nil {
			return false
		}
		k := key{kt.Kind, kt.Value}
		if _, dup := seen[k]; dup {
			return false
		}
		seen[k] = struct{}{}
	}
	return true
}

// yamlDecodeSafe is yamlMapDecodeSafe for every mapping under n (an alias is
// followed where it is defined, not here).
func yamlDecodeSafe(n *yaml.Node) bool {
	if n == nil {
		return true
	}
	if !yamlMapDecodeSafe(n) {
		return false
	}
	for _, c := range n.Content {
		if !yamlDecodeSafe(c) {
			return false
		}
	}
	return true
}

// yamlAliasesDecodeSafe is yamlDecodeSafe for the mappings an alias in n names,
// wherever the alias sits in n: yaml.v3 decodes the mapping an alias names into
// whatever the alias stands for (a value, a merge, a list item), so a repeated key
// or a wide mapping in an anchor costs what it costs on its own, once per alias.
// A mapping nothing aliases is not checked, so a wide one the decode never reads
// (a chart's annotations) does not refuse the file.
func yamlAliasesDecodeSafe(n *yaml.Node) bool {
	seen := map[*yaml.Node]bool{}
	var walk func(*yaml.Node) bool
	walk = func(n *yaml.Node) bool {
		if n == nil {
			return true
		}
		if n.Kind == yaml.AliasNode {
			t := yamlResolve(n)
			if t == nil {
				return false
			}
			if !seen[t] {
				seen[t] = true
				if !yamlDecodeSafe(t) {
					return false
				}
			}
			return true
		}
		for _, c := range n.Content {
			if !walk(c) {
				return false
			}
		}
		return true
	}
	return walk(n)
}

// k8sDocFromNode reads the fields k8sDoc holds from a document's root
// mapping, each key's last value winning. Extract falls back to it when
// yaml.v3's struct decode refuses the document because a mapping repeats a
// key, which kubectl and Kubernetes' own decode accept (O1034); ok is false
// for a root that is no mapping.
func k8sDocFromNode(root *yaml.Node) (doc k8sDoc, ok bool) {
	if root == nil || root.Kind != yaml.MappingNode {
		return doc, false
	}
	doc.APIVersion = k8sYScalar(k8sYGet(root, "apiVersion"))
	doc.Kind = k8sYScalar(k8sYGet(root, "kind"))
	doc.Metadata.Name = k8sYScalar(k8sYGet(root, "metadata", "name"))
	doc.Metadata.Namespace = k8sYScalar(k8sYGet(root, "metadata", "namespace"))
	read := func(pod *yaml.Node) k8sPodContainers {
		var pc k8sPodContainers
		for _, list := range []struct {
			key string
			out *[]k8sContainer
		}{{"containers", &pc.Containers}, {"initContainers", &pc.InitContainers}} {
			for _, c := range k8sYSeq(k8sYGet(pod, list.key)) {
				*list.out = append(*list.out, k8sContainer{Name: k8sYScalar(k8sYGet(c, "name")), Image: k8sYScalar(k8sYGet(c, "image"))})
			}
		}
		return pc
	}
	spec := read(k8sYGet(root, "spec"))
	doc.Spec.Containers, doc.Spec.InitContainers = spec.Containers, spec.InitContainers
	doc.Spec.Template.Spec = read(k8sYGet(root, "spec", "template", "spec"))
	doc.Spec.JobTemplate.Spec.Template.Spec = read(k8sYGet(root, "spec", "jobTemplate", "spec", "template", "spec"))
	return doc, true
}
