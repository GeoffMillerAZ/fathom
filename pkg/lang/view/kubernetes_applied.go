package view

import (
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// k8sAppliedTogether reports whether two objects that write no namespace are
// applied as one: their files are one file or are built by one kustomization,
// nothing over either file may change a selector, a label or a name, and every
// kustomization over either that sets a namespace builds both.
func k8sAppliedTogether(owner, candidate string, index configKeyIndex) bool {
	for _, pair := range [2][2]string{{owner, candidate}, {candidate, owner}} {
		file, other := pair[0], pair[1]
		for _, dir := range index.broken {
			if dir == "." || strings.HasPrefix(file, dir+"/") {
				return false
			}
		}
		for root := range index.roots[file] {
			if slices.ContainsFunc(index.byPath[root], k8sRelabels) {
				return false
			}
			// A namespace set over one of the two parts them.
			if !index.roots[other][root] && slices.ContainsFunc(index.byPath[root], k8sSetsNamespace) {
				return false
			}
		}
	}
	if owner == candidate {
		return true
	}
	for root := range index.roots[owner] {
		if index.roots[candidate][root] && KustomizeLoadable(root, index.byPath) == "" {
			return true
		}
	}
	return false
}

// k8sRelabels reports whether a kustomization has a field, read or not, that
// may change a selector, a label or a name of what it builds.
func k8sRelabels(file FileResult) bool {
	return slices.ContainsFunc(file.Result.Facts, func(fact lang.Fact) bool { return kustomizeRelabels(fact.Key) }) ||
		slices.ContainsFunc(file.Result.Unresolved, func(unknown lang.Unresolved) bool { return kustomizeRelabels(unknown.Edge) })
}

// k8sSetsNamespace reports whether a kustomization writes a namespace, read or
// not, over what it builds.
func k8sSetsNamespace(file FileResult) bool {
	const key = kustomizeFactPrefix + "transform.namespace"
	return slices.ContainsFunc(file.Result.Facts, func(fact lang.Fact) bool { return fact.Key == key }) ||
		slices.ContainsFunc(file.Result.Unresolved, func(unknown lang.Unresolved) bool { return unknown.Edge == key })
}

// kustomizeRelabels reports whether a fact or an unknown is of a field that may
// change a selector, a label or a name of what a kustomization builds.
func kustomizeRelabels(key string) bool {
	rest, ok := strings.CutPrefix(key, kustomizeFactPrefix)
	if !ok {
		return false
	}
	field, rest, _ := strings.Cut(rest, ".")
	switch field {
	case "patches", "patchesJson6902", "patchesStrategicMerge", "replacements", "labels", "components",
		"transformers", "generators", "graph":
		return true
	case "transform":
		name, _, _ := strings.Cut(rest, ".")
		return name != "namespace"
	}
	return false
}
