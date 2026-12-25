package view

import (
	"cmp"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const (
	k8sObjectPrefix = "k8s.object."
	k8sRefPrefix    = "k8s.reference."
)

type k8sLinkObject struct {
	end        LinkEnd
	fields     map[string]string
	labels     map[string]string
	pod        bool
	unreadable bool
}

type k8sLinkCondition struct {
	key, operator string
	operands      []string
}

type k8sLinkSite struct {
	edge       string
	line       int
	reason     string
	target     map[string]string
	labels     map[string]string
	conditions map[string]k8sLinkCondition
}

type k8sSiteKey struct {
	entity, field string
}

func kubernetesLinks(file FileResult, byPath map[string][]FileResult, out []Link) []Link {
	sites := k8sLinkSites(file)
	owners := k8sLinkObjects(file)
	k8sListedSelectors(file, owners, sites)
	checks := configKeyChecks(file, byPath, sites)
	if len(sites) == 0 {
		return out
	}
	var objects []k8sLinkObject
	// A kubernetes file the reader could not fully read may hold the target.
	var dropped []k8sDropped
	// A manifest that was not opened may hold any object.
	var unopened bool
	for _, matches := range byPath {
		for _, candidate := range matches {
			dropped = append(dropped, k8sDroppedDocuments(candidate)...)
			unopened = unopened || k8sUnopened(candidate)
			if candidate.Result.Dialect == "kubernetes" {
				for _, object := range k8sLinkObjects(candidate) {
					objects = append(objects, object)
				}
			}
		}
	}
	slices.SortFunc(objects, func(a, b k8sLinkObject) int {
		return cmp.Or(cmp.Compare(a.end.Path, b.end.Path), cmp.Compare(a.end.Key, b.end.Key))
	})
	// The kustomizations are read once, and only where a reference needs them.
	var read *configKeyIndex
	kustomized := func() configKeyIndex {
		if read == nil {
			index := newConfigKeyIndex(byPath)
			read = &index
		}
		return *read
	}
	for id, site := range sites {
		if site.edge == "" {
			continue
		}
		row := Link{Family: "kubernetes", Edge: site.edge, From: LinkEnd{Path: file.Path, Key: id.entity},
			Strategy: "entity-name", Line: site.line, Status: "unknown", Checks: checks[id]}
		isSelector := site.edge == "selects" || strings.HasSuffix(site.edge, "-selector")
		if isSelector {
			row.Strategy = "label-selector"
		}
		if site.edge == "target-port" || site.edge == "backend-port" {
			missing := dropped
			if unopened {
				missing = []k8sDropped{{}}
			}
			if site.edge == "target-port" {
				out = append(out, k8sTargetPortLinks(row, owners[id.entity], site, sites, objects, missing)...)
			} else {
				out = append(out, k8sBackendPortLinks(row, owners[id.entity], site, objects, missing)...)
			}
			continue
		}
		var endpoints []LinkEnd
		// A reference with no namespace joins only what is applied with it.
		var together func(string) bool
		switch site.edge {
		case "selects", "service_account", "config_map_ref", "secret_ref":
			if owners[id.entity].fields["namespace"] == "" {
				together = func(candidate string) bool { return k8sAppliedTogether(file.Path, candidate, kustomized()) }
			}
		}
		switch {
		case site.reason != "":
			row.Reason = site.reason
		case isSelector:
			endpoints, row.Reason = k8sSelectorTargets(owners[id.entity], id, site, sites, objects, together)
		default:
			endpoints, row.Reason = k8sReferenceTargets(owners[id.entity], site, objects, dropped, together)
			generated := site.edge == "config_map_ref" || site.edge == "secret_ref"
			if generated && len(endpoints) == 0 && row.Reason != "unreadable" && row.Reason != "ambiguous" {
				if made := kustomized().generators(file.Path, owners[id.entity].fields["namespace"], site); len(made) > 0 {
					row.Strategy, row.Status, row.Reason = "kustomize-generator", "candidate", ""
					for _, endpoint := range made {
						row.To = &endpoint
						out = append(out, row)
					}
					continue
				}
			}
		}
		if len(endpoints) == 0 {
			if row.Reason == "" {
				row.Reason = "target-not-in-tree"
			}
			out = append(out, row)
			continue
		}
		// A selector keeps what it links beside what it cannot tell.
		if row.Reason != "" {
			out = append(out, row)
		}
		row.Status, row.Reason = "linked", ""
		if together != nil {
			row.Strategy, row.Status = "applied-together", "candidate"
		}
		for _, endpoint := range endpoints {
			row.To = &endpoint
			out = append(out, row)
		}
	}
	return out
}

func k8sLinkObjects(file FileResult) map[string]k8sLinkObject {
	objects := map[string]k8sLinkObject{}
	for _, fact := range file.Result.Facts {
		field, ok := strings.CutPrefix(fact.Key, k8sObjectPrefix)
		if !ok {
			continue
		}
		object, found := objects[fact.Entity]
		if !found {
			object = k8sLinkObject{
				end: LinkEnd{Path: file.Path, Key: fact.Entity}, fields: map[string]string{},
				labels: map[string]string{}, unreadable: unreadableLinkFile(file),
			}
		}
		switch {
		case strings.HasPrefix(field, "labels."):
			object.labels[strings.TrimPrefix(field, "labels.")] = fact.Value
		case field == "podTemplate":
			object.pod = fact.Value == "true"
		default:
			object.fields[field] = fact.Value
		}
		objects[fact.Entity] = object
	}
	return objects
}

func k8sLinkSites(file FileResult) map[k8sSiteKey]k8sLinkSite {
	sites := map[k8sSiteKey]k8sLinkSite{}
	for _, fact := range file.Result.Facts {
		field, ok := strings.CutPrefix(fact.Key, k8sRefPrefix)
		if !ok {
			continue
		}
		base, detail, marker := field, "", ""
		at := len(field)
		for _, part := range []string{".target.", ".matchLabels.", ".matchExpressions."} {
			if start := strings.Index(field, part); start >= 0 && start < at {
				at, marker = start, part
			}
		}
		// A selector key is data. Its suffix can itself contain feature
		// delimiters, so split on the first structural component only.
		if marker != "" {
			base, detail = field[:at], field[at+len(marker):]
		} else if parsed, unavailable := strings.CutSuffix(field, ".unavailable"); unavailable {
			base, marker = parsed, ".unavailable"
		}
		key := k8sSiteKey{fact.Entity, base}
		site, found := sites[key]
		if !found {
			site = k8sLinkSite{target: map[string]string{}, labels: map[string]string{}, conditions: map[string]k8sLinkCondition{}}
		}
		switch marker {
		case ".unavailable":
			site.reason = "needs-render"
			if fact.Value == "unreadable" {
				site.reason = "unreadable"
			}
		case ".target.":
			site.target[detail] = fact.Value
		case ".matchLabels.":
			site.labels[detail] = fact.Value
		case ".matchExpressions.":
			index, property, _ := strings.Cut(detail, ".")
			condition := site.conditions[index]
			switch property {
			case "key":
				condition.key = fact.Value
			case "operator":
				condition.operator = fact.Value
			default:
				if strings.HasPrefix(property, "values.") {
					condition.operands = append(condition.operands, fact.Value)
				}
			}
			site.conditions[index] = condition
		default:
			site.edge, site.line = fact.Value, fact.Line
		}
		sites[key] = site
	}
	return sites
}

// k8sDropped is a kubernetes document the reader did not read, with its
// literal kind and name, each "" when it could be anything.
type k8sDropped struct {
	kind, name string
}

// k8sDroppedDocuments lists the documents of an unreadable file that may hold
// a kubernetes object: each document a kubernetes read dropped, or one that
// could be anything when the file names none or no dialect answered a YAML or
// JSON file.
func k8sDroppedDocuments(file FileResult) []k8sDropped {
	if !unreadableLinkFile(file) {
		return nil
	}
	switch file.Result.Dialect {
	case "kubernetes":
	case "":
		switch file.Result.Skipped {
		case "", lang.SkipOversize, lang.SkipBusy, lang.SkipDeadline:
		default:
			return nil
		}
		switch strings.ToLower(path.Ext(file.Path)) {
		case ".yaml", ".yml", ".json":
			return []k8sDropped{{}}
		}
		return nil
	default:
		return nil
	}
	var documents []k8sDropped
	for _, unknown := range file.Result.Unresolved {
		if unknown.Edge == "k8s.document" {
			kind, name, _ := strings.Cut(unknown.Raw, "/")
			documents = append(documents, k8sDropped{kind, name})
		}
	}
	if file.Err != "" || file.Result.Skipped != "" || len(documents) == 0 {
		return []k8sDropped{{}}
	}
	return documents
}

func (d k8sDropped) couldName(kind, name string) bool {
	return (d.kind == "" || d.kind == kind) && (d.name == "" || d.name == name)
}

func k8sReferenceTargets(owner k8sLinkObject, site k8sLinkSite, objects []k8sLinkObject, dropped []k8sDropped, together func(string) bool) ([]LinkEnd, string) {
	target := site.target
	kind, name, namespace := target["kind"], target["name"], owner.fields["namespace"]
	group, version := target["apiGroup"], ""
	// A custom kind that is named like one with backends has no known meaning.
	if from := owner.fields["group"]; site.edge == "ingress-backend" && from != "networking.k8s.io" && from != "extensions" ||
		site.edge == "route-backend" && from != "gateway.networking.k8s.io" {
		return nil, "not-read"
	}
	switch site.edge {
	case "autoscaler-target":
		group, version = k8sAPIVersion(target["apiVersion"])
		if version == "" {
			return nil, "needs-render"
		}
	case "statefulset-service":
		kind, version = "Service", "v1"
	case "persistent-volume-claim":
		kind, version, name = "PersistentVolumeClaim", "v1", target["claimName"]
	case "role-ref":
		switch kind {
		case "ClusterRole":
			namespace = ""
		case "Role":
			if owner.fields["kind"] != "RoleBinding" {
				return nil, "unreadable"
			}
		default:
			return nil, "unreadable"
		}
	case "subject-serviceaccount":
		kind, version, namespace = "ServiceAccount", "v1", target["namespace"]
	case "service_account":
		kind, version = "ServiceAccount", "v1"
	case "config_map_ref":
		kind, version = "ConfigMap", "v1"
	case "secret_ref":
		kind, version = "Secret", "v1"
	case "ingress-backend":
		kind, version = "Service", "v1"
	case "route-backend":
		kind, version = "Service", "v1"
		if written := target["namespace"]; written != "" {
			namespace = written
		}
	case "subject-user", "subject-group":
		return nil, "target-not-in-tree"
	default:
		return nil, "needs-render"
	}
	if kind == "" || name == "" || (namespace == "" && kind != "ClusterRole" && together == nil) {
		return nil, "needs-render"
	}
	var matches []LinkEnd
	// A candidate with no namespace lands wherever it is applied.
	var unplaced bool
	for _, candidate := range objects {
		actualGroup, known := candidate.fields["group"]
		if !known || actualGroup != group || candidate.fields["kind"] != kind ||
			candidate.fields["name"] != name || (version != "" && candidate.fields["version"] != version) {
			continue
		}
		if candidateNS := candidate.fields["namespace"]; candidateNS != namespace {
			unplaced = unplaced || candidateNS == ""
			continue
		}
		if together != nil && !together(candidate.end.Path) {
			continue
		}
		if candidate.unreadable {
			return nil, "unreadable"
		}
		matches = append(matches, candidate.end)
	}
	if len(matches) > 1 {
		return nil, "ambiguous"
	}
	if len(matches) == 0 && (unplaced || together != nil) {
		return nil, "needs-render"
	}
	if len(matches) == 0 && slices.ContainsFunc(dropped, func(d k8sDropped) bool { return d.couldName(kind, name) }) {
		return nil, "unreadable"
	}
	return matches, ""
}

func k8sAPIVersion(apiVersion string) (group, version string) {
	if group, version, qualified := strings.Cut(apiVersion, "/"); qualified {
		return group, version
	}
	return "", apiVersion
}

func k8sSelectorTargets(owner k8sLinkObject, id k8sSiteKey, site k8sLinkSite, sites map[k8sSiteKey]k8sLinkSite, objects []k8sLinkObject, together func(string) bool) ([]LinkEnd, string) {
	namespace := owner.fields["namespace"]
	serviceSelector := site.edge == "selects"
	if serviceSelector {
		if site.empty() {
			return nil, "target-not-in-tree"
		}
	}
	// A selector of a custom kind that is named Service has no known meaning.
	if site.edge == "selects" && owner.fields["group"] != "" {
		return nil, "not-read"
	}
	namespaceOnly := strings.HasSuffix(site.edge, "-namespace-selector")
	peer := sites[k8sSiteKey{id.entity, strings.TrimSuffix(id.field, ".podSelector") + ".namespaceSelector"}]
	if namespaceOnly {
		peer = k8sLinkSite{}
	}
	if !site.valid() || !peer.valid() {
		return nil, "unreadable"
	}
	if peer.reason != "" {
		return nil, peer.reason
	}
	if !namespaceOnly && peer.edge == "" && namespace == "" && together == nil {
		return nil, "needs-render"
	}
	if site.edge == "disruption-budget-selector" && owner.fields["version"] == "v1beta1" && site.empty() {
		return nil, "target-not-in-tree"
	}
	var matches []LinkEnd
	// identities holds, beside each match, the object it declares, and is empty
	// for a Namespace, which many trees declare more than once.
	var identities []string
	declared := map[string]int{}
	// A selected pod with no namespace lands wherever it is applied.
	var unplaced bool
	// A selected pod whose Namespace is not in the tree may or may not match.
	var namespaceAbsent bool
	// A custom kind with a pod template may or may not run those pods.
	var custom bool
	for _, candidate := range objects {
		if namespaceOnly {
			if !candidate.coreKind("Namespace") {
				continue
			}
			if !site.empty() && candidate.fields["labelsUnavailable"] == "true" {
				if candidate.unreadable {
					return nil, "unreadable"
				}
				return nil, "needs-render"
			}
			if site.matches(candidate.namespaceLabels()) {
				if candidate.unreadable {
					return nil, "unreadable"
				}
				matches = append(matches, candidate.end)
			}
			continue
		}
		candidateNS := candidate.fields["namespace"]
		if !candidate.coreKind("Pod") && !candidate.pod {
			continue
		}
		if together != nil && (candidateNS != "" || !together(candidate.end.Path)) {
			continue
		}
		// Every copy of an object counts, whether or not its labels match.
		identity := strings.Join([]string{candidate.fields["group"], candidate.fields["kind"], candidateNS, candidate.fields["name"]}, "/")
		declared[identity]++
		unavailable := !site.empty() && candidate.fields["labelsUnavailable"] == "true"
		if !unavailable && !site.matches(candidate.labels) {
			continue
		}
		if candidateNS == "" && together == nil {
			unplaced = true
			continue
		}
		if peer.edge != "" {
			if !peer.empty() {
				namespaceMatches, reason := k8sNamespaceMatches(candidateNS, peer, objects)
				if reason == "target-not-in-tree" {
					namespaceAbsent = true
					continue
				}
				if reason != "" {
					return nil, reason
				}
				if !namespaceMatches {
					continue
				}
			}
		} else if candidateNS != namespace {
			continue
		}
		if site.edge == "selects" && !candidate.workload() {
			custom = true
			continue
		}
		if candidate.unreadable {
			return nil, "unreadable"
		}
		if unavailable {
			return nil, "needs-render"
		}
		identities = append(identities, identity)
		matches = append(matches, candidate.end)
	}
	// No match among what is applied together says nothing of the rest.
	if len(matches) == 0 && (unplaced || together != nil && len(identities) == 0) {
		return nil, "needs-render"
	}
	if len(matches) == 0 && namespaceAbsent {
		return nil, "target-not-in-tree"
	}
	// Two declarations of one object cannot both be in a cluster, so neither
	// is the one selected.
	var single []LinkEnd
	for i, identity := range identities {
		if declared[identity] == 1 {
			single = append(single, matches[i])
		}
	}
	ambiguous := len(single) < len(identities)
	if ambiguous {
		matches = single
	}
	// A custom kind that matches is named unknown beside the pods that do.
	if custom {
		return matches, "not-read"
	}
	if ambiguous {
		return matches, "ambiguous"
	}
	return matches, ""
}

// workload reports whether the object is of a kind known to run the pods of its
// template: a built-in group, an Argo Rollout or an OpenShift DeploymentConfig.
func (object k8sLinkObject) workload() bool {
	switch object.fields["group"] {
	case "", "apps", "batch", "extensions":
		return true
	case "argoproj.io":
		return object.fields["kind"] == "Rollout"
	case "apps.openshift.io":
		return object.fields["kind"] == "DeploymentConfig"
	}
	return false
}

func (object k8sLinkObject) coreKind(kind string) bool {
	return object.fields["group"] == "" && object.fields["version"] == "v1" && object.fields["kind"] == kind
}

// namespaceLabels adds the label the API server sets on every Namespace and
// keeps equal to its name (kubernetes.io/metadata.name, GA in 1.22).
func (object k8sLinkObject) namespaceLabels() map[string]string {
	name := object.fields["name"]
	if name == "" {
		return object.labels
	}
	labels := maps.Clone(object.labels)
	labels[k8sNamespaceNameLabel] = name
	return labels
}

// k8sNamespaceNameLabel is the label the API server keeps equal to a
// Namespace's name.
const k8sNamespaceNameLabel = "kubernetes.io/metadata.name"

// namesOnly reports whether every requirement of a non-empty selector is on key.
func (s k8sLinkSite) namesOnly(key string) bool {
	if s.empty() {
		return false
	}
	for label := range s.labels {
		if label != key {
			return false
		}
	}
	for _, condition := range s.conditions {
		if condition.key != key {
			return false
		}
	}
	return true
}

func k8sNamespaceMatches(namespace string, selector k8sLinkSite, objects []k8sLinkObject) (bool, string) {
	if selector.namesOnly(k8sNamespaceNameLabel) {
		return selector.matches(map[string]string{k8sNamespaceNameLabel: namespace}), ""
	}
	var match bool
	var seen bool
	for _, candidate := range objects {
		if !candidate.coreKind("Namespace") || candidate.fields["name"] != namespace {
			continue
		}
		if seen {
			return false, "ambiguous"
		}
		if candidate.unreadable {
			return false, "unreadable"
		}
		if candidate.fields["labelsUnavailable"] == "true" {
			return false, "needs-render"
		}
		seen, match = true, selector.matches(candidate.namespaceLabels())
	}
	if !seen {
		return false, "target-not-in-tree"
	}
	return match, ""
}

func (s k8sLinkSite) empty() bool {
	return len(s.labels) == 0 && len(s.conditions) == 0
}

func (s k8sLinkSite) valid() bool {
	for key, value := range s.labels {
		if !k8sLabelKeyValid(key) || !k8sLabelValueValid(value) {
			return false
		}
	}
	for _, condition := range s.conditions {
		if !k8sLabelKeyValid(condition.key) {
			return false
		}
		switch condition.operator {
		case "In", "NotIn":
			if len(condition.operands) == 0 || slices.ContainsFunc(condition.operands, func(value string) bool {
				return !k8sLabelValueValid(value)
			}) {
				return false
			}
		case "Exists", "DoesNotExist":
			if len(condition.operands) != 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// Match the qualified key and value syntax used by the pinned selector oracle.
var (
	k8sLabelName   = regexp.MustCompile(`^[A-Za-z0-9](?:[-_.A-Za-z0-9]*[A-Za-z0-9])?$`)
	k8sLabelPrefix = regexp.MustCompile(`^[a-z0-9](?:[-a-z0-9]*[a-z0-9])?(?:\.[a-z0-9](?:[-a-z0-9]*[a-z0-9])?)*$`)
)

func k8sLabelKeyValid(key string) bool {
	prefix, name, qualified := strings.Cut(key, "/")
	if !qualified {
		name = prefix
	}
	return len(name) <= 63 && k8sLabelName.MatchString(name) &&
		(!qualified || len(prefix) <= 253 && k8sLabelPrefix.MatchString(prefix))
}

func k8sLabelValueValid(value string) bool {
	return value == "" || len(value) <= 63 && k8sLabelName.MatchString(value)
}

func (s k8sLinkSite) matches(labels map[string]string) bool {
	for key, want := range s.labels {
		if got, present := labels[key]; !present || got != want {
			return false
		}
	}
	for _, condition := range s.conditions {
		value, present := labels[condition.key]
		switch condition.operator {
		case "In":
			if !present || !slices.Contains(condition.operands, value) {
				return false
			}
		case "NotIn":
			if present && slices.Contains(condition.operands, value) {
				return false
			}
		case "Exists":
			if !present {
				return false
			}
		case "DoesNotExist":
			if present {
				return false
			}
		default:
			return false
		}
	}
	return true
}
