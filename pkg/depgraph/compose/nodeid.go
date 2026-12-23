package compose

import (
	"fmt"
	"io/fs"
	"regexp"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// Graph node ids. A node id is a one-letter kind, a colon, and the name:
// f:PATH is a file, d:DIR/ a directory with its trailing slash, s:ADDRESS a
// symbol (lang.FormatSymbolAddress), and x:TARGET an external import as
// written. Rollup units spell the kind out: KIND:KEY, with the kinds the
// rollup uses. ParseNodeID takes only the canonical spelling, so the String
// of a parsed id is the id it was parsed from.
const (
	nodeFile     = "f"
	nodeDir      = "d"
	nodeSymbol   = "s"
	nodeExternal = "x"
)

// nodeDisambiguator matches the ~ suffix of a symbol address. A key whose
// tail would match it is written %7E by lang.FormatSymbolAddress.
var nodeDisambiguator = regexp.MustCompile(`~([0-9a-f]{12}(\.[0-9]+)?|[0-9]+)$`)

// nodeEscapes decodes the escapes lang.FormatSymbolAddress writes. Any other
// spelling fails the canonical check in ParseNodeID.
var nodeEscapes = strings.NewReplacer("%23", "#", "%25", "%", "%7E", "~")

// NodeID is one parsed node id. Path holds the file, directory or symbol path,
// Key the symbol's qualified name, Disambiguator its ~ suffix, and Name the
// text after the prefix of an external or rollup id.
type NodeID struct {
	Kind          string
	Path          string
	Key           string
	Disambiguator string
	Name          string
}

// String spells the id. ParseNodeID(n.String()) returns n for every parsed n.
func (n NodeID) String() string {
	switch n.Kind {
	case nodeFile:
		return nodeFile + ":" + n.Path
	case nodeDir:
		return nodeDir + ":" + n.Path + "/"
	case nodeSymbol:
		return nodeSymbol + ":" + lang.FormatSymbolAddress(n.Path, n.Key, n.Disambiguator)
	}
	return n.Kind + ":" + n.Name
}

// ParseNodeID reads a node id. It fails on an unknown kind, an empty name, a
// path that is not a clean relative slash path, and any spelling that is not
// the canonical one String writes.
func ParseNodeID(id string) (NodeID, error) {
	bad := fmt.Errorf("node id %q: not a canonical graph or rollup id", id)
	kind, rest, ok := strings.Cut(id, ":")
	if !ok || rest == "" {
		return NodeID{}, bad
	}
	var n NodeID
	switch kind {
	case nodeFile:
		n = NodeID{Kind: kind, Path: rest}
	case nodeDir:
		if !strings.HasSuffix(rest, "/") {
			return NodeID{}, bad
		}
		n = NodeID{Kind: kind, Path: strings.TrimSuffix(rest, "/")}
	case nodeSymbol:
		p, key, ok := strings.Cut(rest, "#")
		if !ok || key == "" {
			return NodeID{}, bad
		}
		n = NodeID{Kind: kind}
		if loc := nodeDisambiguator.FindStringIndex(key); loc != nil {
			n.Disambiguator = key[loc[0]+1:]
			key = key[:loc[0]]
		}
		n.Path, n.Key = nodeEscapes.Replace(p), nodeEscapes.Replace(key)
		if n.Key == "" {
			return NodeID{}, bad
		}
	case nodeExternal, rollupFile, rollupGoModule, rollupGoPackage, rollupGoTest, rollupExternal:
		n = NodeID{Kind: kind, Name: rest}
	default:
		return NodeID{}, bad
	}
	switch n.Kind {
	case nodeFile, nodeSymbol:
		if n.Path == "." || !fs.ValidPath(n.Path) {
			return NodeID{}, bad
		}
	case nodeDir:
		// The tree root is a directory node: d:./ (dirRef of ".").
		if n.Path != "." && !fs.ValidPath(n.Path) {
			return NodeID{}, bad
		}
	}
	if n.String() != id {
		return NodeID{}, bad
	}
	return n, nil
}
