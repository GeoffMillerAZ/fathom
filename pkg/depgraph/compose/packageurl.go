package compose

import (
	"maps"
	"slices"
)

// packageSet is what the edges that name one external node say about its
// package.
type packageSet struct{ urls, withheld map[string]bool }

func (b *Graph) addPackage(id, url, withheld string) {
	set, ok := b.packages[id]
	if !ok {
		set = packageSet{map[string]bool{}, map[string]bool{}}
		b.packages[id] = set
	}
	if url != "" {
		set.urls[url] = true
	}
	if withheld != "" {
		set.withheld[withheld] = true
	}
}

// AttachPackageURLs sets the sorted package URLs of an external node and the
// sorted reasons of its edges that carry none. Both come from every followed
// external edge of the graph that names the node, so two pins give two URLs.
// Any other node, a runtime target among them, is left as it is. Provisional.
func (b *Graph) AttachPackageURLs(n *NodeOut) {
	set := b.packages[n.ID]
	n.PackageURLs = slices.Sorted(maps.Keys(set.urls))
	n.PackageWithheld = slices.Sorted(maps.Keys(set.withheld))
}
