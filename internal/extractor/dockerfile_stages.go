package extractor

import (
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// nameDockerStages leaves one stage symbol for each FROM instruction, on the instruction's lines. The grammar
// splits or loses stages that the instruction scanner reads whole, so the scanner decides how many there are. A
// stage takes its alias, or the image it names where no other stage or declaration has that name, and stage[N]
// otherwise. A scan that fails leaves the symbols as the grammar read them.
func nameDockerStages(service, path string, src []byte, nodes []core.SymbolNode) []core.SymbolNode {
	var froms []DockerInstruction
	p := NewDockerParser(src)
	for p.Next() {
		if p.Instruction.Name == "FROM" {
			froms = append(froms, p.Instruction)
		}
	}
	if p.Failed != 0 || len(froms) == 0 {
		return nodes
	}
	aliases, images := map[string]int{}, map[string]int{}
	for _, in := range froms {
		switch fields := strings.Fields(in.Args); {
		case len(fields) == 3 && strings.EqualFold(fields[1], "AS"):
			aliases[strings.ToLower(fields[2])]++
		case len(fields) == 1:
			images[fields[0]]++
		default:
			return nodes
		}
	}
	declared := map[string]bool{}
	pkg := ""
	out := make([]core.SymbolNode, 0, len(nodes)+len(froms))
	for _, n := range nodes {
		if n.Package != "" {
			pkg = n.Package
		}
		if n.Kind != core.KindDockerStage {
			declared[n.Name] = true
			out = append(out, n)
		}
	}
	declarations := len(out)
	for index, in := range froms {
		node := core.SymbolNode{
			Service: service, FilePath: path, Package: pkg, Kind: core.KindDockerStage, Tier: core.TierVerified,
		}
		if i := slices.IndexFunc(nodes, func(n core.SymbolNode) bool {
			return n.Kind == core.KindDockerStage && n.Line >= in.Line && n.Line <= in.EndLine
		}); i >= 0 {
			node = nodes[i]
		}
		fields := strings.Fields(in.Args)
		name := fields[len(fields)-1]
		if declared[name] || len(fields) == 3 && aliases[strings.ToLower(name)] > 1 ||
			len(fields) == 1 && (images[name] > 1 || aliases[strings.ToLower(name)] > 0) {
			// A name by position belongs to no package, as the fact reader writes it.
			name, node.Package = "stage["+strconv.Itoa(index)+"]", ""
		}
		node.Name, node.Line, node.EndLine = name, in.Line, in.EndLine
		out = append(out, node)
	}
	// A base that is no earlier stage is an image, so its word must not resolve to a symbol that shares it.
	named := map[string]bool{}
	for _, n := range out {
		named[n.Name] = true
	}
	earlier := map[string]bool{}
	for i := declarations; i < len(out); i++ {
		out[i].Calls = slices.DeleteFunc(slices.Clone(out[i].Calls), func(to string) bool {
			return to != out[i].Name && named[to] && !earlier[strings.ToLower(to)]
		})
		// An alias counts only where the stage still carries it.
		if fields := strings.Fields(froms[i-declarations].Args); len(fields) == 3 && fields[2] == out[i].Name {
			earlier[strings.ToLower(fields[2])] = true
		}
	}
	return out
}
