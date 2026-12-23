package extractor

import (
	"cmp"
	"context"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// What a ScriptCallable name is bound to.
const (
	ScriptFunction = "function"
	ScriptAccessor = "accessor"
	ScriptOpaque   = "opaque"
)

// Why the written parameters of a script callable cannot be trusted.
const (
	ScriptParametersOverload  = "overload"
	ScriptParametersDuplicate = "duplicate-name"
	ScriptParametersRebound   = "rebound"
	ScriptParametersDecorator = "decorator"
	ScriptParametersUnread    = "unread-form"
	ScriptParametersRepeated  = "duplicate-parameter"
	ScriptComputedName        = "computed-name"
)

// ScriptParameter is one written parameter. A destructured parameter has no
// Name. Pattern, Default and Annotation are normalized source text for
// comparison and must never be printed.
type ScriptParameter struct {
	Name       string
	Line       int
	Rest       bool
	Optional   bool
	Pattern    string
	Default    string
	Annotation string
}

// Required reports a parameter the signature asks a caller to pass.
func (p ScriptParameter) Required() bool { return !p.Rest && !p.Optional && p.Default == "" }

// ScriptCallable is a module or namespace function, a const bound function or
// a class member, named by its namespace and class path. Form says what the
// name is bound to. Unknown says why the parameters cannot be trusted.
type ScriptCallable struct {
	Name   string
	Line   int
	Form   string
	Static bool
	// Extends and Decorated describe a class row.
	Extends    bool
	Decorated  bool
	Unknown    string
	Parameters []ScriptParameter
}

type scriptNode struct {
	kind     string
	n        tsengine.Node
	children []*scriptNode
}

func (s *scriptNode) child(kinds ...string) *scriptNode {
	for _, c := range s.children {
		if slices.Contains(kinds, c.kind) {
			return c
		}
	}
	return nil
}

// after returns the first node that follows the token, comments skipped.
func (s *scriptNode) after(token string) *scriptNode {
	seen := false
	for _, c := range s.children {
		if seen && c.kind != "comment" {
			return c
		}
		seen = seen || c.kind == token
	}
	return nil
}

type scriptReader struct {
	src      []byte
	rows     map[string]ScriptCallable
	assigned map[string]bool
	signed   map[string]bool
	computed bool
}

// ReadScriptParameters lists the callables of one JavaScript or TypeScript
// file, sorted by name. The suffix of name selects the grammar. Functions
// nested in a function or a block are not listed. computed reports a member
// whose name is not a plain name. A non-empty reason means the file was not
// read.
func ReadScriptParameters(ctx context.Context, name string, src []byte) (out []ScriptCallable, computed bool, reason string) {
	if _, reason := ScanScriptLexical(ctx, name, src); reason != "" {
		return nil, false, reason
	}
	grammar, entry := "javascript", "tree_sitter_javascript"
	switch path.Ext(name) {
	case ".ts", ".mts", ".cts":
		grammar, entry = "typescript", "tree_sitter_typescript"
	case ".tsx":
		grammar, entry = "typescript", "tree_sitter_tsx"
	}
	lease, err := tsengine.AcquireParser(ctx, "script-parameters-"+entry, grammar, entry)
	if err != nil {
		return nil, false, ScriptUnreadable
	}
	defer lease.Release()
	parser := lease.Parser()
	query, ok := parser.Cached("script-parameters").(*tsengine.Query)
	if !ok {
		if query, err = parser.CompileQuery("_ @node"); err != nil {
			return nil, false, ScriptUnreadable
		}
		query.CaptureNodeTypes()
		parser.SetCached("script-parameters", query)
	}
	tree, err := parser.Parse(src)
	if err != nil {
		lease.Discard()
		return nil, false, scriptFailure(err)
	}
	defer tree.Close()
	matches, err := query.Run(tree)
	if err != nil {
		return nil, false, scriptFailure(err)
	}
	var nodes []*scriptNode
	for _, m := range matches {
		for _, c := range m.Captures {
			if c.Node.EndByte > c.Node.StartByte {
				nodes = append(nodes, &scriptNode{kind: c.Type, n: c.Node})
			}
		}
	}
	// Matches arrive outermost first, so a stable sort keeps a parent ahead
	// of a child with the same span.
	slices.SortStableFunc(nodes, func(a, b *scriptNode) int {
		return cmp.Or(cmp.Compare(a.n.StartByte, b.n.StartByte), cmp.Compare(b.n.EndByte, a.n.EndByte))
	})
	if len(nodes) == 0 {
		return []ScriptCallable{}, false, ""
	}
	r := &scriptReader{src: src, rows: map[string]ScriptCallable{}, assigned: map[string]bool{}, signed: map[string]bool{}}
	open := nodes[:1:1]
	for _, n := range nodes[1:] {
		for len(open) > 1 && open[len(open)-1].n.EndByte < n.n.EndByte {
			open = open[:len(open)-1]
		}
		parent := open[len(open)-1]
		parent.children = append(parent.children, n)
		open = append(open, n)
		// The first child of an assignment is its target.
		if strings.HasSuffix(parent.kind, "assignment_expression") && len(parent.children) == 1 && n.kind == "identifier" {
			r.assigned[r.text(n)] = true
		}
	}
	r.statements(nodes[0], "")
	out = make([]ScriptCallable, 0, len(r.rows))
	for name, row := range r.rows {
		if r.assigned[name] && row.Form == ScriptFunction {
			row.Unknown = ScriptParametersRebound
		}
		out = append(out, row)
	}
	slices.SortFunc(out, func(a, b ScriptCallable) int { return cmp.Compare(a.Name, b.Name) })
	return out, r.computed, ""
}

func (r *scriptReader) text(s *scriptNode) string { return s.n.Text(r.src) }

// add records a row. A second row of one name makes the name unknown, except
// for the two halves of an accessor.
func (r *scriptReader) add(row ScriptCallable, signature bool) {
	previous, ok := r.rows[row.Name]
	if !ok {
		r.rows[row.Name] = row
		return
	}
	if previous.Form == ScriptAccessor && row.Form == ScriptAccessor {
		return
	}
	reason := ScriptParametersDuplicate
	if signature || previous.Unknown == ScriptParametersOverload || r.signed[row.Name] {
		reason = ScriptParametersOverload
	}
	previous.Unknown, previous.Form = reason, ScriptFunction
	r.rows[row.Name] = previous
}

func (r *scriptReader) statements(block *scriptNode, prefix string) {
	var decorated bool
	for _, s := range block.children {
		switch s.kind {
		case "decorator":
			decorated = true
		case "export_statement":
			d := s.after("default")
			if d == nil {
				if v := s.after("="); v != nil {
					r.value("module.exports", v, v)
					continue
				}
				r.statements(s, prefix)
				continue
			}
			switch d.kind {
			case "function_declaration", "generator_function_declaration", "function_signature",
				"class_declaration", "abstract_class_declaration", "interface_declaration", "decorator":
				r.statements(s, prefix)
			case "arrow_function", "function_expression", "generator_function", "function":
				r.function(prefix+"default", d, d, "")
			case "class":
				r.class(prefix+"default", d, s.child("decorator") != nil)
			default:
				r.value(prefix+"default", d, d)
			}
		case "ambient_declaration", "expression_statement":
			if a := s.child("assignment_expression"); a != nil && s.kind == "expression_statement" {
				r.assignment(a, prefix)
				continue
			}
			r.statements(s, prefix)
		case "internal_module", "module":
			name, body := s.child("identifier", "nested_identifier"), s.child("statement_block")
			if name == nil {
				r.computed = true
			} else if body != nil {
				r.statements(body, prefix+strings.Join(r.identifiers(name), ".")+".")
			}
		case "function_declaration", "generator_function_declaration", "function_signature":
			if name := s.child("identifier"); name != nil {
				r.function(prefix+r.text(name), name, s, "")
			}
		case "class_declaration", "abstract_class_declaration":
			if name := s.child("type_identifier", "identifier"); name != nil {
				r.class(prefix+r.text(name), s, decorated || s.child("decorator") != nil)
			}
		case "lexical_declaration", "variable_declaration":
			for _, d := range s.children {
				if d.kind == "variable_declarator" {
					r.binding(d, prefix, s.child("const") != nil)
				}
			}
		}
	}
}

func (r *scriptReader) binding(d *scriptNode, prefix string, constant bool) {
	name, value := d.child("identifier"), d.after("=")
	if name == nil || value == nil || d.children[0] != name {
		return
	}
	full := prefix + r.text(name)
	switch value.kind {
	case "arrow_function", "function_expression", "generator_function", "function":
		reason := ""
		if !constant {
			reason = ScriptParametersRebound
		}
		r.function(full, name, value, reason)
	case "class":
		r.class(full, value, value.child("decorator") != nil)
	default:
		r.value(full, name, value)
	}
}

// value records a name bound to something that is not plainly a function. A
// value that holds a function anywhere is an unread function, so that a
// wrapper or an object never reads as no change.
func (r *scriptReader) value(name string, at, value *scriptNode) {
	form := ScriptOpaque
	if holdsFunction(value) {
		form = ScriptFunction
	}
	r.add(ScriptCallable{Name: name, Line: at.n.Line(), Form: form, Unknown: ScriptParametersUnread}, false)
	if value.kind == "object" {
		r.object(value, name+".")
	}
}

func holdsFunction(s *scriptNode) bool {
	switch s.kind {
	case "arrow_function", "function_expression", "generator_function", "method_definition":
		return true
	case "function":
		// The keyword token has no children.
		if len(s.children) != 0 {
			return true
		}
	}
	return slices.ContainsFunc(s.children, holdsFunction)
}

func (r *scriptReader) identifiers(s *scriptNode) []string {
	if s.kind == "identifier" || s.kind == "property_identifier" {
		return []string{r.text(s)}
	}
	var out []string
	for _, c := range s.children {
		out = append(out, r.identifiers(c)...)
	}
	return out
}

// object lists the functions written in an object literal as unread.
func (r *scriptReader) object(value *scriptNode, prefix string) {
	for _, m := range value.children {
		var name *scriptNode
		switch m.kind {
		case "method_definition":
			name = m.child("property_identifier")
		case "pair":
			if m.child("arrow_function", "function_expression", "generator_function", "function") != nil {
				name = m.child("property_identifier")
			}
		}
		if name != nil {
			r.add(ScriptCallable{Name: prefix + r.text(name), Line: name.n.Line(), Form: ScriptFunction, Unknown: ScriptParametersUnread}, false)
		}
	}
}

// assignment records a function assigned to a member, as CommonJS exports and
// prototype methods are written. Its parameters are not compared.
func (r *scriptReader) assignment(a *scriptNode, prefix string) {
	var targets []*scriptNode
	value := a
	for value != nil && value.kind == "assignment_expression" && len(value.children) != 0 {
		targets = append(targets, value.children[0])
		value = value.after("=")
	}
	if value == nil {
		return
	}
	seen := map[string]bool{}
	for _, left := range targets {
		var name string
		switch left.kind {
		case "identifier":
			switch {
			case r.text(left) == "exports":
				name = "module.exports"
			case holdsFunction(value):
				name = r.text(left)
			default:
				continue
			}
		case "member_expression":
			name = r.member(left)
		}
		if name == "" {
			r.computed = r.computed || holdsFunction(value)
			continue
		}
		full := prefix + name
		if seen[full] {
			continue
		}
		seen[full] = true
		if value.kind == "object" {
			r.value(full, left, value)
			continue
		}
		r.add(ScriptCallable{Name: full, Line: left.n.Line(), Form: ScriptFunction, Unknown: ScriptParametersUnread}, false)
	}
}

// member names a chain of plain member accesses, without prototype.
func (r *scriptReader) member(left *scriptNode) string {
	var parts []string
	for n := left; ; {
		property := n.child("property_identifier")
		if property == nil {
			return ""
		}
		if p := r.text(property); p != "prototype" {
			parts = append(parts, p)
		}
		if next := n.child("member_expression"); next != nil {
			n = next
			continue
		}
		root := n.child("identifier")
		if root == nil {
			return ""
		}
		parts = append(parts, r.text(root))
		break
	}
	slices.Reverse(parts)
	return strings.Join(parts, ".")
}

func (r *scriptReader) class(name string, class *scriptNode, decorated bool) {
	heritage := class.child("class_heritage")
	r.add(ScriptCallable{Name: name, Line: class.n.Line(), Form: ScriptOpaque, Unknown: ScriptParametersUnread,
		Extends: heritage != nil && heritage.child("extends", "extends_clause") != nil, Decorated: decorated}, false)
	body := class.child("class_body")
	if body == nil {
		return
	}
	pending := false
	for _, m := range body.children {
		switch m.kind {
		case "decorator":
			pending = true
			continue
		case "comment":
			continue
		case "method_definition", "method_signature", "abstract_method_signature", "public_field_definition", "field_definition":
		default:
			pending = false
			continue
		}
		reason := ""
		if decorated || pending || m.child("decorator") != nil {
			reason = ScriptParametersDecorator
		}
		pending = false
		key := m.child("property_identifier", "private_property_identifier")
		if key == nil {
			r.computed = r.computed || m.child("computed_property_name", "string", "number") != nil
			continue
		}
		full, static := name+"."+r.text(key), m.child("static", "static get") != nil
		if m.kind == "public_field_definition" || m.kind == "field_definition" {
			value := m.after("=")
			switch {
			case value != nil && (value.kind == "arrow_function" || value.kind == "function_expression" || value.kind == "generator_function"):
				r.function(full, key, value, reason)
			case value != nil:
				r.value(full, key, value)
			default:
				r.add(ScriptCallable{Name: full, Line: key.n.Line(), Form: ScriptOpaque, Unknown: ScriptParametersUnread}, false)
			}
			continue
		}
		if m.child("get", "set", "static get") != nil {
			r.add(ScriptCallable{Name: full, Line: key.n.Line(), Form: ScriptAccessor, Static: static, Unknown: ScriptAccessor}, false)
			continue
		}
		r.callable(ScriptCallable{Name: full, Line: key.n.Line(), Form: ScriptFunction, Static: static, Unknown: reason}, m)
	}
}

func (r *scriptReader) function(name string, at, f *scriptNode, reason string) {
	r.callable(ScriptCallable{Name: name, Line: at.n.Line(), Form: ScriptFunction, Unknown: reason}, f)
}

func (r *scriptReader) callable(row ScriptCallable, f *scriptNode) {
	signature := strings.HasSuffix(f.kind, "_signature")
	if list := f.child("formal_parameters"); list != nil {
		row.Parameters = r.parameters(list)
	} else if f.kind == "arrow_function" {
		for _, c := range f.children {
			if c.kind == "=>" {
				break
			}
			if c.kind == "identifier" {
				row.Parameters = []ScriptParameter{{Name: r.text(c), Line: c.n.Line()}}
			}
		}
	}
	seen := map[string]bool{}
	for _, p := range row.Parameters {
		if p.Name != "" && seen[p.Name] {
			row.Unknown = ScriptParametersRepeated
		}
		seen[p.Name] = true
	}
	if signature {
		r.signed[row.Name] = true
	}
	r.add(row, signature)
}

func (r *scriptReader) parameters(list *scriptNode) []ScriptParameter {
	var out []ScriptParameter
	for _, c := range list.children {
		p := ScriptParameter{Line: c.n.Line()}
		pattern := c
		switch c.kind {
		case "(", ")", ",", "comment", "decorator":
			continue
		case "required_parameter", "optional_parameter":
			p.Optional = c.kind == "optional_parameter"
			pattern = c.child("identifier", "this", "rest_pattern", "object_pattern", "array_pattern")
			if a := c.child("type_annotation"); a != nil {
				p.Annotation = r.normalize(a)
			}
			if v := c.after("="); v != nil {
				p.Default = r.normalize(v)
			}
		case "assignment_pattern":
			pattern = c.child("identifier", "object_pattern", "array_pattern")
			if v := c.after("="); v != nil {
				p.Default = r.normalize(v)
			}
		}
		if pattern != nil && pattern.kind == "this" {
			// A this parameter takes no argument.
			continue
		}
		if pattern != nil && pattern.kind == "rest_pattern" {
			p.Rest = true
			pattern = pattern.child("identifier", "object_pattern", "array_pattern")
		}
		switch {
		case pattern == nil:
			p.Pattern = r.normalize(c)
		case pattern.kind == "identifier" || pattern.kind == "undefined":
			p.Name = r.text(pattern)
		default:
			p.Pattern = r.normalize(pattern)
		}
		out = append(out, p)
	}
	return out
}

// normalize joins the tokens of a node with single spaces. It drops comments
// and a comma before a closing bracket, and writes quotes one way.
func (r *scriptReader) normalize(s *scriptNode) string {
	var tokens []string
	var walk func(*scriptNode)
	walk = func(n *scriptNode) {
		switch {
		case n.kind == "comment":
		case n.kind == "string" || n.kind == "template_string":
			text := r.text(n)
			if n.kind == "string" && len(text) > 1 && !strings.ContainsAny(text[1:len(text)-1], "'\"\\") {
				text = "'" + text[1:len(text)-1] + "'"
			}
			tokens = append(tokens, text)
		case len(n.children) == 0:
			text := r.text(n)
			if (text == ")" || text == "]" || text == "}") && len(tokens) > 0 && tokens[len(tokens)-1] == "," {
				tokens = tokens[:len(tokens)-1]
			}
			tokens = append(tokens, text)
		default:
			for _, c := range n.children {
				walk(c)
			}
		}
	}
	walk(s)
	return strings.Join(tokens, " ")
}
