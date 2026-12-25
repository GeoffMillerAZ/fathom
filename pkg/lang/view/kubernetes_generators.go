package view

import (
	"cmp"
	"slices"
)

// generators lists the kustomizations whose configMapGenerator or
// secretGenerator declares the name a reference in from writes, and which share
// a build with from. A namespace that one side does not write is left to the
// render, so it rules nothing out.
func (index configKeyIndex) generators(from, namespace string, site k8sLinkSite) []LinkEnd {
	kind := "ConfigMap"
	if site.edge == "secret_ref" {
		kind = "Secret"
	}
	var out []LinkEnd
	for _, object := range index.objects {
		if _, generated := index.kustomizations[object.path]; !generated || object.kind != kind ||
			object.name != site.target["name"] || !index.together(from, object.path) ||
			(namespace != "" && object.namespace != "" && namespace != object.namespace) {
			continue
		}
		for _, file := range index.byPath[object.path] {
			out = append(out, LinkEnd{Path: object.path, Key: kustomizeRootKey(file)})
		}
	}
	slices.SortFunc(out, func(a, b LinkEnd) int { return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Key, b.Key)) })
	return slices.Compact(out)
}
