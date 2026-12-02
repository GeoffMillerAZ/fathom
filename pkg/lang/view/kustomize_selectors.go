package view

import (
	"slices"
	"strings"
)

type kustomizeSelector struct {
	edge   string
	line   int
	reason string
}

func kustomizeSelectors(file FileResult) []kustomizeSelector {
	byKey := map[string]*kustomizeSelector{}
	for _, fact := range file.Result.Facts {
		key := strings.LastIndex(fact.Key, ".")
		if key < 0 {
			continue
		}
		name := fact.Key[key+1:]
		switch name {
		case "kind", "name", "namespace", "group", "version", "annotationSelector", "labelSelector":
		default:
			continue
		}
		selectorKey := fact.Key[:key]
		edge := kustomizeSelectionEdge(selectorKey)
		if edge == "" {
			continue
		}
		sel := byKey[selectorKey]
		if sel == nil {
			sel = &kustomizeSelector{edge: edge, line: fact.Line}
			byKey[selectorKey] = sel
		}
		sel.line = min(sel.line, fact.Line)
	}
	for _, unresolved := range file.Result.Unresolved {
		key := unresolved.Edge
		edge := kustomizeSelectionEdge(key)
		if edge == "" {
			if i := strings.LastIndex(unresolved.Edge, "."); i >= 0 {
				key = unresolved.Edge[:i]
			}
			edge = kustomizeSelectionEdge(key)
		}
		if edge == "" {
			continue
		}
		selector := byKey[key]
		if selector == nil {
			selector = &kustomizeSelector{edge: edge, line: unresolved.Line}
			byKey[key] = selector
		}
		selector.reason = kustomizeUnknownReason(unresolved.Reason)
	}
	out := make([]kustomizeSelector, 0, len(byKey))
	for _, selector := range byKey {
		out = append(out, *selector)
	}
	return out
}

func kustomizeSelectionEdge(key string) string {
	field, _, ok := kustomizeEntry(key)
	if !ok {
		return ""
	}
	switch {
	case kustomizePathEdge(field) == "patch" && strings.HasSuffix(key, ".target"):
		return "patch-target"
	case field == "replacements" && strings.HasSuffix(key, ".source"):
		return "replacement-source"
	case field == "replacements" && strings.HasSuffix(key, ".target"):
		return "replacement-target"
	case field == "replacements" && strings.Contains(key, ".targets.") && strings.HasSuffix(key, ".select"):
		return "replacement-target"
	}
	return ""
}

type kustomizeResource struct {
	kind      string
	namespace string
	names     []string
}

// Object selection is deferred until the public manifest read carries full
// object identity and a pinned oracle attests selection in each context.
func kustomizeSelectorUnknowns(file FileResult, byPath map[string][]FileResult, out []Link) []Link {
	selectors := kustomizeSelectors(file)
	if len(selectors) == 0 {
		return out
	}
	parent, reason := kustomizeSelectorContext(file, byPath)
	if reason == "" {
		_, reason = kustomizeResources(parent, byPath, &kustomizeScope{currentComponent: file.Path}, false)
	}
	if reason == "" {
		reason = "needs-render"
	}
	for _, selector := range selectors {
		link := newKustomizeLink(file, kustomizeRootKey(file), selector.edge, "resource-selector", selector.line)
		link.Reason = reason
		if selector.reason != "" {
			link.Reason = selector.reason
		}
		out = append(out, link)
	}
	return out
}

// A component's patch can select the resources accumulated by its parent
// before either one's name transforms. Multiple parents are distinct contexts.
func kustomizeSelectorContext(file FileResult, byPath map[string][]FileResult) (FileResult, string) {
	if !kustomizeComponent(file) {
		return file, ""
	}
	var parent FileResult
	for _, matches := range byPath {
		for _, candidate := range matches {
			if candidate.Result.Dialect != "kustomize" || unreadableLinkFile(candidate) || kustomizeComponent(candidate) {
				continue
			}
			for _, fact := range candidate.Result.Facts {
				field, suffix, ok := kustomizeEntry(fact.Key)
				if !ok || field != "components" || suffix != "path" {
					continue
				}
				target, _ := kustomizePathTarget(candidate.Path, field, fact.Value, byPath)
				if target == nil || target.Path != file.Path {
					continue
				}
				if parent.Path != "" {
					return FileResult{}, "ambiguous"
				}
				parent = candidate
			}
		}
	}
	if parent.Path == "" {
		return FileResult{}, "needs-render"
	}
	return parent, ""
}

func kustomizeComponentScopeKnown(component FileResult, readingItsPatch bool) bool {
	for _, fact := range component.Result.Facts {
		switch {
		case fact.Key == "kustomize.component":
		case strings.HasPrefix(fact.Key, "kustomize.labels."), strings.HasPrefix(fact.Key, "kustomize.transform.commonLabels."):
			// A label operation does not affect an identity-only selector.
		default:
			field, _, _ := kustomizeEntry(fact.Key)
			if kustomizePathEdge(field) != "patch" {
				return false
			}
		}
	}
	for _, disclosure := range component.Result.Unresolved {
		field := kustomizeListField(disclosure.Edge)
		if kustomizePathEdge(field) != "patch" {
			return false
		}
	}
	return readingItsPatch || kustomizePatchesPreserveIdentity(component)
}

type kustomizeScope struct {
	visited          int
	active           map[string]bool
	currentComponent string
}

// kustomizeResources follows a bounded local input closure. Root selectors
// run at a particular stage; child Kustomizations have already transformed.
func kustomizeResources(file FileResult, byPath map[string][]FileResult, scope *kustomizeScope, transformed bool) ([]kustomizeResource, string) {
	if len(scope.active) >= 32 || scope.visited >= 512 {
		return nil, "needs-render"
	}
	if scope.active[file.Path] {
		return nil, "ambiguous"
	}
	if unreadableLinkFile(file) {
		return nil, "unreadable"
	}
	if scope.active == nil {
		scope.active = map[string]bool{}
	}
	scope.visited++
	scope.active[file.Path] = true
	defer delete(scope.active, file.Path)

	for _, unresolved := range file.Result.Unresolved {
		field := kustomizeListField(unresolved.Edge)
		switch field {
		case "bases", "resources", "components", "generators", "configMapGenerator", "secretGenerator", "helmCharts", "transformers":
			return nil, kustomizeUnknownReason(unresolved.Reason)
		}
		if unresolved.Edge == "kustomize.graph" {
			return nil, "needs-render"
		}
	}
	if kustomizeComponent(file) {
		return nil, "needs-render"
	}

	objects := []kustomizeResource{}
	for _, fact := range file.Result.Facts {
		field, suffix, ok := kustomizeEntry(fact.Key)
		if !ok || suffix != "path" {
			continue
		}
		switch field {
		case "components", "bases", "resources":
		default:
			continue
		}
		end, reason := kustomizePathTarget(file.Path, field, fact.Value, byPath)
		if end == nil {
			return nil, reason
		}
		target := byPath[end.Path][0]
		if field == "components" {
			if !kustomizeComponentScopeKnown(target, target.Path == scope.currentComponent) {
				return nil, "needs-render"
			}
			continue
		}
		if target.Result.Dialect == "kustomize" {
			nested, reason := kustomizeResources(target, byPath, scope, true)
			if reason != "" {
				return nil, reason
			}
			objects = append(objects, nested...)
		} else {
			leaf := kustomizeManifestResources(target)
			if len(leaf) == 0 {
				return nil, "unreadable"
			}
			objects = append(objects, leaf...)
		}
		if len(objects) > 4096 {
			return nil, "needs-render"
		}
	}
	identitySeen := map[[3]string]bool{}
	for _, object := range objects {
		identity := [3]string{object.kind, object.namespace, object.names[len(object.names)-1]}
		if identitySeen[identity] {
			return nil, "ambiguous"
		}
		identitySeen[identity] = true
	}
	if transformed && (!kustomizePatchesPreserveIdentity(file) || kustomizeHasList(file, "replacements") || !kustomizeRename(file, objects)) {
		return nil, "needs-render"
	}
	return objects, ""
}

func kustomizeManifestResources(file FileResult) []kustomizeResource {
	if file.Result.Dialect != "kubernetes" {
		return nil
	}
	out := []kustomizeResource{}
	for _, symbol := range file.Result.Symbols {
		if symbol.Kind != "K8sWorkload" || symbol.Key == "" {
			continue
		}
		kind, identity, ok := strings.Cut(symbol.Name, "/")
		if !ok || kind == "" || identity == "" {
			continue
		}
		namespace, name, namespaced := strings.Cut(identity, "/")
		if !namespaced {
			namespace, name = "", identity
		}
		if name != "" && !strings.Contains(name, "/") {
			out = append(out, kustomizeResource{
				kind: kind, namespace: namespace, names: []string{name},
			})
		}
	}
	return out
}

func kustomizeHasList(file FileResult, want string) bool {
	for _, fact := range file.Result.Facts {
		if field, _, ok := kustomizeEntry(fact.Key); ok && field == want {
			return true
		}
	}
	for _, unresolved := range file.Result.Unresolved {
		if kustomizeListField(unresolved.Edge) == want {
			return true
		}
	}
	return false
}

func kustomizePatchesPreserveIdentity(file FileResult) bool {
	coverage := map[string]bool{}
	for _, fact := range file.Result.Facts {
		field, suffix, ok := kustomizeEntry(fact.Key)
		if !ok || kustomizePathEdge(field) != "patch" {
			continue
		}
		entry := strings.TrimSuffix(fact.Key, "."+suffix)
		coverage[entry] = coverage[entry] || (suffix == "identity-preserving" && fact.Value == "true")
	}
	for _, unknown := range file.Result.Unresolved {
		if kustomizePathEdge(kustomizeListField(unknown.Edge)) == "patch" {
			return false
		}
	}
	for _, known := range coverage {
		if !known {
			return false
		}
	}
	return true
}

func kustomizeRename(file FileResult, objects []kustomizeResource) bool {
	var prefix, suffix string
	for _, fact := range file.Result.Facts {
		switch fact.Key {
		case "kustomize.transform.namePrefix":
			prefix = fact.Value
		case "kustomize.transform.nameSuffix":
			suffix = fact.Value
		case "kustomize.transform.namespace":
			// Namespace transforms are not modeled; they can separate objects.
			return false
		}
	}
	for _, unknown := range file.Result.Unresolved {
		if strings.HasPrefix(unknown.Edge, "kustomize.transform.") {
			return false
		}
	}
	for i := range objects {
		object := &objects[i]
		switch object.kind {
		case "CustomResourceDefinition", "Namespace":
			continue
		case "APIService":
			if prefix != "" || suffix != "" {
				// The native exception is qualified by API group.
				return false
			}
		}
		name := object.names[len(object.names)-1]
		if prefix != "" || suffix != "" {
			object.names = slices.Clone(object.names)
			if prefix != "" {
				name = prefix + name
				object.names = append(object.names, name)
			}
			if suffix != "" {
				object.names = append(object.names, name+suffix)
			}
		}
	}
	return true
}
