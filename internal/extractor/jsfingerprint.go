package extractor

import (
	"bytes"
	"path"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

const jsFingerprintDomain = "javascript-context-v1"

const jsFingerprintQuery = scriptFingerprintQuery + `
(assignment_expression left: (_) @left) @owner
(assignment_expression right: (_) @value) @owner
(member_expression object: (_) @receiver) @owner
(member_expression property: (_) @name) @owner
(field_definition property: (_) @name) @owner
`

type jsFingerprintSite struct {
	tsFingerprintSpan
	name string
}

type jsFingerprintFile struct {
	syntax *tsFingerprintFile
	sites  map[jsFingerprintSite][]*tsFingerprintSyntax
	jsx    map[*tsFingerprintSyntax]bool
}

func readJavaScriptFingerprints(p *tsengine.Parser, tree *tsengine.Tree, relPath string, src []byte, errCount func() (int, bool)) *jsFingerprintFile {
	var ext string
	switch path.Ext(relPath) {
	case ".js":
		ext = "js"
	case ".cjs":
		ext = "cjs"
	case ".mjs":
		ext = "mjs"
	default:
		return nil
	}
	if bytes.HasPrefix(src, []byte("\uFEFF")) {
		return nil
	}
	syntax := readScriptFingerprintSyntax(p, tree, ext, src, jsFingerprintQuery, errCount)
	if syntax == nil || scriptCommentTokens(syntax.outer.tokens) {
		return nil
	}
	f := &jsFingerprintFile{
		syntax: syntax,
		sites:  make(map[jsFingerprintSite][]*tsFingerprintSyntax),
		jsx:    make(map[*tsFingerprintSyntax]bool),
	}
	for _, node := range syntax.nodes {
		switch node.kind {
		case "html_comment":
			return nil
		case "jsx_element", "jsx_self_closing_element", "jsx_fragment", "jsx_expression", "jsx_text":
			for at := node; at != nil && !f.jsx[at]; at = at.parent {
				f.jsx[at] = true
			}
		}
		f.indexDefinition(node)
	}
	return f
}

func scriptCommentTokens(tokens []tsFingerprintLexeme) bool {
	for i := 0; i+2 < len(tokens); i++ {
		a, b, c := tokens[i], tokens[i+1], tokens[i+2]
		if a.value.kind == "<" && b.value.kind == "!" && c.value.kind == "--" &&
			a.end == b.start && b.end == c.start {
			return true
		}
	}
	return false
}

// Index the same authored span and name captured by the JavaScript tags.
func (f *jsFingerprintFile) indexDefinition(node *tsFingerprintSyntax) {
	name := node.name
	switch node.kind {
	case "class_declaration", "function_declaration", "generator_function_declaration", "method_definition",
		"variable_declarator":
	case "assignment_expression":
		if node.parent == nil || node.parent.kind != "expression_statement" ||
			node.parent.parent != f.syntax.root || !directJavaScriptCallable(node, f.syntax.src) {
			return
		}
		name = node.left.name
	default:
		return
	}
	if name == nil || !isTypeScriptFingerprintName(name.kind) {
		return
	}
	key := jsFingerprintSite{node.tsFingerprintSpan, name.text(f.syntax.src)}
	f.sites[key] = append(f.sites[key], node)
}

func directJavaScriptCallable(node *tsFingerprintSyntax, src []byte) bool {
	left, right := node.left, node.value
	if left == nil || left.kind != "member_expression" || left.receiver == nil ||
		left.name == nil || left.name.kind != "property_identifier" || right == nil || right.body == nil {
		return false
	}
	switch right.kind {
	case "arrow_function", "function_expression", "generator_function":
	default:
		return false
	}
	receiver := left.receiver
	switch receiver.kind {
	case "identifier":
		return receiver.text(src) != "module" || left.name.text(src) != "exports"
	case "member_expression":
		return receiver.receiver != nil && receiver.receiver.kind == "identifier" &&
			receiver.receiver.text(src) == "module" && receiver.name != nil && receiver.name.text(src) == "exports"
	default:
		return false
	}
}

func (f *jsFingerprintFile) fingerprint(def *tsDef) NodeFingerprint {
	unknown := NodeFingerprint{Withheld: WithheldNoExactNode}
	if f == nil {
		return unknown
	}
	entries := f.sites[jsFingerprintSite{tsFingerprintSpan{def.start, def.end}, def.name}]
	if len(entries) != 1 {
		return unknown
	}
	node := entries[0]
	if f.jsx[node] || f.syntax.split[node] {
		return unknown
	}
	if node.kind == "assignment_expression" {
		return f.syntax.fingerprintNode(node, node.value.body.tsFingerprintSpan, nil, jsFingerprintDomain)
	}
	body, binding, eligible := f.syntax.ownedRegions(node)
	if !eligible {
		return unknown
	}
	return f.syntax.fingerprintNode(node, body, binding, jsFingerprintDomain)
}
