package extractor

import (
	"maps"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// composeVariableRank orders what an unset variable does, the most demanding last.
var composeVariableRank = map[string]int{"defaulted": 1, "alternate": 2, "empty": 3, "required": 4}

// composeVariableUse is what the most demanding read of one variable says.
type composeVariableUse struct {
	state string
	line  int
}

// readComposeVariables names every variable the string values of a Compose file interpolate, once for each service
// and once for the rest of the file. The value says what happens where the variable is not set: Compose stops
// (required), reads an empty string (empty), leaves the alternate out (alternate) or reads the default
// (defaulted). The line is where the deciding value starts. No default, alternate or message text is read into a
// fact.
func readComposeVariables(result *DocResult, file string, root *yaml.Node) {
	rest := map[string]composeVariableUse{}
	services := map[string]map[string]composeVariableUse{}
	for i := 0; i+1 < len(root.Content); i += 2 {
		key, value := root.Content[i], root.Content[i+1]
		if key.Value != "services" || value.Kind != yaml.MappingNode {
			walkComposeVariables(result, file, value, rest, map[*yaml.Node]bool{})
			continue
		}
		for j := 0; j+1 < len(value.Content); j += 2 {
			name := value.Content[j].Value
			if name == "<<" {
				walkComposeVariables(result, file, value.Content[j+1], rest, map[*yaml.Node]bool{})
				continue
			}
			if services[name] == nil {
				services[name] = map[string]composeVariableUse{}
			}
			walkComposeVariables(result, name, value.Content[j+1], services[name], map[*yaml.Node]bool{})
		}
	}
	write := func(owner string, uses map[string]composeVariableUse) {
		for _, name := range slices.Sorted(maps.Keys(uses)) {
			composeFact(result, owner, "compose.variable."+name+".unset", uses[name].state, uses[name].line)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(services)) {
		write(name, services[name])
	}
	write(file, rest)
}

// walkComposeVariables follows each alias once, so a service holds what it takes from an anchor.
func walkComposeVariables(result *DocResult, owner string, n *yaml.Node, uses map[string]composeVariableUse, seen map[*yaml.Node]bool) {
	switch {
	case n.Kind == yaml.AliasNode:
		if n.Alias != nil && !seen[n.Alias] {
			seen[n.Alias] = true
			walkComposeVariables(result, owner, n.Alias, uses, seen)
		}
		return
	case n.Tag == "!reset":
		return // Compose drops the value before it interpolates.
	case n.Kind == yaml.ScalarNode:
		// A tag of one's own, such as !override, leaves the value a string.
		if n.Tag != "!!str" && (!strings.HasPrefix(n.Tag, "!") || strings.HasPrefix(n.Tag, "!!")) {
			return
		}
		unread := ""
		_, _, ok := composeTemplate(n.Value, 0, func(name, state string) {
			switch {
			case name == "":
				unread = "invalid-interpolation"
			case state == composeUnbracedLowercase:
				unread = "unbraced-lowercase-name"
			case composeVariableRank[state] > composeVariableRank[uses[name].state]:
				uses[name] = composeVariableUse{state, n.Line}
			}
		})
		if !ok {
			unread = "invalid-interpolation"
		}
		if unread != "" {
			composeUnknown(result, owner, "compose.variable", unread, n.Line)
		}
		return
	}
	for i, child := range n.Content {
		// Compose interpolates values, never mapping keys.
		if n.Kind != yaml.MappingNode || i%2 == 1 {
			walkComposeVariables(result, owner, child, uses, seen)
		}
	}
}
