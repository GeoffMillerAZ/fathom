package extractor

import (
	"bytes"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/geoffmilleraz/fathom/internal/core"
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
	// outside is built on first use by selfContained.
	outside map[string]bool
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
	case "pair":
		// An object literal's function member. Its key is not a name field.
		if value := node.value; value != nil && value.body != nil && jsFunctionNode(value.kind) {
			key := jsFingerprintSite{node.tsFingerprintSpan, ""}
			f.sites[key] = append(f.sites[key], node)
		}
		return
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
	span, name := tsFingerprintSpan{def.start, def.end}, def.name
	if def.member {
		name = name[strings.LastIndexByte(name, '.')+1:]
	}
	entries := f.sites[jsFingerprintSite{span, name}]
	if def.member && len(entries) == 0 {
		entries = f.sites[jsFingerprintSite{span, ""}]
	}
	if len(entries) != 1 {
		return unknown
	}
	node := entries[0]
	if f.jsx[node] || f.syntax.split[node] {
		return unknown
	}
	var fp NodeFingerprint
	switch {
	case node.kind == "assignment_expression" || node.kind == "pair":
		fp = f.syntax.fingerprintNode(node, node.value.body.tsFingerprintSpan, nil, jsFingerprintDomain)
	case def.member && node.body != nil:
		fp = f.syntax.fingerprintNode(node, node.body.tsFingerprintSpan, nil, jsFingerprintDomain)
	default:
		body, binding, eligible := f.syntax.ownedRegions(node)
		if !eligible {
			return unknown
		}
		fp = f.syntax.fingerprintNode(node, body, binding, jsFingerprintDomain)
	}
	fp.SelfContained = fp.Node != nil && f.selfContained(node, def.name)
	return fp
}

var selfContainedReader = sync.OnceValues(func() (*TSExtractor, error) { return NewTSExtractor("javascript") })

// ScriptSelfContained gives the nodes of the declarations of one JavaScript file
// that read no name their file binds. A node absent here is not proven to. It is
// false when the file could not be read.
func ScriptSelfContained(path string, src []byte) ([]core.SourceRange, bool) {
	reader, err := selfContainedReader()
	if err != nil {
		return nil, false
	}
	_, out, _, err := reader.ExtractDoor("", path, src, DoorWant{Fingerprints: true})
	if err != nil {
		return nil, false
	}
	var nodes []core.SourceRange
	for _, fp := range out.Fingerprints {
		if fp.SelfContained {
			nodes = append(nodes, *fp.Node)
		}
	}
	return nodes, true
}

// selfContained reports that the declaration's tokens read nothing their file
// or an enclosing function binds, so another file cannot change what they name.
// A name bound both outside and inside the declaration counts as outside.
func (f *jsFingerprintFile) selfContained(node *tsFingerprintSyntax, own string) bool {
	for p := node.parent; p != nil; p = p.parent {
		if jsFunctionNode(p.kind) {
			return false
		}
	}
	if f.outside == nil {
		f.outside = map[string]bool{}
		f.bindOutside(f.syntax.root)
	}
	// A recursive function carries its own name with it. A method or an
	// assigned property does not: that name is read from the file.
	if node.kind == "method_definition" || node.kind == "assignment_expression" || node.kind == "pair" {
		own = ""
	}
	// this and arguments say whether a function inside the declaration binds them.
	var closed func(n *tsFingerprintSyntax, this, arguments bool) bool
	closed = func(n *tsFingerprintSyntax, this, arguments bool) bool {
		if jsFunctionNode(n.kind) && n.kind != "arrow_function" {
			// An assigned function is called on the file's own object.
			this = this || node.kind != "assignment_expression" || n != node.value
			arguments = true
		}
		switch n.kind {
		case "this":
			return this
		case "super", "import", "private_property_identifier":
			return false
		case "identifier", "shorthand_property_identifier", "shorthand_property_identifier_pattern":
			switch name := n.text(f.syntax.src); name {
			case "arguments":
				return arguments
			case "require", "module", "exports", "__dirname", "__filename", "eval", "Function", "jest", "vi":
				return false
			default:
				return name == own || !f.outside[name]
			}
		}
		return !slices.ContainsFunc(n.children, func(c *tsFingerprintSyntax) bool { return !closed(c, this, arguments) })
	}
	if node.kind != "assignment_expression" {
		return closed(node, false, false)
	}
	// The target of exports.x or module.exports.x is the file's own export.
	if left := node.left.receiver; left.kind == "identifier" {
		if name := left.text(f.syntax.src); name != "exports" && f.outside[name] {
			return false
		}
	}
	return closed(node.value, false, false)
}

// bindOutside collects the names bound outside every function: imports,
// declarations, loop heads, catch parameters and top-level assignments.
func (f *jsFingerprintFile) bindOutside(n *tsFingerprintSyntax) {
	var all func(*tsFingerprintSyntax)
	all = func(n *tsFingerprintSyntax) {
		if n == nil {
			return
		}
		switch n.kind {
		case "identifier", "shorthand_property_identifier_pattern":
			f.outside[n.text(f.syntax.src)] = true
		}
		for _, c := range n.children {
			all(c)
		}
	}
	switch n.kind {
	case "import_statement":
		all(n)
		return
	case "for_in_statement":
		for _, c := range n.children {
			if c.kind == "of" || c.kind == "in" {
				break
			}
			all(c)
		}
	case "catch_clause":
		for _, c := range n.children {
			if c.kind != "statement_block" {
				all(c)
			}
		}
	case "variable_declarator", "class_declaration", "function_declaration", "generator_function_declaration":
		all(n.name)
	case "assignment_expression":
		if n.left != nil && n.left.kind != "member_expression" {
			all(n.left)
		}
	}
	if jsFunctionNode(n.kind) {
		return // its locals are not visible to another declaration
	}
	for _, c := range n.children {
		f.bindOutside(c)
	}
}

func jsFunctionNode(kind string) bool {
	switch kind {
	case "arrow_function", "function_expression", "generator_function", "function_declaration",
		"generator_function_declaration", "method_definition":
		return true
	}
	return false
}
