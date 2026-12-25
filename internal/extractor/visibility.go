package extractor

import (
	"bytes"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// Visibility marks (LP2-40). They state what a declaration's own file says,
// never whether an outer declaration lets a caller reach it.
const (
	visPublic       = "public"
	visPrivate      = "private"
	visComputedAll  = "unknown:computed-all"
	visScriptFile   = "unknown:script-file"
	visSyntaxError  = "unknown:syntax-error"
	visNoExactNode  = "unknown:no-exact-node"
	visibilityError = "[(ERROR) (MISSING)] @invalid\n"
)

var visibilityQueries = map[string]string{
	"python": visibilityError + `
(function_definition) @function
(class_definition) @class
(module (expression_statement [(assignment) (augmented_assignment)] @top))
(assignment left: (identifier) @lhs right: (_) @rhs) @statement
(augmented_assignment left: (identifier) @lhs right: (_) @rhs) @statement
(assignment left: (subscript value: (identifier) @mutated))
(assignment left: (pattern_list (identifier) @mutated))
(delete_statement (subscript value: (identifier) @mutated))
(call function: (attribute object: (identifier) @mutated attribute: (identifier) @method))
(import_from_statement name: (dotted_name) @imported)
(aliased_import alias: (identifier) @imported)
`,
	"typescript": visibilityError + `
(export_statement) @export
(export_statement declaration: (_) @declaration)
(export_statement source: (_)) @reexport
(export_specifier name: (identifier) @listed)
(export_statement value: (identifier) @listed)
(export_statement "=" (identifier) @listed)
(program [(import_statement) (export_statement)] @module)
(statement_block) @block
(internal_module body: (statement_block) @namespace)
(module body: (statement_block) @namespace)
(ambient_declaration) @ambient
(class_body) @members
(interface_declaration body: (_) @members)
(object_type) @members
(_ (accessibility_modifier) @access) @owner
(_ name: (private_property_identifier)) @hash
`,
	"java": visibilityError + `
(block) @block
(constructor_body) @block
[(class_body) (enum_body)] @body
[(interface_body) (annotation_type_body)] @interface
(_ (modifiers "public")) @public
(_ (modifiers "protected")) @public
(_ (modifiers "private")) @hidden
`,
}

type visibilityFacts struct {
	dialect string
	src     []byte
	nodes   map[string][]tsengine.Node
	listed  map[string]bool
	// all is Python's literal __all__, nil when the file writes none.
	all      map[string]bool
	computed bool
}

// readVisibilityFacts returns nil when the tree could not be queried.
func readVisibilityFacts(p *tsengine.Parser, tree *tsengine.Tree, dialect string, src []byte) *visibilityFacts {
	text, ok := visibilityQueries[dialect]
	if !ok {
		return nil
	}
	q, ok := p.Cached(text).(*tsengine.Query)
	if !ok {
		var err error
		if q, err = p.CompileQuery(text); err != nil {
			return nil
		}
		p.SetCached(text, q)
	}
	matches, err := q.Run(tree)
	if err != nil {
		return nil
	}
	f := &visibilityFacts{dialect: dialect, src: src, nodes: map[string][]tsengine.Node{}, listed: map[string]bool{}}
	var writes []map[string]tsengine.Node
	for _, m := range matches {
		got := map[string]tsengine.Node{}
		for _, c := range m.Captures {
			got[c.Name] = c.Node
			f.nodes[c.Name] = append(f.nodes[c.Name], c.Node)
		}
		if n, ok := got["lhs"]; ok && n.Text(src) == "__all__" {
			writes = append(writes, got)
		}
		if n, ok := got["mutated"]; ok && n.Text(src) == "__all__" {
			method, called := got["method"]
			if !called || slices.Contains([]string{"append", "extend", "insert", "remove", "pop", "clear"}, method.Text(src)) {
				f.computed = true
			}
		}
		if n, ok := got["imported"]; ok && n.Text(src) == "__all__" {
			f.computed = true
		}
	}
	for _, n := range f.nodes["listed"] {
		if !within(n, f.nodes["reexport"]) {
			f.listed[n.Text(src)] = true
		}
	}
	f.readAll(writes)
	return f
}

// readAll reads __all__ from module-level literal writes: one "=" and then
// any "+=". Every other write makes it computed.
func (f *visibilityFacts) readAll(writes []map[string]tsengine.Node) {
	slices.SortFunc(writes, func(a, b map[string]tsengine.Node) int {
		return int(a["statement"].StartByte) - int(b["statement"].StartByte)
	})
	for _, w := range writes {
		st := w["statement"]
		top := slices.ContainsFunc(f.nodes["top"], func(n tsengine.Node) bool {
			return n.StartByte == st.StartByte && n.EndByte == st.EndByte
		})
		augmented := strings.HasPrefix(strings.TrimSpace(string(f.src[w["lhs"].EndByte:w["rhs"].StartByte])), "+=")
		names, ok := literalStrings(w["rhs"].Text(f.src))
		if !top || !ok || augmented && f.all == nil {
			f.computed = true
			return
		}
		if !augmented {
			f.all = map[string]bool{}
		}
		for _, name := range names {
			f.all[name] = true
		}
	}
}

// literalStrings reads a list or tuple display of plain string literals.
// An escape, a prefix other than u, a concatenation or a name is not one.
func literalStrings(s string) ([]string, bool) {
	if len(s) < 2 || !(s[0] == '[' && s[len(s)-1] == ']' || s[0] == '(' && s[len(s)-1] == ')') {
		return nil, false
	}
	s = s[1 : len(s)-1]
	var out []string
	separated := true
	skip := func() {
		for {
			s = strings.TrimLeft(s, " \t\r\n\f")
			if !strings.HasPrefix(s, "#") {
				return
			}
			end := strings.IndexByte(s, '\n')
			if end < 0 {
				end = len(s)
			}
			s = s[end:]
		}
	}
	for skip(); s != ""; skip() {
		if s[0] == ',' && !separated {
			separated, s = true, s[1:]
			continue
		}
		if s[0] == 'u' {
			s = s[1:]
		}
		if !separated || s == "" || s[0] != '"' && s[0] != '\'' {
			return nil, false
		}
		end := strings.IndexByte(s[1:], s[0])
		if end < 0 || strings.ContainsAny(s[1:1+end], "\\\n") {
			return nil, false
		}
		out = append(out, s[1:1+end])
		s, separated = s[end+2:], false
	}
	return out, true
}

func within(n tsengine.Node, outer []tsengine.Node) bool {
	_, ok := innermost(n.StartByte, n.EndByte, outer)
	return ok
}

// innermost is the smallest of nodes containing the range.
func innermost(start, end uint32, nodes []tsengine.Node) (best tsengine.Node, found bool) {
	for _, n := range nodes {
		if n.StartByte <= start && end <= n.EndByte && (!found || n.EndByte-n.StartByte < best.EndByte-best.StartByte) {
			best, found = n, true
		}
	}
	return best, found
}

// enclosing is innermost, without the range itself.
func enclosing(def *tsDef, nodes []tsengine.Node) (tsengine.Node, bool) {
	return innermost(def.start, def.end, slices.DeleteFunc(slices.Clone(nodes), func(n tsengine.Node) bool {
		return n.StartByte == def.start && n.EndByte == def.end
	}))
}

func (f *visibilityFacts) mark(def *tsDef) string {
	kind := string(def.kind)
	if def.titled || def.name == core.ModuleSymbolName || strings.HasSuffix(kind, "Import") || strings.HasSuffix(kind, "Package") {
		return ""
	}
	switch {
	case f == nil:
		return visNoExactNode
	case len(f.nodes["invalid"]) > 0:
		return visSyntaxError
	case f.dialect == "python":
		return f.python(def)
	case f.dialect == "java":
		return f.java(def)
	}
	return f.typescript(def)
}

func publicIf(ok bool) string {
	if ok {
		return visPublic
	}
	return visPrivate
}

func (f *visibilityFacts) python(def *tsDef) string {
	name := def.name
	byName := publicIf(!strings.HasPrefix(name, "_") || strings.HasPrefix(name, "__") && strings.HasSuffix(name, "__"))
	function, inFunction := enclosing(def, f.nodes["function"])
	class, inClass := enclosing(def, f.nodes["class"])
	if inFunction && (!inClass || function.StartByte > class.StartByte) {
		if strings.HasSuffix(string(def.kind), "Field") {
			return byName
		}
		return visPrivate
	}
	switch {
	case inClass:
		return byName
	case f.computed:
		return visComputedAll
	case f.all != nil:
		return publicIf(f.all[name])
	}
	return byName
}

func (f *visibilityFacts) java(def *tsDef) string {
	if _, local := enclosing(def, f.nodes["block"]); local {
		return visPrivate
	}
	own := func(n tsengine.Node) bool { return n.StartByte == def.start && n.EndByte == def.end }
	switch {
	case slices.ContainsFunc(f.nodes["public"], own):
		return visPublic
	case slices.ContainsFunc(f.nodes["hidden"], own):
		return visPrivate
	}
	iface, ok := enclosing(def, f.nodes["interface"])
	body, inBody := enclosing(def, f.nodes["body"])
	return publicIf(ok && (!inBody || iface.StartByte > body.StartByte))
}

func (f *visibilityFacts) typescript(def *tsDef) string {
	namespace, inNamespace := enclosing(def, f.nodes["namespace"])
	block, inBlock := enclosing(def, f.nodes["block"])
	if inBlock && (!inNamespace || block.StartByte != namespace.StartByte) {
		return visPrivate
	}
	// A later part of a dotted namespace name is exported from the part before.
	if def.kind == "TSNamespace" && bytes.HasSuffix(bytes.TrimSpace(f.src[:def.nameStart]), []byte(".")) {
		return visPublic
	}
	members, member := enclosing(def, f.nodes["members"])
	if member && (!inNamespace || members.StartByte > namespace.StartByte) {
		hidden := slices.ContainsFunc(f.nodes["hash"], func(n tsengine.Node) bool { return n.StartByte == def.start })
		for i, owner := range f.nodes["owner"] {
			hidden = hidden || owner.StartByte == def.start && f.nodes["access"][i].Text(f.src) == "private"
		}
		return publicIf(!hidden)
	}
	if d, ok := innermost(def.start, def.end, f.nodes["declaration"]); ok && (!inNamespace || d.StartByte > namespace.StartByte) {
		return visPublic
	}
	if inNamespace {
		// An ambient namespace exports every member until it writes an export.
		return publicIf(within(namespace, f.nodes["ambient"]) && !slices.ContainsFunc(f.nodes["export"], func(n tsengine.Node) bool {
			return n.StartByte > namespace.StartByte && n.EndByte < namespace.EndByte
		}))
	}
	switch {
	case f.listed[def.name]:
		return visPublic
	case len(f.nodes["module"]) == 0:
		return visScriptFile
	}
	return visPrivate
}
