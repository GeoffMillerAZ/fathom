package extractor

import (
	"bytes"
	"cmp"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// The declarations whose names are read here: one whose name is a pattern, at
// module scope, exported (in a namespace too) or ambient, and a using
// declaration. Hoisted vars are added to them. A grammar without a form skips it.
var patternDeclarations = func() (out []string) {
	for _, declaration := range []string{
		`(lexical_declaration (variable_declarator name: (_) @kid))`,
		`(variable_declaration (variable_declarator name: (_) @kid))`,
	} {
		out = append(out,
			`(program `+declaration+`)`,
			`(export_statement `+declaration+`)`,
			`(program (ambient_declaration `+declaration+`))`,
			`(export_statement (ambient_declaration `+declaration+`))`)
	}
	// The tags queries read no using declaration, so its bare name is read here.
	return append(out, `(program (using_declaration (variable_declarator name: (_) @using)))`)
}()

// Each step from a pattern to what it binds through. A computed key and a
// default value are no step, so they bind nothing.
var patternSteps = []string{
	`(object_pattern (_) @kid) @parent`,
	`(array_pattern (_) @kid) @parent`,
	`(rest_pattern (_) @kid) @parent`,
	`(pair_pattern value: (_) @kid) @parent`,
	`(assignment_pattern left: (_) @kid) @parent`,
	`(object_assignment_pattern left: (_) @kid) @parent`,
}

const unreadPattern = "a declaration binds through a pattern form that was not read"

const unreadStatement = "a declaration was read as an expression, so its names are not listed"

const unreadNamespace = "a namespace declaration's name was not read"

// Every var, the ones a definition is read for, and what keeps a var from the
// module's scope. A grammar without a node skips it.
var hoistedVars = []string{
	`(variable_declaration (variable_declarator name: (_) @kid)) @var`,
	`(for_in_statement "var" @var left: (_) @kid)`,
	`(program (variable_declaration) @direct)`,
	`(export_statement (variable_declaration) @direct)`,
	`(ambient_declaration (variable_declaration) @direct)`,
	`(function_declaration) @scope`,
	`(generator_function_declaration) @scope`,
	`(function_expression) @scope`,
	`(generator_function) @scope`,
	`(arrow_function) @scope`,
	`(method_definition) @scope`,
	`(class_static_block) @scope`,
	`(internal_module) @scope`,
	`(module) @scope`,
	`(ambient_declaration (statement_block) @scope)`,
}

// hoistedPatterns are what the vars of the module's scope that are not direct
// statements bind through, in source order.
func hoistedPatterns(p *tsengine.Parser, tree *tsengine.Tree) ([]patternNode, error) {
	matches, err := typedMatches(p, tree, "script-hoisted", hoistedVars)
	if err != nil {
		return nil, err
	}
	direct := map[uint32]bool{}
	type hoisted struct {
		at   tsengine.Node
		root patternNode
	}
	var vars []hoisted
	var scopes []tsengine.Node
	for _, m := range matches {
		var v hoisted
		for _, c := range m.Captures {
			switch c.Name {
			case "var":
				v.at = c.Node
			case "kid":
				v.root = patternNode{c.Node, c.Type}
			case "direct":
				direct[c.Node.StartByte] = true
			case "scope":
				scopes = append(scopes, c.Node)
			}
		}
		if v.root.kind != "" {
			vars = append(vars, v)
		}
	}
	// Scopes nest, so the furthest end of those begun before a var tells
	// whether one of them holds it.
	byStart := func(a, b tsengine.Node) int { return cmp.Compare(a.StartByte, b.StartByte) }
	slices.SortFunc(vars, func(a, b hoisted) int { return cmp.Compare(a.root.at.StartByte, b.root.at.StartByte) })
	slices.SortFunc(scopes, byStart)
	var end uint32
	next := 0
	var out []patternNode
	for _, v := range vars {
		for ; next < len(scopes) && scopes[next].StartByte <= v.at.StartByte; next++ {
			end = max(end, scopes[next].EndByte)
		}
		if !direct[v.at.StartByte] && v.at.StartByte >= end {
			out = append(out, v.root)
		}
	}
	return out, nil
}

// What the grammar gives for a declaration it did not read: a `let` cut from its
// names by a comment, and a `using` the grammar has no rule for.
var misreadStatements = []string{
	`(program (expression_statement (identifier) @let))`,
	`(program (expression_statement) @using)`,
}

var usingStart = regexp.MustCompile(`^(await\s+)?using\s+[\p{L}_$]`)

// The declarations that bind a namespace's name. A string names a module, not
// a binding.
var namespaceDeclarations = []string{
	`(internal_module name: (identifier) @name) @def`,
	`(internal_module name: (nested_identifier) @name) @def`,
	`(module name: (identifier) @name) @def`,
	`(module name: (nested_identifier) @name) @def`,
}

var namespaceSegment = regexp.MustCompile(`^[\p{L}\p{Nl}_$][\p{L}\p{Mn}\p{Mc}\p{Nd}\p{Nl}\p{Pc}$\x{200C}\x{200D}]*$`)

// scriptNamespaceNames are the definitions of namespace names, one for each
// part of a dotted name. unread is the reason when a part was not read.
func scriptNamespaceNames(p *tsengine.Parser, tree *tsengine.Tree, src []byte, kind tsDefKind) (out []*tsDef, unread string, err error) {
	rows, err := captureRows(p, tree, "script-namespaces", namespaceDeclarations)
	if err != nil {
		return nil, "", err
	}
	for _, row := range rows {
		def, name := row["def"], row["name"]
		at := name.StartByte
		for i, part := range strings.Split(name.Text(src), ".") {
			segment := strings.TrimSpace(part)
			start := at + uint32(strings.Index(part, segment))
			at += uint32(len(part)) + 1
			if !namespaceSegment.MatchString(segment) {
				unread = unreadNamespace
				continue
			}
			line := name.Line() + bytes.Count(src[name.StartByte:start], []byte("\n"))
			defLine := def.Line()
			if i > 0 {
				defLine = line
			}
			out = append(out, &tsDef{
				kind: kind.Kind, name: segment, qualName: segment, start: def.StartByte, end: def.EndByte,
				line: line, defLine: defLine, nameStart: start, parent: -1,
			})
		}
	}
	return out, unread, nil
}

// scriptUnread is why the file was not read whole.
func scriptUnread(p *tsengine.Parser, tree *tsengine.Tree, src []byte) (string, error) {
	statements, err := captureRows(p, tree, "script-misread", misreadStatements)
	if err != nil {
		return "", err
	}
	for _, row := range statements {
		if n, ok := row["let"]; ok && n.Text(src) == "let" {
			return unreadStatement, nil
		}
		if n, ok := row["using"]; ok && usingStart.MatchString(n.Text(src)) {
			return unreadStatement, nil
		}
	}
	return "", nil
}

type patternNode struct {
	at   tsengine.Node
	kind string
}

// patternKids is the steps of one tree, by the parent's byte range.
type patternKids map[[2]uint32][]patternNode

// patternBoundNames are the identifiers node binds, in source order. unread is
// the reason when a part of it has a form this reader does not know.
func patternBoundNames(kids patternKids, node patternNode) (names []tsengine.Node, unread string) {
	switch node.kind {
	case "identifier", "shorthand_property_identifier_pattern", "undefined":
		return []tsengine.Node{node.at}, ""
	case "comment":
		return nil, ""
	case "object_pattern", "array_pattern", "rest_pattern", "pair_pattern", "assignment_pattern", "object_assignment_pattern":
	default:
		return nil, unreadPattern
	}
	for _, kid := range kids[[2]uint32{node.at.StartByte, node.at.EndByte}] {
		bound, why := patternBoundNames(kids, kid)
		names = append(names, bound...)
		if unread == "" {
			unread = why
		}
	}
	return names, unread
}

// typedMatches runs each pattern the grammar accepts, with node types.
func typedMatches(p *tsengine.Parser, tree *tsengine.Tree, key string, patterns []string) ([]tsengine.Match, error) {
	queries, ok := p.Cached(key).([]*tsengine.Query)
	if !ok {
		for _, pattern := range patterns {
			if q, err := p.CompileQuery(pattern); err == nil {
				q.CaptureNodeTypes()
				queries = append(queries, q)
			}
		}
		p.SetCached(key, queries)
	}
	var out []tsengine.Match
	for _, q := range queries {
		matches, err := q.Run(tree)
		if err != nil {
			return nil, err
		}
		out = append(out, matches...)
	}
	return out, nil
}

// scriptPatternNames are the definitions of the names that module-level
// declarations bind through a pattern, each its own node.
func scriptPatternNames(p *tsengine.Parser, tree *tsengine.Tree, src []byte, kind tsDefKind) ([]*tsDef, string, error) {
	declared, err := typedMatches(p, tree, "script-pattern-declarations", patternDeclarations)
	if err != nil {
		return nil, "", err
	}
	var roots []patternNode
	for _, m := range declared {
		for _, c := range m.Captures {
			if c.Type != "identifier" || c.Name == "using" {
				roots = append(roots, patternNode{c.Node, c.Type})
			}
		}
	}
	hoisted, err := hoistedPatterns(p, tree)
	if err != nil {
		return nil, "", err
	}
	roots = append(roots, hoisted...)
	unread, err := scriptUnread(p, tree, src)
	if err != nil || len(roots) == 0 {
		return nil, unread, err
	}
	steps, err := typedMatches(p, tree, "script-pattern-steps", patternSteps)
	if err != nil {
		return nil, "", err
	}
	kids := patternKids{}
	for _, m := range steps {
		var parent tsengine.Node
		var kid patternNode
		for _, c := range m.Captures {
			if c.Name == "parent" {
				parent = c.Node
			} else {
				kid = patternNode{c.Node, c.Type}
			}
		}
		at := [2]uint32{parent.StartByte, parent.EndByte}
		kids[at] = append(kids[at], kid)
	}
	var out []*tsDef
	for _, root := range roots {
		names, why := patternBoundNames(kids, root)
		if unread == "" {
			unread = why
		}
		for _, n := range names {
			out = append(out, &tsDef{
				kind: kind.Kind, container: kind.Container, callable: kind.Callable, signed: kind.Signed,
				name: n.Text(src), start: n.StartByte, end: n.EndByte,
				line: n.Line(), defLine: n.Line(), nameStart: n.StartByte, parent: -1,
			})
		}
	}
	return out, unread, nil
}
