package extractor

import (
	"cmp"
	"regexp"
	"slices"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// The declarations whose names are read here: one whose name is a pattern, at
// module scope, exported (in a namespace too) or ambient, and a using
// declaration. A grammar without a form skips it.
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

const unlistedNamespace = "a namespace declaration's name is not listed"

// A var in a block or a loop head binds a module name, and no definition names
// it (a binding in a block is none, LB-F382).
const unlistedHoisted = "a var inside a block or a loop head binds a module name that is not listed"

// Every var, the ones a definition is read for, and what keeps a var from the
// module's scope. A grammar without a node skips it.
var hoistedVars = []string{
	`(variable_declaration) @var`,
	`(for_in_statement "var" @var)`,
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

// hiddenVar reports a var of the module's scope that is not a direct statement.
func hiddenVar(p *tsengine.Parser, tree *tsengine.Tree) (bool, error) {
	rows, err := captureRows(p, tree, "script-hoisted", hoistedVars)
	if err != nil {
		return false, err
	}
	direct := map[uint32]bool{}
	var vars, scopes []tsengine.Node
	for _, row := range rows {
		if n, ok := row["var"]; ok {
			vars = append(vars, n)
		} else if n, ok := row["direct"]; ok {
			direct[n.StartByte] = true
		} else {
			scopes = append(scopes, row["scope"])
		}
	}
	// Scopes nest, so the furthest end of those begun before a var tells
	// whether one of them holds it.
	byStart := func(a, b tsengine.Node) int { return cmp.Compare(a.StartByte, b.StartByte) }
	slices.SortFunc(vars, byStart)
	slices.SortFunc(scopes, byStart)
	var end uint32
	next := 0
	for _, v := range vars {
		for ; next < len(scopes) && scopes[next].StartByte <= v.StartByte; next++ {
			end = max(end, scopes[next].EndByte)
		}
		if !direct[v.StartByte] && v.StartByte >= end {
			return true, nil
		}
	}
	return false, nil
}

// What the grammar gives for a declaration it did not read: a `let` cut from its
// names by a comment, and a `using` the grammar has no rule for.
var misreadStatements = []string{
	`(program (expression_statement (identifier) @let))`,
	`(program (expression_statement) @using)`,
}

var usingStart = regexp.MustCompile(`^(await\s+)?using\s+[\p{L}_$]`)

// A namespace binds its name, and no definition names it.
var namespaceDeclarations = []string{
	`(internal_module name: (_) @name)`,
	`(module name: (identifier) @name)`,
	`(module name: (nested_identifier) @name)`,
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

// scriptUnlisted is why a name the file declares is in no definition though the
// file was read whole. One loop variable must not make the whole file uncertain.
func scriptUnlisted(p *tsengine.Parser, tree *tsengine.Tree) (why []string, err error) {
	hidden, err := hiddenVar(p, tree)
	if err != nil {
		return nil, err
	}
	if hidden {
		why = append(why, unlistedHoisted)
	}
	namespaces, err := captureRows(p, tree, "script-namespaces", namespaceDeclarations)
	if len(namespaces) > 0 {
		why = append(why, unlistedNamespace)
	}
	return why, err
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
