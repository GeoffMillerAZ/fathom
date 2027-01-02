package extractor

import (
	"regexp"

	"gopkg.in/yaml.v3"
)

var cfnLogicalID = regexp.MustCompile(`^[a-zA-Z0-9]+$`)

// Only alphanumeric logical ID candidates reach this rule. Among these,
// plain YAML 1.1 numbers are integers. In particular 009, 0o10 and 1e3
// are strings to the CloudFormation decoder even when yaml.v3 disagrees.
var cfnInteger = regexp.MustCompile(`^([1-9][0-9]*|0[0-7]*|0b[01]+|0x[0-9A-Fa-f]+)$`)

// YAML 1.1 in CloudFormation also treats these unquoted words as
// booleans. Preserve the distinction between a name and a non-string
// scalar without changing the document engine's scalar representation.
// An empty tag here is the operand from cfnLongForm (!Ref Name).
func cfnNonString(n *yaml.Node) bool {
	if n.Tag == "" {
		return false
	}
	if n.Style == 0 {
		if s := n.Value; len(s) > 0 && s[0] >= '0' && s[0] <= '9' && cfnLogicalID.MatchString(s) {
			return cfnInteger.MatchString(s)
		}
		switch n.Value {
		case "yes", "Yes", "YES", "no", "No", "NO", "on", "On", "ON", "off", "Off", "OFF":
			return true
		}
	}
	return n.Tag != "!!str"
}

// missingCFNLogicalID is called only after the declared-only lookup missed.
// The name may be supplied by a transform. Describe the written template
// only. A pseudo-parameter, expression or substring of a substitution is
// not a literal logical ID. Never publish the operand as diagnostic text.
func missingCFNLogicalID(ref *compiledRef, node *docNode, name string, declared map[string]map[string]bool) bool {
	if node.kind != docScalar || node.cfnNonString || name != node.scalar || !cfnLogicalID.MatchString(name) {
		return false
	}
	switch ref.Edge {
	case "ref":
		// Ref has two selectors at the same site. Only the resource
		// selector reports a miss, and only if both target kinds miss.
		return ref.ToKind == "CFNResource" && !declared["CFNParameter"][name]
	case "getatt", "depends_on", "condition":
		return true
	}
	return false
}
