package iacfacts

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type kubeValueType uint8

const (
	kubeWithheld kubeValueType = iota
	kubeString
	kubeBool
	kubeInt
	kubeQuantity
	kubeIntOrString
	kubeEnum
	kubeImage
)

type kubeValueRule struct {
	kind   kubeValueType
	values string
}

type kubeValueKey struct{ scope, path string }

// kubernetesValues is the complete opt-in disclosure table. The Pod and
// container paths are relative to a typed PodSpec and container, respectively.
var kubernetesValues = map[kubeValueKey]kubeValueRule{
	{"resource", "apiVersion"}:                                        {kind: kubeString},
	{"resource", "kind"}:                                              {kind: kubeString},
	{"metadata", "name"}:                                              {kind: kubeString},
	{"metadata", "namespace"}:                                         {kind: kubeString},
	{"metadata", "generateName"}:                                      {kind: kubeString},
	{"metadata", "labels.*"}:                                          {kind: kubeString},
	{"scale", "replicas"}:                                             {kind: kubeInt},
	{"autoscaler", "minReplicas"}:                                     {kind: kubeInt},
	{"autoscaler", "maxReplicas"}:                                     {kind: kubeInt},
	{"disruption", "minAvailable"}:                                    {kind: kubeIntOrString},
	{"disruption", "maxUnavailable"}:                                  {kind: kubeIntOrString},
	{"selector", "matchLabels.*"}:                                     {kind: kubeString},
	{"selector", "matchExpressions[*].key"}:                           {kind: kubeString},
	{"selector", "matchExpressions[*].operator"}:                      {kubeEnum, "In NotIn Exists DoesNotExist"},
	{"selector", "matchExpressions[*].values[*]"}:                     {kind: kubeString},
	{"pod", "serviceAccountName"}:                                     {kind: kubeString},
	{"pod", "serviceAccount"}:                                         {kind: kubeString},
	{"pod", "automountServiceAccountToken"}:                           {kind: kubeBool},
	{"pod", "hostNetwork"}:                                            {kind: kubeBool},
	{"pod", "hostPID"}:                                                {kind: kubeBool},
	{"pod", "hostIPC"}:                                                {kind: kubeBool},
	{"pod", "hostUsers"}:                                              {kind: kubeBool},
	{"pod", "shareProcessNamespace"}:                                  {kind: kubeBool},
	{"pod", "nodeSelector.*"}:                                         {kind: kubeString},
	{"pod", "nodeName"}:                                               {kind: kubeString},
	{"pod", "restartPolicy"}:                                          {kubeEnum, "Always OnFailure Never"},
	{"pod", "securityContext.runAsUser"}:                              {kind: kubeInt},
	{"pod", "securityContext.runAsGroup"}:                             {kind: kubeInt},
	{"pod", "securityContext.fsGroup"}:                                {kind: kubeInt},
	{"pod", "securityContext.runAsNonRoot"}:                           {kind: kubeBool},
	{"pod", "imagePullSecrets[*].name"}:                               {kind: kubeString},
	{"pod", "volumes[*].name"}:                                        {kind: kubeString},
	{"pod", "volumes[*].hostPath.path"}:                               {kind: kubeString},
	{"pod", "volumes[*].hostPath.type"}:                               {kubeEnum, "DirectoryOrCreate Directory FileOrCreate File Socket CharDevice BlockDevice"},
	{"container", "name"}:                                             {kind: kubeString},
	{"container", "image"}:                                            {kind: kubeImage},
	{"container", "imagePullPolicy"}:                                  {kubeEnum, "Always Never IfNotPresent"},
	{"container", "securityContext.privileged"}:                       {kind: kubeBool},
	{"container", "securityContext.allowPrivilegeEscalation"}:         {kind: kubeBool},
	{"container", "securityContext.readOnlyRootFilesystem"}:           {kind: kubeBool},
	{"container", "securityContext.runAsNonRoot"}:                     {kind: kubeBool},
	{"container", "securityContext.runAsUser"}:                        {kind: kubeInt},
	{"container", "securityContext.runAsGroup"}:                       {kind: kubeInt},
	{"container", "ports[*].name"}:                                    {kind: kubeString},
	{"container", "ports[*].containerPort"}:                           {kind: kubeInt},
	{"container", "ports[*].hostPort"}:                                {kind: kubeInt},
	{"container", "ports[*].protocol"}:                                {kubeEnum, "TCP UDP SCTP"},
	{"container", "resources.requests.*"}:                             {kind: kubeQuantity},
	{"container", "resources.limits.*"}:                               {kind: kubeQuantity},
	{"container", "volumeMounts[*].name"}:                             {kind: kubeString},
	{"container", "volumeMounts[*].readOnly"}:                         {kind: kubeBool},
	{"service", "type"}:                                               {kubeEnum, "ClusterIP NodePort LoadBalancer ExternalName"},
	{"service", "selector.*"}:                                         {kind: kubeString},
	{"service", "ports[*].name"}:                                      {kind: kubeString},
	{"service", "ports[*].protocol"}:                                  {kubeEnum, "TCP UDP SCTP"},
	{"service", "ports[*].port"}:                                      {kind: kubeInt},
	{"service", "ports[*].nodePort"}:                                  {kind: kubeInt},
	{"service", "ports[*].targetPort"}:                                {kind: kubeIntOrString},
	{"role", "rules[*].apiGroups[*]"}:                                 {kind: kubeString},
	{"role", "rules[*].resources[*]"}:                                 {kind: kubeString},
	{"role", "rules[*].resourceNames[*]"}:                             {kind: kubeString},
	{"role", "rules[*].verbs[*]"}:                                     {kind: kubeString},
	{"ingress", "rules[*].host"}:                                      {kind: kubeString},
	{"ingress", "rules[*].http.paths[*].path"}:                        {kind: kubeString},
	{"ingress", "rules[*].http.paths[*].pathType"}:                    {kubeEnum, "Exact Prefix ImplementationSpecific"},
	{"ingress", "rules[*].http.paths[*].backend.service.name"}:        {kind: kubeString},
	{"ingress", "rules[*].http.paths[*].backend.service.port.name"}:   {kind: kubeString},
	{"ingress", "rules[*].http.paths[*].backend.service.port.number"}: {kind: kubeInt},
	{"ingress", "defaultBackend.service.name"}:                        {kind: kubeString},
	{"ingress", "defaultBackend.service.port.name"}:                   {kind: kubeString},
	{"ingress", "defaultBackend.service.port.number"}:                 {kind: kubeInt},
	{"ingress", "tls[*].hosts[*]"}:                                    {kind: kubeString},
	{"ingress", "tls[*].secretName"}:                                  {kind: kubeString},
}

var kubeQuantityPattern = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+|[numkMGTPE]|[KMGTPE]i)?$`)

func kubePolicyValue(rule kubeValueRule, n *node) (any, bool) {
	switch rule.kind {
	case kubeString:
		if n.isStr() {
			return n.value, true
		}
	case kubeBool:
		if n.typ == "bool" {
			return n.scalarValue(), true
		}
	case kubeInt, kubeIntOrString:
		switch {
		case n.typ == "int":
			return n.scalarValue(), true
		case rule.kind == kubeIntOrString && n.isStr():
			return n.value, true
		}
	case kubeQuantity:
		if kubeQuantityPattern.MatchString(n.value) {
			return n.scalarValue(), true
		}
	case kubeEnum:
		if n.isStr() && slices.Contains(strings.Fields(rule.values), n.value) {
			return n.value, true
		}
	}
	return nil, false
}

func kubePodSpec(resourceType string) string {
	switch resourceType {
	case "v1/Pod":
		return "spec"
	case "v1/PodTemplate":
		return "template.spec"
	case "v1/ReplicationController", "apps/v1/Deployment", "apps/v1/DaemonSet", "apps/v1/StatefulSet",
		"apps/v1/ReplicaSet", "apps/v1beta1/Deployment", "apps/v1beta1/StatefulSet", "apps/v1beta2/Deployment",
		"apps/v1beta2/StatefulSet", "apps/v1beta2/DaemonSet", "apps/v1beta2/ReplicaSet",
		"extensions/v1beta1/Deployment", "extensions/v1beta1/DaemonSet", "extensions/v1beta1/ReplicaSet",
		"batch/v1/Job":
		return "spec.template.spec"
	case "batch/v1/CronJob", "batch/v1beta1/CronJob":
		return "spec.jobTemplate.spec.template.spec"
	}
	return ""
}

func kubeSelectorPath(resourceType string) string {
	switch resourceType {
	case "apps/v1/Deployment", "apps/v1/DaemonSet", "apps/v1/StatefulSet", "apps/v1/ReplicaSet",
		"apps/v1beta1/Deployment", "apps/v1beta1/StatefulSet", "apps/v1beta2/Deployment",
		"apps/v1beta2/StatefulSet", "apps/v1beta2/DaemonSet", "apps/v1beta2/ReplicaSet",
		"extensions/v1beta1/Deployment", "extensions/v1beta1/DaemonSet", "extensions/v1beta1/ReplicaSet",
		"batch/v1/Job":
		return "spec.selector"
	case "batch/v1/CronJob", "batch/v1beta1/CronJob":
		return "spec.jobTemplate.spec.selector"
	}
	return ""
}

func kubeContainerPath(path string) (string, bool) {
	for _, collection := range []string{"containers[*].", "initContainers[*].", "ephemeralContainers[*]."} {
		if suffix, ok := strings.CutPrefix(path, collection); ok {
			return suffix, true
		}
	}
	return "", false
}

// kubeMapEntry recognizes one encoded key, excluding nested foreign syntax.
func kubeMapEntry(path, prefix string) bool {
	suffix, ok := strings.CutPrefix(path, prefix)
	if !ok || suffix == "" {
		return false
	}
	if suffix[0] == '.' {
		return yamlFieldName.MatchString(suffix[1:])
	}
	if suffix[0] == '[' && strings.HasSuffix(suffix, "]") {
		_, err := strconv.Unquote(suffix[1 : len(suffix)-1])
		return err == nil
	}
	return false
}

func kubeDisclosedType(resourceType, path string) kubeValueRule {
	switch path {
	case "apiVersion", "kind":
		return kubernetesValues[kubeValueKey{"resource", path}]
	}
	pod := kubePodSpec(resourceType)
	if meta, ok := strings.CutPrefix(path, "metadata."); ok {
		if kubeMapEntry(meta, "labels") {
			meta = "labels.*"
		}
		return kubernetesValues[kubeValueKey{"metadata", meta}]
	}
	if pod != "" {
		if metadata := strings.TrimSuffix(pod, "spec") + "metadata.labels"; metadata != "metadata.labels" && kubeMapEntry(path, metadata) {
			return kubernetesValues[kubeValueKey{"metadata", "labels.*"}]
		}
		if rel, ok := strings.CutPrefix(path, pod+"."); ok {
			if container, ok := kubeContainerPath(rel); ok {
				for _, resource := range []string{"resources.requests", "resources.limits"} {
					if kubeMapEntry(container, resource) {
						container = resource + ".*"
					}
				}
				return kubernetesValues[kubeValueKey{"container", container}]
			}
			if kubeMapEntry(rel, "nodeSelector") {
				rel = "nodeSelector.*"
			}
			return kubernetesValues[kubeValueKey{"pod", rel}]
		}
		if root := kubeSelectorPath(resourceType); root != "" && strings.HasPrefix(path, root+".") {
			selector := strings.TrimPrefix(path, root+".")
			if kubeMapEntry(selector, "matchLabels") {
				selector = "matchLabels.*"
			}
			return kubernetesValues[kubeValueKey{"selector", selector}]
		}
	}
	switch resourceType {
	case "apps/v1/Deployment", "apps/v1/ReplicaSet", "apps/v1/StatefulSet", "v1/ReplicationController":
		if path == "spec.replicas" {
			return kubernetesValues[kubeValueKey{"scale", "replicas"}]
		}
	case "v1/Service":
		if kubeMapEntry(path, "spec.selector") {
			return kubernetesValues[kubeValueKey{"service", "selector.*"}]
		}
		if rel, ok := strings.CutPrefix(path, "spec."); ok {
			return kubernetesValues[kubeValueKey{"service", rel}]
		}
	case "autoscaling/v1/HorizontalPodAutoscaler", "autoscaling/v2/HorizontalPodAutoscaler", "policy/v1/PodDisruptionBudget":
		return kubeScalingRule(resourceType, path)
	case "rbac.authorization.k8s.io/v1/Role", "rbac.authorization.k8s.io/v1/ClusterRole":
		return kubernetesValues[kubeValueKey{"role", path}]
	case "networking.k8s.io/v1/Ingress":
		if rel, ok := strings.CutPrefix(path, "spec."); ok {
			return kubernetesValues[kubeValueKey{"ingress", rel}]
		}
	}
	return kubeValueRule{}
}

func (r *kubeResourceReader) reference(resource *Resource, policyType string, raw *yaml.Node, path string, span Span) {
	pod := kubePodSpec(policyType)
	if pod == "" {
		return
	}
	relative, ok := strings.CutPrefix(path, pod+".")
	if !ok {
		return
	}
	container, isContainer := kubeContainerPath(relative)
	var kind, identity string
	switch {
	case isContainer && container == "env[*].valueFrom.secretKeyRef":
		kind, identity = "Secret", "name"
	case isContainer && container == "env[*].valueFrom.fieldRef":
		kind, identity = "PodField", "fieldPath"
	case isContainer && container == "env[*].valueFrom.resourceFieldRef":
		kind, identity = "ContainerResource", "resource"
	case isContainer && container == "env[*].valueFrom.configMapKeyRef":
		kind, identity = "ConfigMap", "name"
	case isContainer && container == "envFrom[*].secretRef":
		kind, identity = "Secret", "name"
	case isContainer && container == "envFrom[*].configMapRef":
		kind, identity = "ConfigMap", "name"
	case relative == "volumes[*].persistentVolumeClaim":
		kind, identity = "PersistentVolumeClaim", "claimName"
	case relative == "volumes[*].projected.sources[*].secret":
		kind, identity = "Secret", "name"
	case relative == "volumes[*].projected.sources[*].configMap":
		kind, identity = "ConfigMap", "name"
	case relative == "imagePullSecrets[*]":
		kind, identity = "Secret", "name"
	case relative == "volumes[*].secret":
		kind, identity = "Secret", "secretName"
	case relative == "volumes[*].configMap":
		kind, identity = "ConfigMap", "name"
	default:
		return
	}
	name := kubeScalar(raw, identity)
	if name == "" {
		// The authored identity (including an expression or unusable slot) is
		// still visible as an attribute, but there is no static reference.
		return
	}
	r.emit(r.file, &resource.Attrs, path, readRes{class: ClassReference, refs: []string{kind + "/" + name}}, span)

}
