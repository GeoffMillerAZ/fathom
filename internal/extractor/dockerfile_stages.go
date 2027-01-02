package extractor

import (
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// dockerStageEnd is the last line of the stage that starts at instructions[from]: the largest end line of an
// instruction up to the next FROM, heredoc bodies and their terminators included. Comments and blank lines
// after it are in no stage.
func dockerStageEnd(instructions []DockerInstruction, from int) int {
	end := instructions[from].EndLine
	for i := from; i < len(instructions) && (i == from || instructions[i].Name != "FROM"); i++ {
		end = max(end, instructions[i].EndLine)
		for _, doc := range instructions[i].Heredocs {
			end = max(end, doc.EndLine+1)
		}
	}
	return end
}

// nameDockerStages leaves one stage symbol for each FROM instruction, from that line to the stage's last. The grammar
// splits or loses stages that the instruction scanner reads whole, so the scanner decides how many there are. A
// stage takes its alias, or the image it names where no other stage or declaration has that name, and stage[N]
// otherwise. A scan that fails leaves the symbols as the grammar read them.
func nameDockerStages(service, path string, src []byte, nodes []core.SymbolNode, positions map[int]CallLines) []core.SymbolNode {
	instructions, whole := dockerfileInstructions(src)
	var froms []DockerInstruction
	var ends []int
	for i, in := range instructions {
		if in.Name == "FROM" {
			froms = append(froms, in)
			ends = append(ends, dockerStageEnd(instructions, i))
		}
	}
	if !whole || len(froms) == 0 {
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
			// The grammar anchors a stage at its alias or image. Move the
			// lookup key to FROM but keep each operand on its captured line.
			positions[in.Line] = positions[node.Line]
		}
		fields := strings.Fields(in.Args)
		name := fields[len(fields)-1]
		if declared[name] || len(fields) == 3 && aliases[strings.ToLower(name)] > 1 ||
			len(fields) == 1 && (images[name] > 1 || aliases[strings.ToLower(name)] > 0) {
			// A name by position belongs to no package, as the fact reader writes it.
			name, node.Package = "stage["+strconv.Itoa(index)+"]", ""
		}
		node.Name, node.Line, node.EndLine = name, in.Line, ends[index]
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
