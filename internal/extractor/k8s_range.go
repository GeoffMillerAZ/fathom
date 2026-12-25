package extractor

import "gopkg.in/yaml.v3"

// k8sSymbolExtent returns the last line of the text of n within the chunk r holds, or 0 when the ranger cannot
// read the chunk. column is that of the key or the dash that holds n. yaml.v3 gives no end mark: a block collection
// ends with its last value, a flow collection at its closing mark.
func k8sSymbolExtent(r *yamlRanger, n *yaml.Node, column int) int {
	if !r.valid {
		return 0
	}
	own := yamlValueEnd(r, n, column, false)
	end := max(n.Line, own)
	if own > 0 && (n.Kind == yaml.MappingNode || n.Kind == yaml.SequenceNode) {
		return end // the closing mark of a flow collection is past all it holds
	}
	for i, child := range n.Content {
		at := n.Column
		if n.Kind == yaml.MappingNode {
			if i%2 == 0 {
				end = max(end, child.Line) // a key is on one line, and an empty value adds none
				continue
			}
			at = n.Content[i-1].Column
		}
		// An empty value is marked at the next token.
		if child.Kind != yaml.ScalarNode || child.Value != "" || child.Style != 0 {
			end = max(end, k8sSymbolExtent(r, child, at))
		}
	}
	return end
}

// k8sEndLine is the file line n ends on in the chunk that starts after offset lines, or 0 when it is unknown.
func k8sEndLine(r *yamlRanger, n *yaml.Node, column, offset int) int {
	if end := k8sSymbolExtent(r, n, column); end > 0 {
		return offset + end
	}
	return 0
}

// k8sContainerEntry is a container list entry with an image, and the node that writes it.
type k8sContainerEntry struct {
	k8sContainer
	node   *yaml.Node
	column int // of the list's first dash
}

// k8sContainerEntries reads the container lists of the three pod paths from the nodes, which keep the positions a
// typed decode drops.
func k8sContainerEntries(root *yaml.Node) []k8sContainerEntry {
	var out []k8sContainerEntry
	for _, pod := range []*yaml.Node{
		k8sYGet(root, "spec"),
		k8sYGet(root, "spec", "template", "spec"),
		k8sYGet(root, "spec", "jobTemplate", "spec", "template", "spec"),
	} {
		for _, list := range k8sContainerLists {
			seq := yamlResolve(k8sYGet(pod, list))
			for _, c := range k8sYSeq(seq) {
				if image := k8sYScalar(k8sYGet(c, "image")); image != "" {
					out = append(out, k8sContainerEntry{k8sContainer{Name: k8sYScalar(k8sYGet(c, "name")), Image: image}, c, seq.Column})
				}
			}
		}
	}
	return out
}
