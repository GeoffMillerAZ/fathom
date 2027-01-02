package extractor

import (
	"bytes"
	"maps"
	"slices"
	"text/template/parse"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// ExtractDoorDoc keeps the existing helper definitions. The standalone
// reader also reports written names, without choosing a rendering scope.
func (h *HelmTemplateExtractor) ExtractDoorDoc(service, path string, src []byte) (DocResult, error) {
	nodes, err := h.Extract(service, path, src)
	doc := DocResult{Nodes: nodes}
	if err == nil {
		helmTemplateReferences(&doc, src)
	}
	return doc, err
}

// ExtractDoorDoc reads template calls on the original bytes independently
// of the manifest projection. A failed YAML read must still be disclosed.
func (h *HelmTemplateYAMLExtractor) ExtractDoorDoc(service, path string, src []byte) (DocResult, error) {
	nodes, why, err := h.ExtractReport(service, path, src)
	doc := DocResult{Nodes: nodes, Incomplete: why}
	if err == nil {
		helmTemplateReferences(&doc, src)
	}
	return doc, err
}

func helmTemplateReferences(doc *DocResult, src []byte) {
	if !bytes.Contains(src, []byte("{{")) {
		return
	}
	trees, err := goTemplateTrees(src)
	if err != nil {
		if doc.Incomplete == "" {
			doc.Incomplete = "template syntax error"
		} else {
			doc.Notes = append(doc.Notes, "template syntax error")
		}
		return
	}
	owners := map[string]bool{}
	for _, n := range doc.Nodes {
		if n.Kind == core.KindHelmTemplate {
			owners[n.Name] = true
		}
	}
	lines := newLineIndex(src)
	for _, name := range slices.Sorted(maps.Keys(trees)) {
		from := ""
		if name != goTemplateRoot && owners[name] {
			from = name
		}
		walkHelmCalls(trees[name].Root, func(edge, target string, at parse.Pos) {
			// A block declares a default and the parser synthesizes a
			// TemplateNode for it. Only a written template call is a site.
			if edge == "template" && bytes.HasSuffix(bytes.TrimRight(src[:at], " \t\r\n"), []byte("block")) {
				return
			}
			line := lines.line(int(at))
			if target == "" {
				doc.Unresolved = append(doc.Unresolved, DocUnresolved{
					From: from, Edge: edge, Line: line, Reason: "needs-render",
				})
				return
			}
			doc.CrossFile = append(doc.CrossFile, DocCrossFileRef{
				From: from, Edge: edge, Target: target, Line: line, Strategy: "template-name",
			})
		})
	}
}

// walkHelmCalls visits commands in pipelines, branch conditions and call
// arguments as well as the bodies. Include's operand can be on a later line.
func walkHelmCalls(n parse.Node, emit func(string, string, parse.Pos)) {
	var branch *parse.BranchNode
	switch x := n.(type) {
	case *parse.ListNode:
		if x != nil {
			for _, child := range x.Nodes {
				walkHelmCalls(child, emit)
			}
		}
	case *parse.ActionNode:
		walkHelmCalls(x.Pipe, emit)
	case *parse.PipeNode:
		if x != nil {
			for _, cmd := range x.Cmds {
				walkHelmCalls(cmd, emit)
			}
		}
	case *parse.CommandNode:
		if id, ok := x.Args[0].(*parse.IdentifierNode); ok && id.Ident == "include" {
			var literal *parse.StringNode
			if len(x.Args) > 1 {
				literal, _ = x.Args[1].(*parse.StringNode)
			}
			if literal == nil {
				emit("include", "", id.Pos)
			} else {
				emit("include", literal.Text, literal.Pos)
			}
		}
		for _, arg := range x.Args {
			walkHelmCalls(arg, emit)
		}
	case *parse.ChainNode:
		walkHelmCalls(x.Node, emit)
	case *parse.TemplateNode:
		emit("template", x.Name, x.Pos)
		walkHelmCalls(x.Pipe, emit)
	case *parse.IfNode:
		branch = &x.BranchNode
	case *parse.WithNode:
		branch = &x.BranchNode
	case *parse.RangeNode:
		branch = &x.BranchNode
	}
	if branch != nil {
		walkHelmCalls(branch.Pipe, emit)
		walkHelmCalls(branch.List, emit)
		walkHelmCalls(branch.ElseList, emit)
	}
}
