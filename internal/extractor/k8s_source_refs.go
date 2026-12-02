package extractor

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type k8sSourceRefs struct {
	out              *DocResult
	owner, namespace string
	offset           int
}

func (r k8sSourceRefs) read(root *yaml.Node, kind string) {
	switch kind {
	case "NetworkPolicy":
		r.selector(root, "network-policy-pod-selector", "spec", "podSelector")
		for _, rule := range []struct{ direction, peer string }{{"ingress", "from"}, {"egress", "to"}} {
			for ruleIndex, entry := range k8sYSeq(k8sYGet(root, "spec", rule.direction)) {
				for index, candidate := range k8sYSeq(k8sYGet(entry, rule.peer)) {
					path := []string{"spec", rule.direction, strconv.Itoa(ruleIndex), rule.peer, strconv.Itoa(index)}
					for _, field := range []struct{ key, target string }{{"podSelector", "pod"}, {"namespaceSelector", "namespace"}} {
						edge := "network-policy-" + rule.direction + "-" + field.target + "-selector"
						r.writeSelector(edge, strings.Join(path, ".")+"."+field.key, k8sYGet(candidate, field.key))
					}
				}
			}
		}
	case "PodDisruptionBudget":
		r.selector(root, "disruption-budget-selector", "spec", "selector")
	case "HorizontalPodAutoscaler":
		r.object("autoscaler-target", "spec.scaleTargetRef", k8sYGet(root, "spec", "scaleTargetRef"),
			[]string{"apiVersion", "kind", "name"}, r.namespace)
	case "StatefulSet":
		r.name("statefulset-service", "spec.serviceName", "Service", "name", k8sYGet(root, "spec", "serviceName"))
	case "RoleBinding", "ClusterRoleBinding":
		role := k8sYGet(root, "roleRef")
		namespace := ""
		if kind == "RoleBinding" && k8sYScalar(k8sYGet(role, "kind")) == "Role" {
			namespace = r.namespace
		}
		r.object("role-ref", "roleRef", role, []string{"apiGroup", "kind", "name"}, namespace)
		for i, subject := range k8sYSeq(k8sYGet(root, "subjects")) {
			name := strings.ToLower(k8sYScalar(k8sYGet(subject, "kind")))
			switch name {
			case "serviceaccount", "user", "group":
			default:
				name = "unknown"
			}
			r.object("subject-"+name, "subjects."+strconv.Itoa(i), subject,
				[]string{"apiGroup", "kind", "name", "namespace"}, k8sYScalar(k8sYGet(subject, "namespace")))
		}
	}

	podPath := []string{"spec", "template", "spec"}
	switch kind {
	case "Pod":
		podPath = []string{"spec"}
	case "CronJob":
		podPath = []string{"spec", "jobTemplate", "spec", "template", "spec"}
	}
	for i, volume := range k8sYSeq(k8sYGet(k8sYGet(root, podPath...), "volumes")) {
		pvc := k8sYGet(volume, "persistentVolumeClaim")
		field := strings.Join(podPath, ".") + ".volumes." + strconv.Itoa(i) + ".persistentVolumeClaim"
		r.name("persistent-volume-claim", field, "PersistentVolumeClaim", "claimName", k8sYGet(pvc, "claimName"))
	}
}

type k8sLabelSelector struct {
	MatchLabels      map[string]string   `yaml:"matchLabels" json:"matchLabels,omitempty"`
	MatchExpressions []k8sLabelCondition `yaml:"matchExpressions" json:"matchExpressions,omitempty"`
}

type k8sLabelCondition struct {
	Key      string   `yaml:"key" json:"key"`
	Operator string   `yaml:"operator" json:"operator"`
	Values   []string `yaml:"values" json:"values,omitempty"`
}

func (r k8sSourceRefs) selector(root *yaml.Node, edge string, path ...string) {
	r.writeSelector(edge, strings.Join(path, "."), k8sYGet(root, path...))
}

func (r k8sSourceRefs) writeSelector(edge, field string, node *yaml.Node) {
	if node == nil {
		return
	}
	var selector k8sLabelSelector
	if node.Kind != yaml.MappingNode || !yamlDecodeSafe(node) || node.Decode(&selector) != nil {
		r.unavailable(edge, field, "unreadable", node.Line)
		return
	}
	encoded, _ := json.Marshal(selector)
	if k8sHasExpression(string(encoded)) {
		r.unavailable(edge, field, "expression", node.Line)
		return
	}
	for label := range selector.MatchLabels {
		if CredentialKey(label) {
			r.unavailable(edge, field, "value-withheld", node.Line)
			return
		}
	}
	for _, expression := range selector.MatchExpressions {
		if CredentialKey(expression.Key) {
			r.unavailable(edge, field, "value-withheld", node.Line)
			return
		}
	}
	r.fact(field, edge, node.Line)
	for _, label := range slices.Sorted(maps.Keys(selector.MatchLabels)) {
		r.fact(field+".matchLabels."+label, selector.MatchLabels[label], node.Line)
	}
	for i, expression := range selector.MatchExpressions {
		base := field + ".matchExpressions." + strconv.Itoa(i)
		r.fact(base+".key", expression.Key, node.Line)
		r.fact(base+".operator", expression.Operator, node.Line)
		for v, value := range expression.Values {
			r.fact(base+".values."+strconv.Itoa(v), value, node.Line)
		}
	}
	r.reference(edge, string(encoded), "label-selector", node.Line)
}

func (r k8sSourceRefs) name(edge, field, kind, attr string, node *yaml.Node) {
	if node == nil {
		return
	}
	value := k8sYScalar(node)
	r.writeObject(edge, field, kind, r.namespace, value, map[string]string{attr: value}, node.Line)
}

func (r k8sSourceRefs) object(edge, field string, node *yaml.Node, fields []string, namespace string) {
	if node == nil {
		return
	}
	values := make(map[string]string, len(fields))
	for _, key := range fields {
		if value := k8sYGet(node, key); value != nil {
			values[key] = k8sYScalar(value)
		}
	}
	line := node.Line
	if name := k8sYGet(node, "name"); name != nil {
		line = name.Line
	}
	r.writeObject(edge, field, values["kind"], namespace, values["name"], values, line)
}

func (r k8sSourceRefs) writeObject(edge, field, kind, namespace, name string, values map[string]string, line int) {
	if kind == "" || name == "" {
		r.unavailable(edge, field, "unreadable", line)
		return
	}
	for _, s := range values {
		if k8sHasExpression(s) {
			r.unavailable(edge, field, "expression", line)
			return
		}
	}
	r.fact(field, edge, line)
	for _, attribute := range slices.Sorted(maps.Keys(values)) {
		r.fact(field+".target."+attribute, values[attribute], line)
	}
	target := kind + "/" + name
	if namespace != "" {
		target = kind + "/" + namespace + "/" + name
	}
	r.reference(edge, target, "entity-name", line)
}

func (r k8sSourceRefs) unavailable(edge, field, reason string, line int) {
	r.fact(field, edge, line)
	r.fact(field+".unavailable", reason, line)
	k8sDoorUnknown(r.out, r.owner, edge, reason, line+r.offset)
}

func (r k8sSourceRefs) fact(field, value string, line int) {
	r.out.Facts = append(r.out.Facts, DocFact{Entity: r.owner, Key: "k8s.reference." + field, Value: value, Line: line + r.offset})
}

func (r k8sSourceRefs) reference(edge, target, strategy string, line int) {
	r.out.CrossFile = append(r.out.CrossFile, DocCrossFileRef{
		From: r.owner, Edge: edge, Strategy: strategy, Raw: target, Target: target, Line: line + r.offset,
	})
}

func k8sDoorLabels(node *yaml.Node, add func(string, string, *yaml.Node)) {
	if node == nil {
		return
	}
	var labels map[string]string
	if node.Kind != yaml.MappingNode || !yamlDecodeSafe(node) || node.Decode(&labels) != nil {
		add("labelsUnavailable", "true", node)
		return
	}
	for _, key := range slices.Sorted(maps.Keys(labels)) {
		if CredentialKey(key) || k8sHasExpression(labels[key]) {
			add("labelsUnavailable", "true", node)
			return
		}
	}
	for _, key := range slices.Sorted(maps.Keys(labels)) {
		add("labels."+key, labels[key], k8sYGet(node, key))
	}
}
