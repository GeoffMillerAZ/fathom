package extractor

// graphqlschema.go reads the shape of one GraphQL schema document from the pinned grammar: every type with its
// extensions merged in, and every directive definition. The dialect's tags give names only.

import (
	"bytes"
	"context"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// GraphQL type kinds.
const (
	GraphQLObject    = "object"
	GraphQLInterface = "interface"
	GraphQLUnion     = "union"
	GraphQLEnum      = "enum"
	GraphQLScalar    = "scalar"
	GraphQLInput     = "input"
)

// Reasons ReadGraphQLSchema refuses a document.
const (
	GraphQLSyntaxError    = "syntax_error"
	GraphQLOperationsOnly = "operations_only"
	GraphQLUnreadable     = "unreadable"
)

// GraphQLName is a name and the line that writes it.
type GraphQLName struct {
	Name string
	Line int
}

// GraphQLValue is a written constant. Text is a number, a boolean, an enum name or a decoded string.
type GraphQLValue struct {
	Kind   string // int, float, string, boolean, null, enum, list, object or variable
	Text   string
	Items  []*GraphQLValue
	Fields map[string]*GraphQLValue
}

// GraphQLMember is a field, an argument or an input field. Type is written without spaces, as "[Int!]!".
type GraphQLMember struct {
	GraphQLName
	Type    string
	Default *GraphQLValue
	Args    []GraphQLMember
}

// GraphQLType is one type with its extensions merged. Defined is false when only extensions were read.
type GraphQLType struct {
	GraphQLName
	Kind       string
	Defined    bool
	Duplicate  bool // two definitions disagree: a second definition, another kind or a repeated field
	Fields     []GraphQLMember
	Values     []GraphQLName
	Members    []GraphQLName
	Interfaces []GraphQLName
}

// GraphQLDirective is one directive definition.
type GraphQLDirective struct {
	GraphQLName
	Duplicate  bool
	Repeatable bool
	Args       []GraphQLMember
	Locations  []GraphQLName
}

// GraphQLSchema is the type-system definitions of one document.
type GraphQLSchema struct {
	Types      map[string]*GraphQLType
	Directives map[string]*GraphQLDirective
	Applied    map[string]bool // the names of the directives the document applies, defined or not
}

type graphqlNode struct {
	kind     string
	node     tsengine.Node
	children []*graphqlNode
}

func (n *graphqlNode) child(kind string) *graphqlNode {
	if n != nil {
		for _, c := range n.children {
			if c.kind == kind {
				return c
			}
		}
	}
	return nil
}

// all returns the nodes of a kind below n, in source order, without looking inside one it found. The grammar nests
// its lists, and a missing list is a nil n.
func (n *graphqlNode) all(kind string) []*graphqlNode {
	if n == nil {
		return nil
	}
	var out []*graphqlNode
	for _, c := range n.children {
		if c.kind == kind {
			out = append(out, c)
		} else {
			out = append(out, c.all(kind)...)
		}
	}
	return out
}

const graphqlSchemaQuery = `[(_) "repeatable"] @n`

var graphqlTypeNodes = map[string]string{
	"object_type": GraphQLObject, "interface_type": GraphQLInterface, "union_type": GraphQLUnion,
	"enum_type": GraphQLEnum, "scalar_type": GraphQLScalar, "input_object_type": GraphQLInput,
}

// ReadGraphQLSchema reads one schema document, or returns the reason it could not.
func ReadGraphQLSchema(ctx context.Context, src []byte) (*GraphQLSchema, string) {
	lease, err := tsengine.AcquireParser(ctx, "graphql-schema", "graphql", "tree_sitter_graphql")
	if err != nil {
		return nil, GraphQLUnreadable
	}
	defer lease.Release()
	p := lease.Parser()
	q, ok := p.Cached(graphqlSchemaQuery).(*tsengine.Query)
	if !ok {
		if q, err = p.CompileQuery(graphqlSchemaQuery); err != nil {
			return nil, GraphQLUnreadable
		}
		q.CaptureNodeTypes()
		p.SetCached(graphqlSchemaQuery, q)
	}
	// Positions are the same in both, so names and values are read from src.
	tree, err := p.Parse(graphqlMaskEscapes(src))
	if err != nil {
		lease.Discard()
		return nil, GraphQLUnreadable
	}
	defer tree.Close()
	flagged, err := tree.RootErrorFlag()
	if err != nil {
		return nil, GraphQLUnreadable
	}
	if flagged {
		return nil, GraphQLSyntaxError
	}
	matches, err := q.Run(tree)
	if err != nil {
		return nil, GraphQLUnreadable
	}
	// Matches come parent first, so a stack of open spans rebuilds the tree.
	root := &graphqlNode{}
	open := []*graphqlNode{root}
	for _, m := range matches {
		for _, c := range m.Captures {
			n := &graphqlNode{kind: c.Type, node: c.Node}
			for len(open) > 1 && (c.Node.StartByte >= open[len(open)-1].node.EndByte || c.Node.EndByte > open[len(open)-1].node.EndByte) {
				open = open[:len(open)-1]
			}
			parent := open[len(open)-1]
			parent.children = append(parent.children, n)
			open = append(open, n)
		}
	}
	r := graphqlReader{src: src, schema: &GraphQLSchema{Types: map[string]*GraphQLType{}, Directives: map[string]*GraphQLDirective{}, Applied: map[string]bool{}}}
	r.definitions(root)
	for _, d := range root.all("directive") {
		r.schema.Applied[r.name(d).Name] = true
	}
	if len(r.schema.Types)+len(r.schema.Directives) == 0 && r.operations && !r.typeSystem {
		return nil, GraphQLOperationsOnly
	}
	return r.schema, ""
}

// graphqlMaskEscapes overwrites each valid escape inside a string with letters of the same length. The pinned
// grammar rejects escapes, which descriptions of real schemas hold.
func graphqlMaskEscapes(src []byte) []byte {
	out := slices.Clone(src)
	quote := "" // the closer of the open string
	for i := 0; i < len(src); i++ {
		switch {
		case quote == "" && src[i] == '#':
			for i+1 < len(src) && src[i+1] != '\n' && src[i+1] != '\r' {
				i++
			}
		case quote == "" && bytes.HasPrefix(src[i:], []byte(`"""`)):
			quote, i = `"""`, i+2
		case quote == "" && src[i] == '"':
			quote = `"`
		case quote == `"""` && bytes.HasPrefix(src[i:], []byte(`\"""`)):
			copy(out[i:], "xxxx")
			i += 3
		case quote == `"` && src[i] == '\\' && i+1 < len(src) && strings.IndexByte(`"\/bfnrtu`, src[i+1]) >= 0:
			copy(out[i:], "xx")
			i++
		case quote != "" && bytes.HasPrefix(src[i:], []byte(quote)):
			i += len(quote) - 1
			quote = ""
		}
	}
	return out
}

type graphqlReader struct {
	src                    []byte
	schema                 *GraphQLSchema
	operations, typeSystem bool
}

func (r *graphqlReader) definitions(n *graphqlNode) {
	for _, c := range n.children {
		switch {
		case c.kind == "executable_definition":
			r.operations = true
		case c.kind == "schema_definition" || c.kind == "schema_extension":
			r.typeSystem = true
		case c.kind == "directive_definition":
			r.directive(c)
		case strings.HasSuffix(c.kind, "_definition") && graphqlTypeNodes[strings.TrimSuffix(c.kind, "_definition")] != "":
			r.typeDef(c, graphqlTypeNodes[strings.TrimSuffix(c.kind, "_definition")], true)
		case strings.HasSuffix(c.kind, "_extension") && graphqlTypeNodes[strings.TrimSuffix(c.kind, "_extension")] != "":
			r.typeDef(c, graphqlTypeNodes[strings.TrimSuffix(c.kind, "_extension")], false)
		default:
			r.definitions(c)
		}
	}
}

func (r *graphqlReader) name(n *graphqlNode) GraphQLName {
	if name := n.child("name"); name != nil {
		return GraphQLName{Name: name.node.Text(r.src), Line: name.node.Line()}
	}
	return GraphQLName{}
}

func (r *graphqlReader) typeDef(n *graphqlNode, kind string, base bool) {
	name := r.name(n)
	t := r.schema.Types[name.Name]
	if t == nil {
		t = &GraphQLType{GraphQLName: name, Kind: kind}
		r.schema.Types[name.Name] = t
	}
	if t.Kind != kind {
		t.Duplicate = true
	}
	if base {
		if t.Defined {
			t.Duplicate = true
		}
		t.Defined, t.Kind, t.Line = true, kind, name.Line
	}
	for _, f := range n.child("fields_definition").all("field_definition") {
		t.Fields = append(t.Fields, r.member(f))
	}
	for _, f := range n.child("input_fields_definition").all("input_value_definition") {
		t.Fields = append(t.Fields, r.member(f))
	}
	for _, v := range n.child("enum_values_definition").all("enum_value_definition") {
		t.Values = append(t.Values, r.name(v.child("enum_value")))
	}
	for _, v := range n.child("union_member_types").all("named_type") {
		t.Members = append(t.Members, r.name(v))
	}
	for _, v := range n.child("implements_interfaces").all("named_type") {
		t.Interfaces = append(t.Interfaces, r.name(v))
	}
	// A field written twice the same way says one thing. Published schemas hold such repeats.
	seen := map[string]GraphQLMember{}
	for _, f := range t.Fields {
		if was, ok := seen[f.Name]; ok {
			t.Duplicate = t.Duplicate || !sameGraphQLMember(was, f)
		}
		seen[f.Name] = f
	}
}

// sameGraphQLMember compares two members without their lines.
func sameGraphQLMember(a, b GraphQLMember) bool {
	a.Line, b.Line = 0, 0
	same := a.Name == b.Name && a.Type == b.Type && reflect.DeepEqual(a.Default, b.Default)
	return same && slices.EqualFunc(a.Args, b.Args, sameGraphQLMember)
}

func (r *graphqlReader) member(n *graphqlNode) GraphQLMember {
	m := GraphQLMember{GraphQLName: r.name(n)}
	if t := n.child("type"); t != nil {
		m.Type = strings.Map(func(c rune) rune {
			if c == '[' || c == ']' || c == '!' || c == '_' || c < utf8.RuneSelf && (c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z') {
				return c
			}
			return -1
		}, r.withoutComments(t))
	}
	if v := n.child("default_value").child("value"); v != nil {
		m.Default = r.value(v)
	}
	for _, a := range n.child("arguments_definition").all("input_value_definition") {
		m.Args = append(m.Args, r.member(a))
	}
	return m
}

func (r *graphqlReader) withoutComments(n *graphqlNode) string {
	var b strings.Builder
	at := n.node.StartByte
	for _, c := range n.all("comment") {
		b.Write(r.src[at:c.node.StartByte])
		at = c.node.EndByte
	}
	b.Write(r.src[at:n.node.EndByte])
	return b.String()
}

func (r *graphqlReader) value(n *graphqlNode) *GraphQLValue {
	var c *graphqlNode
	for _, child := range n.children {
		if child.kind != "comment" {
			c = child
			break
		}
	}
	if c == nil {
		return &GraphQLValue{Kind: "enum", Text: n.node.Text(r.src)}
	}
	v := &GraphQLValue{Kind: strings.TrimSuffix(c.kind, "_value"), Text: c.node.Text(r.src)}
	switch c.kind {
	case "string_value":
		v.Text = graphqlString(v.Text)
	case "list_value":
		v.Text = ""
		for _, item := range c.all("value") {
			v.Items = append(v.Items, r.value(item))
		}
	case "object_value":
		v.Text, v.Fields = "", map[string]*GraphQLValue{}
		for _, f := range c.all("object_field") {
			if fv := f.child("value"); fv != nil {
				v.Fields[r.name(f).Name] = r.value(fv)
			}
		}
	}
	return v
}

// graphqlString decodes a quoted or block string to the value it denotes.
func graphqlString(s string) string {
	if strings.HasPrefix(s, `"""`) && len(s) >= 6 {
		return graphqlBlockString(s[3 : len(s)-3])
	}
	if len(s) < 2 {
		return s
	}
	s = s[1 : len(s)-1]
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'b':
			b.WriteByte('\b')
		case 'f':
			b.WriteByte('\f')
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case 'u':
			if i+4 < len(s) {
				if u, err := strconv.ParseUint(s[i+1:i+5], 16, 32); err == nil {
					i += 4
					c := rune(u)
					if utf16.IsSurrogate(c) && i+6 < len(s) && s[i+1:i+3] == `\u` {
						if low, err := strconv.ParseUint(s[i+3:i+7], 16, 32); err == nil {
							c = utf16.DecodeRune(c, rune(low))
							i += 6
						}
					}
					b.WriteRune(c)
					continue
				}
			}
			b.WriteString(`\u`)
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// graphqlBlockString applies the block string rules of the GraphQL specification: the common indent of every line
// but the first goes, and so do the blank lines at both ends.
func graphqlBlockString(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, `\"""`, `"""`), "\r\n", "\n")
	lines := strings.Split(strings.ReplaceAll(s, "\r", "\n"), "\n")
	indent := -1
	for _, l := range lines[1:] {
		if n := len(l) - len(strings.TrimLeft(l, " \t")); n < len(l) && (indent < 0 || n < indent) {
			indent = n
		}
	}
	for i := 1; i < len(lines) && indent > 0; i++ {
		lines[i] = lines[i][min(indent, len(lines[i])):]
	}
	for len(lines) > 0 && strings.Trim(lines[0], " \t") == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.Trim(lines[len(lines)-1], " \t") == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

func (r *graphqlReader) directive(n *graphqlNode) {
	d := &GraphQLDirective{GraphQLName: r.name(n), Repeatable: n.child("repeatable") != nil}
	for _, a := range n.child("arguments_definition").all("input_value_definition") {
		d.Args = append(d.Args, r.member(a))
	}
	for _, l := range n.child("directive_locations").all("directive_location") {
		d.Locations = append(d.Locations, GraphQLName{Name: l.node.Text(r.src), Line: l.node.Line()})
	}
	if r.schema.Directives[d.Name] != nil {
		d.Duplicate = true
	}
	r.schema.Directives[d.Name] = d
}
