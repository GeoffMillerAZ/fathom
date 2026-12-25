package extractor

import (
	"bytes"
	"cmp"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// An object literal bound at module scope: a variable, the default export or
// an assignment.
var objectBindings = []string{
	`(program (lexical_declaration (variable_declarator name: (identifier) @name value: %)))`,
	`(program (variable_declaration (variable_declarator name: (identifier) @name value: %)))`,
	`(program (export_statement (lexical_declaration (variable_declarator name: (identifier) @name value: %))))`,
	`(program (export_statement value: % @default))`,
	`(program (expression_statement (assignment_expression left: (identifier) @target right: %)))`,
	`(program (expression_statement (assignment_expression left: (member_expression object: (_) @base property: (property_identifier) @property) right: %)))`,
	`(program (expression_statement (assignment_expression left: (member_expression object: (identifier) @target property: (property_identifier) @prototype) right: %)))`,
	`(program (expression_statement (assignment_expression left: (member_expression object: (member_expression property: (property_identifier) @target) property: (property_identifier) @prototype) right: %)))`,
}

// The ways the literal is written. A grammar without a form skips it.
var objectForms = []string{
	`(object) @object`, `(as_expression (object) @object)`,
	`(satisfies_expression (object) @object)`, `(parenthesized_expression (object) @object)`,
}

var objectMembers = []string{
	`(object (method_definition name: (property_identifier) @name body: (_) @body) @def) @object`,
	`(object (pair key: (property_identifier) @name value: [(arrow_function body: (_) @body) (function_expression body: (_) @body) (generator_function body: (_) @body)]) @def) @object`,
}

// scriptObjectMethods are the methods of the object literals bound at module
// scope, named by their binding. A computed or quoted key names none.
func scriptObjectMethods(p *tsengine.Parser, tree *tsengine.Tree, src []byte, kind tsDefKind) ([]*tsDef, error) {
	var bindings []string
	for _, binding := range objectBindings {
		for _, form := range objectForms {
			bindings = append(bindings, strings.Replace(binding, "%", form, 1))
		}
	}
	bound, err := captureRows(p, tree, "script-object-bindings", bindings)
	if err != nil {
		return nil, err
	}
	owners := map[uint32]string{}
	for _, row := range bound {
		owner, ok := objectOwner(row, src)
		if !ok {
			continue
		}
		owners[row["object"].StartByte] = owner
	}
	if len(owners) == 0 {
		return nil, nil
	}
	members, err := captureRows(p, tree, "script-object-members", objectMembers)
	if err != nil {
		return nil, err
	}
	var out []*tsDef
	for _, row := range members {
		owner, ok := owners[row["object"].StartByte]
		if !ok {
			continue
		}
		def, name, body := row["def"], row["name"], row["body"]
		out = append(out, &tsDef{
			kind: kind.Kind, callable: true, member: true, name: owner + name.Text(src),
			start: def.StartByte, end: def.EndByte, line: name.Line(), defLine: def.Line(),
			nameStart: name.StartByte, bodyStart: body.StartByte, hasBody: true, parent: -1,
		})
	}
	return out, nil
}

// A module-scope assignment of a function or class to a member. The first
// pattern is read only for module.exports.
var assignedValues = func() (out []string) {
	for _, object := range []string{`(identifier) @base`, `(member_expression)`} {
		for _, value := range []string{
			`(arrow_function body: (_) @body)`,
			`(function_expression name: (_)? @own body: (_) @body)`,
			`(generator_function name: (_)? @own body: (_) @body)`,
			`(class name: (_)? @own body: (_) @body) @class`,
		} {
			out = append(out, `(program (expression_statement (assignment_expression left: (member_expression object: `+
				object+` property: (property_identifier) @property) right: `+value+`) @def))`)
		}
	}
	return out
}()

// scriptAssignments are the definitions no tags query names: a function or
// class assigned to module.exports, named by its own name or "default", and
// one assigned to a longer member path, named by the last property. An
// assignment the tags queries define (have) is left to them.
func scriptAssignments(p *tsengine.Parser, tree *tsengine.Tree, src []byte, kinds map[string]tsDefKind, have []*tsDef) ([]*tsDef, error) {
	rows, err := captureRows(p, tree, "script-assignments", assignedValues)
	if err != nil {
		return nil, err
	}
	defined := map[[2]uint32]bool{}
	for _, d := range have {
		defined[[2]uint32{d.start, d.end}] = true
	}
	var out []*tsDef
	for _, row := range rows {
		def, property, body := row["def"], row["property"], row["body"]
		if defined[[2]uint32{def.StartByte, def.EndByte}] {
			continue
		}
		at, name := property, property.Text(src)
		if base, ok := row["base"]; ok {
			if base.Text(src) != "module" || name != "exports" {
				continue
			}
			if own, ok := row["own"]; ok {
				at, name = own, own.Text(src)
			} else {
				name = "default"
			}
		}
		kind := kinds["function"]
		if _, ok := row["class"]; ok {
			kind = kinds["class"]
		}
		out = append(out, &tsDef{
			kind: kind.Kind, container: kind.Container, callable: kind.Callable, signed: kind.Signed, name: name,
			start: def.StartByte, end: def.EndByte, line: at.Line(), defLine: def.Line(),
			nameStart: at.StartByte, bodyStart: body.StartByte, hasBody: true, parent: -1,
		})
	}
	return out, nil
}

// objectOwner is the name a binding gives its literal's methods. It is read
// only from an identifier or a property identifier, never from other source
// text, so a subscript target names none.
func objectOwner(row map[string]tsengine.Node, src []byte) (string, bool) {
	if name, ok := row["name"]; ok {
		return name.Text(src) + ".", true
	}
	if _, ok := row["default"]; ok {
		return "default.", true
	}
	if property, ok := row["property"]; ok {
		switch name := property.Text(src); {
		case name == "prototype":
			return "", false // the prototype patterns name these
		case name == "exports" && row["base"].Text(src) == "module":
			return "", true
		default:
			return name + ".", true
		}
	}
	target, ok := row["target"]
	if !ok {
		return "", false
	}
	if proto, ok := row["prototype"]; ok {
		return target.Text(src) + ".", proto.Text(src) == "prototype"
	}
	if name := target.Text(src); name != "exports" {
		return name + ".", true
	}
	return "", true
}

// captureRows runs each pattern the grammar accepts and gives every match as
// its captures by name.
func captureRows(p *tsengine.Parser, tree *tsengine.Tree, key string, patterns []string) ([]map[string]tsengine.Node, error) {
	queries, ok := p.Cached(key).([]*tsengine.Query)
	if !ok {
		for _, pattern := range patterns {
			if q, err := p.CompileQuery(pattern); err == nil {
				queries = append(queries, q)
			}
		}
		p.SetCached(key, queries)
	}
	var out []map[string]tsengine.Node
	for _, q := range queries {
		matches, err := q.Run(tree)
		if err != nil {
			return nil, err
		}
		for _, m := range matches {
			row := map[string]tsengine.Node{}
			for _, c := range m.Captures {
				row[c.Name] = c.Node
			}
			out = append(out, row)
		}
	}
	return out, nil
}

// startAtDecorator widens a node that begins after its definition's decorator.
func startAtDecorator(node *core.SourceRange, src []byte, lead tsengine.Node) *core.SourceRange {
	at := int(lead.StartByte)
	if node == nil || lead.EndByte == 0 || at >= node.StartByte {
		return node
	}
	wide := *node
	wide.StartByte, wide.Line, wide.Col = at, uint64(lead.Line()), uint64(at-bytes.LastIndexByte(src[:at], '\n'))
	return &wide
}

// What may stand between a decorator and the definition it decorates.
var decoratorGap = regexp.MustCompile(`^(\s|export|default|abstract|declare)*$`)

// decoratedLines moves a definition's line to its first decorator, so that the
// decorator is inside the symbol's range.
func decoratedLines(p *tsengine.Parser, tree *tsengine.Tree, src []byte, defs []*tsDef) error {
	rows, err := captureRows(p, tree, "script-decorators", []string{`(decorator) @decorator`})
	if err != nil || len(rows) == 0 {
		return err
	}
	decorators := make([]tsengine.Node, len(rows))
	for i, row := range rows {
		decorators[i] = row["decorator"]
	}
	slices.SortFunc(decorators, func(a, b tsengine.Node) int { return cmp.Compare(a.StartByte, b.StartByte) })
	for _, d := range defs {
		start := d.start
		// The decorators that start before the definition, nearest first. One
		// the definition's own node holds starts at or after it.
		i, _ := slices.BinarySearchFunc(decorators, start, func(n tsengine.Node, at uint32) int { return cmp.Compare(n.StartByte, at) })
		if i < len(decorators) && decorators[i].StartByte == start {
			d.line = min(d.line, decorators[i].Line())
		}
		for i--; i >= 0; i-- {
			dec := decorators[i]
			if dec.EndByte > start || !decoratorGap.Match(bytes.TrimSpace(signatureWithoutComments(src, d.comments, dec.EndByte, start))) {
				break
			}
			start, d.line, d.lead = dec.StartByte, min(d.line, dec.Line()), dec
		}
	}
	return nil
}
