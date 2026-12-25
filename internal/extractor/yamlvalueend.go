package extractor

import "gopkg.in/yaml.v3"

// YAMLValueEnds returns yamlValueEnd over src, one-based, and false when src is
// not UTF-8, since no line of it can then be found. column is that of the key or
// the dash that holds the node, 0 for a document root.
func YAMLValueEnds(src []byte) (end func(n *yaml.Node, column int, inFlow bool) int, ok bool) {
	r := newYAMLRanger(src)
	return func(n *yaml.Node, column int, inFlow bool) int { return yamlValueEnd(r, n, column, inFlow) }, r.valid
}
