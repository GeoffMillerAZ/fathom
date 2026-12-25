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
	// listed marks a List item, which the declaration paths never read.
	listed bool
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

	r.ports(root, kind)

	podPath := []string{"spec", "template", "spec"}
	switch kind {
	case "Pod":
		podPath = []string{"spec"}
	case "PodTemplate":
		podPath = []string{"template", "spec"}
	case "CronJob":
		podPath = []string{"spec", "jobTemplate", "spec", "template", "spec"}
	}
	r.local(root, kind, k8sYGet(root, podPath...))
	for i, volume := range k8sYSeq(k8sYGet(k8sYGet(root, podPath...), "volumes")) {
		pvc := k8sYGet(volume, "persistentVolumeClaim")
		field := strings.Join(podPath, ".") + ".volumes." + strconv.Itoa(i) + ".persistentVolumeClaim"
		r.name("persistent-volume-claim", field, "PersistentVolumeClaim", "claimName", k8sYGet(pvc, "claimName"))
	}
}

// ports reads each use of a port by its name: the string targetPort of a
// Service and the port name of an Ingress backend. A number names no port.
func (r k8sSourceRefs) ports(root *yaml.Node, kind string) {
	switch kind {
	case "Service":
		// The API ignores the ports of an ExternalName Service.
		if k8sYScalar(k8sYGet(root, "spec", "type")) == "ExternalName" {
			return
		}
		for i, port := range k8sYSeq(k8sYGet(root, "spec", "ports")) {
			field := "spec.ports." + strconv.Itoa(i) + ".targetPort"
			r.port("target-port", field, "", k8sYGet(port, "targetPort"))
		}
	case "Ingress":
		count := 0
		backend := func(node *yaml.Node) {
			field := "backendPort." + strconv.Itoa(r.offset+root.Line) + "."
			for _, use := range []struct{ service, port *yaml.Node }{
				{k8sYGet(node, "service", "name"), k8sYGet(node, "service", "port", "name")},
				{k8sYGet(node, "serviceName"), k8sYGet(node, "servicePort")},
			} {
				if service := k8sYScalar(use.service); service != "" {
					r.port("backend-port", field+strconv.Itoa(count), service, use.port)
					count++
				}
			}
		}
		backend(k8sYGet(root, "spec", "defaultBackend"))
		backend(k8sYGet(root, "spec", "backend"))
		for _, rule := range k8sYSeq(k8sYGet(root, "spec", "rules")) {
			for _, path := range k8sYSeq(k8sYGet(rule, "http", "paths")) {
				backend(k8sYGet(path, "backend"))
			}
		}
	}
}

func (r k8sSourceRefs) port(edge, field, service string, node *yaml.Node) {
	if node = yamlResolve(node); node == nil || node.Kind != yaml.ScalarNode || node.Tag != "!!str" || node.Value == "" {
		return
	}
	if k8sHasExpression(node.Value) || k8sHasExpression(service) {
		r.unavailable(edge, field, "expression", node.Line)
		return
	}
	r.fact(field, edge, node.Line)
	r.fact(field+".target.port", node.Value, node.Line)
	if service != "" {
		r.fact(field+".target.name", service, node.Line)
	}
}

// k8sDoorPorts records the port names an object declares: those of a Service,
// or those of the containers and sidecars of a pod spec.
func k8sDoorPorts(spec *yaml.Node, service bool, add func(string, string, *yaml.Node)) {
	unread := func(node *yaml.Node) { add("portsUnavailable", "true", node) }
	list := func(node *yaml.Node) []*yaml.Node {
		if resolved := yamlResolve(node); node != nil && (resolved == nil || resolved.Kind != yaml.SequenceNode && resolved.Tag != "!!null") {
			unread(node)
		}
		return k8sYSeq(node)
	}
	ports := func(owner *yaml.Node) {
		for _, port := range list(k8sYGet(owner, "ports")) {
			node := k8sYGet(port, "name")
			switch name := k8sYScalar(node); {
			case k8sHasExpression(name):
				unread(node)
			case name != "":
				add("ports."+name, "true", node)
			}
		}
	}
	if service {
		ports(spec)
		return
	}
	for _, container := range list(k8sYGet(spec, "containers")) {
		ports(container)
	}
	for _, container := range list(k8sYGet(spec, "initContainers")) {
		if k8sYScalar(k8sYGet(container, "restartPolicy")) == "Always" {
			ports(container)
		}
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

// local reads the names of Secrets, ConfigMaps, ServiceAccounts and Services
// that the dialect's declaration paths do not: those paths read spec and
// spec.template.spec, env, envFrom, configMap and secret volumes and
// serviceAccountName only. TestKubernetesReferencesCoverTheAPITypes grades the
// two together.
func (r k8sSourceRefs) local(root *yaml.Node, kind string, pod *yaml.Node) {
	declared := !r.listed && kind != "CronJob" && kind != "PodTemplate"
	// The object's own line keeps two List items of one owner apart.
	prefix := "local." + strconv.Itoa(r.offset+root.Line) + "."
	count := 0
	add := func(edge, target string, node *yaml.Node) {
		field := prefix + strconv.Itoa(count)
		count++
		r.name(edge, field, target, "name", node)
	}
	config := func(node *yaml.Node) { add("config_map_ref", "ConfigMap", node) }
	secret := func(node *yaml.Node) { add("secret_ref", "Secret", node) }
	pulls := func(node *yaml.Node) {
		for _, entry := range k8sYSeq(k8sYGet(node, "imagePullSecrets")) {
			secret(k8sYGet(entry, "name"))
		}
	}

	for _, list := range []string{"containers", "initContainers", "ephemeralContainers"} {
		if declared && list != "ephemeralContainers" {
			continue
		}
		for _, container := range k8sYSeq(k8sYGet(pod, list)) {
			for _, entry := range k8sYSeq(k8sYGet(container, "envFrom")) {
				config(k8sYGet(entry, "configMapRef", "name"))
				secret(k8sYGet(entry, "secretRef", "name"))
			}
			for _, entry := range k8sYSeq(k8sYGet(container, "env")) {
				config(k8sYGet(entry, "valueFrom", "configMapKeyRef", "name"))
				secret(k8sYGet(entry, "valueFrom", "secretKeyRef", "name"))
			}
		}
	}
	for _, volume := range k8sYSeq(k8sYGet(pod, "volumes")) {
		if !declared {
			config(k8sYGet(volume, "configMap", "name"))
			secret(k8sYGet(volume, "secret", "secretName"))
		}
		secret(k8sYGet(volume, "azureFile", "secretName"))
		secret(k8sYGet(volume, "csi", "nodePublishSecretRef", "name"))
		for _, plugin := range []string{"cephfs", "cinder", "flexVolume", "iscsi", "rbd", "scaleIO", "storageos"} {
			secret(k8sYGet(volume, plugin, "secretRef", "name"))
		}
		for _, source := range k8sYSeq(k8sYGet(volume, "projected", "sources")) {
			config(k8sYGet(source, "configMap", "name"))
			secret(k8sYGet(source, "secret", "name"))
		}
	}
	pulls(pod)
	// The API server reads the deprecated serviceAccount when serviceAccountName is absent.
	account := k8sYGet(pod, "serviceAccountName")
	if account == nil || k8sYScalar(account) == "" && k8sYGet(pod, "serviceAccount") != nil {
		add("service_account", "ServiceAccount", k8sYGet(pod, "serviceAccount"))
	} else if !declared {
		add("service_account", "ServiceAccount", account)
	}

	switch kind {
	case "ServiceAccount":
		for _, entry := range k8sYSeq(k8sYGet(root, "secrets")) {
			secret(k8sYGet(entry, "name"))
		}
		pulls(root)
	case "Ingress":
		backend := func(node *yaml.Node) {
			add("ingress-backend", "Service", k8sYGet(node, "service", "name"))
			add("ingress-backend", "Service", k8sYGet(node, "serviceName"))
		}
		backend(k8sYGet(root, "spec", "defaultBackend"))
		backend(k8sYGet(root, "spec", "backend"))
		for _, rule := range k8sYSeq(k8sYGet(root, "spec", "rules")) {
			for _, path := range k8sYSeq(k8sYGet(rule, "http", "paths")) {
				backend(k8sYGet(path, "backend"))
			}
		}
		for _, entry := range k8sYSeq(k8sYGet(root, "spec", "tls")) {
			secret(k8sYGet(entry, "secretName"))
		}
	case "HTTPRoute", "GRPCRoute", "TCPRoute", "TLSRoute", "UDPRoute":
		one := func(node *yaml.Node) {
			r.routeBackend(prefix+strconv.Itoa(count), node)
			count++
		}
		mirrors := func(owner *yaml.Node) {
			for _, filter := range k8sYSeq(k8sYGet(owner, "filters")) {
				if mirror := k8sYGet(filter, "requestMirror", "backendRef"); mirror != nil {
					one(mirror)
				}
			}
		}
		for _, rule := range k8sYSeq(k8sYGet(root, "spec", "rules")) {
			mirrors(rule)
			for _, backend := range k8sYSeq(k8sYGet(rule, "backendRefs")) {
				one(backend)
				mirrors(backend)
			}
		}
	}
}

// routeBackend reads one Gateway API backend. It is a Service of the core
// group unless it names another kind or group.
func (r k8sSourceRefs) routeBackend(field string, node *yaml.Node) {
	group, kind := k8sYScalar(k8sYGet(node, "group")), k8sYScalar(k8sYGet(node, "kind"))
	if k8sHasExpression(group) || k8sHasExpression(kind) {
		r.unavailable("route-backend", field, "expression", node.Line)
		return
	}
	if (group != "" && group != "core") || (kind != "" && kind != "Service") {
		return
	}
	name := k8sYGet(node, "name")
	if name == nil {
		return
	}
	values := map[string]string{"name": k8sYScalar(name)}
	namespace := r.namespace
	if written := k8sYGet(node, "namespace"); written != nil {
		namespace = k8sYScalar(written)
		values["namespace"] = namespace
	}
	r.writeObject("route-backend", field, "Service", namespace, values["name"], values, name.Line)
}
