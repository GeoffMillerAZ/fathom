package view

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The class of a GraphQL schema change, and the states of a comparison. Breaking and dangerous are the words of the
// GraphQL reference implementation, graphql-js.
const (
	GraphQLBreaking  = "breaking"
	GraphQLDangerous = "dangerous"
	GraphQLSafe      = "safe"
	GraphQLUnknown   = "unknown"
	GraphQLCompared  = "compared"
)

// GraphQLDiff is the provisional comparison of two GraphQL schema documents. Changes is null when State is unknown,
// and Unread then names each side that was not read.
type GraphQLDiff struct {
	State   string          `json:"state"`
	Unread  []GraphQLUnread `json:"unread,omitempty"`
	Changes []GraphQLChange `json:"changes"`
}

// GraphQLUnread is one document that was not read: before or after, and why.
type GraphQLUnread struct {
	Side   string `json:"side"`
	Reason string `json:"reason"`
}

// GraphQLChange is one change. A directive's Type starts with @. Member is an enum value, a union member, an
// interface or a directive location. A line is absent on the side that does not write the thing. Reason says why
// Class is unknown.
type GraphQLChange struct {
	Kind     string `json:"kind"`
	Class    string `json:"class"`
	Type     string `json:"type"`
	Field    string `json:"field,omitempty"`
	Argument string `json:"argument,omitempty"`
	Member   string `json:"member,omitempty"`
	OldLine  int    `json:"old_line,omitempty"`
	NewLine  int    `json:"new_line,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

var graphqlScalars = []string{"Boolean", "Float", "ID", "Int", "String"}

// graphqlSide is one document: its schema, and the line of the first use of each type name.
type graphqlSide struct {
	*extractor.GraphQLSchema
	used map[string]int
}

// open says that the document uses a type, or applies a directive written "@name", that it does not define.
func (s graphqlSide) open(name string) bool {
	if directive, ok := strings.CutPrefix(name, "@"); ok {
		return s.Applied[directive] && s.Directives[directive] == nil
	}
	if _, ok := s.used[name]; !ok || slices.Contains(graphqlScalars, name) {
		return false
	}
	t := s.Types[name]
	return t == nil || !t.Defined
}

// lookup finds a type as graphql-js holds it: a built-in scalar is there when it is used, and String and Boolean
// always are.
func (s graphqlSide) lookup(name string) *extractor.GraphQLType {
	if t := s.Types[name]; t != nil {
		return t
	}
	line, used := s.used[name]
	if slices.Contains(graphqlScalars, name) && (used || name == "String" || name == "Boolean") {
		return &extractor.GraphQLType{GraphQLName: extractor.GraphQLName{Name: name, Line: line}, Kind: extractor.GraphQLScalar, Defined: true}
	}
	return nil
}

func readGraphQLSide(ctx context.Context, src []byte) (graphqlSide, string) {
	if len(src) > lang.DefaultMaxFileBytes {
		return graphqlSide{}, "too_large"
	}
	schema, reason := extractor.ReadGraphQLSchema(ctx, src)
	if reason != "" {
		return graphqlSide{}, reason
	}
	s := graphqlSide{GraphQLSchema: schema, used: map[string]int{}}
	use := func(name string, line int) {
		if at, ok := s.used[name]; !ok || line < at {
			s.used[name] = line
		}
	}
	var members func([]extractor.GraphQLMember)
	members = func(all []extractor.GraphQLMember) {
		for _, m := range all {
			use(graphqlBase(m.Type), m.Line)
			members(m.Args)
		}
	}
	for _, t := range schema.Types {
		if t.Duplicate {
			return graphqlSide{}, "duplicate_definition"
		}
		if !t.Defined {
			use(t.Name, t.Line)
		}
		members(t.Fields)
		for _, n := range slices.Concat(t.Members, t.Interfaces) {
			use(n.Name, n.Line)
		}
	}
	for _, d := range schema.Directives {
		if d.Duplicate {
			return graphqlSide{}, "duplicate_definition"
		}
		members(d.Args)
	}
	for _, d := range graphqlBuiltinDirectives() {
		if schema.Directives[d.Name] == nil {
			schema.Directives[d.Name] = d
		}
	}
	return s, ""
}

// graphqlBuiltinDirectives are the directives every schema has unless it defines them itself.
func graphqlBuiltinDirectives() []*extractor.GraphQLDirective {
	directive := func(name string, args []extractor.GraphQLMember, locations ...string) *extractor.GraphQLDirective {
		d := &extractor.GraphQLDirective{GraphQLName: extractor.GraphQLName{Name: name}, Args: args}
		for _, l := range locations {
			d.Locations = append(d.Locations, extractor.GraphQLName{Name: l})
		}
		return d
	}
	arg := func(name, typ string, def *extractor.GraphQLValue) []extractor.GraphQLMember {
		return []extractor.GraphQLMember{{GraphQLName: extractor.GraphQLName{Name: name}, Type: typ, Default: def}}
	}
	selections := []string{"FIELD", "FRAGMENT_SPREAD", "INLINE_FRAGMENT"}
	return []*extractor.GraphQLDirective{
		directive("include", arg("if", "Boolean!", nil), selections...),
		directive("skip", arg("if", "Boolean!", nil), selections...),
		directive("deprecated", arg("reason", "String", &extractor.GraphQLValue{Kind: "string", Text: "No longer supported"}),
			"FIELD_DEFINITION", "ARGUMENT_DEFINITION", "INPUT_FIELD_DEFINITION", "ENUM_VALUE", "DIRECTIVE_DEFINITION"),
		directive("specifiedBy", arg("url", "String!", nil), "SCALAR"),
		directive("oneOf", nil, "INPUT_OBJECT"),
	}
}

// DiffGraphQLSchema compares two GraphQL schema documents and classes each change by the rules of graphql-js. A
// change that touches a type or a directive its document uses and does not define is unknown, because a schema may
// span files. Descriptions, applied directives and the schema's root operation types are not compared.
func DiffGraphQLSchema(ctx context.Context, before, after []byte) GraphQLDiff {
	old, oldReason := readGraphQLSide(ctx, before)
	new, newReason := readGraphQLSide(ctx, after)
	out := GraphQLDiff{State: GraphQLUnknown}
	for _, side := range []GraphQLUnread{{"before", oldReason}, {"after", newReason}} {
		if side.Reason != "" {
			out.Unread = append(out.Unread, side)
		}
	}
	if out.Unread != nil {
		return out
	}
	d := &graphqlDiffer{old: old, new: new, changes: []GraphQLChange{}}
	d.types()
	d.directives()
	slices.SortFunc(d.changes, func(a, b GraphQLChange) int {
		return cmp.Or(cmp.Compare(a.Type, b.Type), cmp.Compare(a.Field, b.Field), cmp.Compare(a.Argument, b.Argument),
			cmp.Compare(a.Member, b.Member), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.OldLine, b.OldLine), cmp.Compare(a.NewLine, b.NewLine))
	})
	out.State, out.Changes = GraphQLCompared, d.changes
	return out
}

type graphqlDiffer struct {
	old, new graphqlSide
	changes  []GraphQLChange
}

// add records a change that touches the named types and directives.
func (d *graphqlDiffer) add(c GraphQLChange, types ...string) {
	for _, name := range types {
		if name = graphqlBase(name); d.old.open(name) || d.new.open(name) {
			c.Class, c.Reason = GraphQLUnknown, "undefined_type"
			if strings.HasPrefix(name, "@") {
				c.Reason = "undefined_directive"
			}
		}
	}
	d.changes = append(d.changes, c)
}

// graphqlPairs splits two lists by name into what only the old one has, what both have and what only the new one has.
func graphqlPairs[T any](old, new []T, name func(T) string) (removed []T, both [][2]T, added []T) {
	index := func(all []T) map[string]T {
		m := map[string]T{}
		for _, v := range all {
			m[name(v)] = v
		}
		return m
	}
	was, is := index(old), index(new)
	for _, k := range slices.Sorted(maps.Keys(was)) {
		if v, ok := is[k]; ok {
			both = append(both, [2]T{was[k], v})
		} else {
			removed = append(removed, was[k])
		}
	}
	for _, k := range slices.Sorted(maps.Keys(is)) {
		if _, ok := was[k]; !ok {
			added = append(added, is[k])
		}
	}
	return removed, both, added
}

func graphqlNameOf(n extractor.GraphQLName) string     { return n.Name }
func graphqlMemberOf(m extractor.GraphQLMember) string { return m.Name }

func (d *graphqlDiffer) types() {
	names := map[string]bool{}
	for _, s := range []graphqlSide{d.old, d.new} {
		for name := range s.Types {
			names[name] = true
		}
		for name := range s.used {
			names[name] = names[name] || slices.Contains(graphqlScalars, name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		was, is := d.old.lookup(name), d.new.lookup(name)
		switch {
		case was == nil && is == nil:
		case is == nil:
			d.add(GraphQLChange{Kind: "TYPE_REMOVED", Class: GraphQLBreaking, Type: name, OldLine: was.Line}, name)
		case was == nil:
			if !slices.Contains(graphqlScalars, name) {
				d.add(GraphQLChange{Kind: "TYPE_ADDED", Class: GraphQLSafe, Type: name, NewLine: is.Line}, name)
			}
		case was.Kind != is.Kind:
			d.add(GraphQLChange{Kind: "TYPE_CHANGED_KIND", Class: GraphQLBreaking, Type: name, OldLine: was.Line, NewLine: is.Line}, name)
		case was.Kind == extractor.GraphQLInput:
			d.inputFields(name, was.Fields, is.Fields)
		default:
			d.fields(name, was.Fields, is.Fields)
			d.names(name, was.Values, is.Values, false,
				GraphQLChange{Kind: "VALUE_REMOVED_FROM_ENUM", Class: GraphQLBreaking},
				GraphQLChange{Kind: "VALUE_ADDED_TO_ENUM", Class: GraphQLDangerous})
			d.names(name, was.Members, is.Members, true,
				GraphQLChange{Kind: "TYPE_REMOVED_FROM_UNION", Class: GraphQLBreaking},
				GraphQLChange{Kind: "TYPE_ADDED_TO_UNION", Class: GraphQLDangerous})
			d.names(name, was.Interfaces, is.Interfaces, true,
				GraphQLChange{Kind: "IMPLEMENTED_INTERFACE_REMOVED", Class: GraphQLBreaking},
				GraphQLChange{Kind: "IMPLEMENTED_INTERFACE_ADDED", Class: GraphQLDangerous})
		}
	}
}

// names compares enum values, union members or interfaces of one type. The last two name types.
func (d *graphqlDiffer) names(owner string, old, new []extractor.GraphQLName, typed bool, gone, came GraphQLChange) {
	removed, _, added := graphqlPairs(old, new, graphqlNameOf)
	emit := func(c GraphQLChange, member string) {
		c.Type, c.Member = owner, member
		touched := []string{owner}
		if typed {
			touched = append(touched, member)
		}
		d.add(c, touched...)
	}
	for _, n := range removed {
		c := gone
		c.OldLine = n.Line
		emit(c, n.Name)
	}
	for _, n := range added {
		c := came
		c.NewLine = n.Line
		emit(c, n.Name)
	}
}

func (d *graphqlDiffer) inputFields(owner string, old, new []extractor.GraphQLMember) {
	removed, both, added := graphqlPairs(old, new, graphqlMemberOf)
	for _, f := range removed {
		d.add(GraphQLChange{Kind: "FIELD_REMOVED", Class: GraphQLBreaking, Type: owner, Field: f.Name, OldLine: f.Line}, owner, f.Type)
	}
	for _, f := range added {
		c := GraphQLChange{Kind: "OPTIONAL_INPUT_FIELD_ADDED", Class: GraphQLDangerous, Type: owner, Field: f.Name, NewLine: f.Line}
		if d.new.required(f) {
			c.Kind, c.Class = "REQUIRED_INPUT_FIELD_ADDED", GraphQLBreaking
		}
		d.add(c, owner, f.Type)
	}
	for _, p := range both {
		was, is := p[0], p[1]
		c := GraphQLChange{Type: owner, Field: was.Name, OldLine: was.Line, NewLine: is.Line}
		if !graphqlSafeInput(was.Type, is.Type) {
			c.Kind, c.Class = "FIELD_CHANGED_KIND", GraphQLBreaking
			d.add(c, owner, was.Type, is.Type)
		} else if was.Type != is.Type {
			c.Kind, c.Class = "FIELD_TYPE_CHANGED", GraphQLSafe
			d.add(c, owner, was.Type, is.Type)
		}
		if d.old.constant(was) != d.new.constant(is) {
			c.Kind, c.Class = "DEFAULT_VALUE_CHANGED", GraphQLSafe
			d.add(c, owner, was.Type, is.Type)
		}
	}
}

// fields compares the fields of an object or an interface.
func (d *graphqlDiffer) fields(owner string, old, new []extractor.GraphQLMember) {
	removed, both, added := graphqlPairs(old, new, graphqlMemberOf)
	for _, f := range removed {
		d.add(GraphQLChange{Kind: "FIELD_REMOVED", Class: GraphQLBreaking, Type: owner, Field: f.Name, OldLine: f.Line}, owner, f.Type)
	}
	for _, f := range added {
		d.add(GraphQLChange{Kind: "FIELD_ADDED", Class: GraphQLSafe, Type: owner, Field: f.Name, NewLine: f.Line}, owner, f.Type)
	}
	for _, p := range both {
		was, is := p[0], p[1]
		d.args(owner, was.Name, was.Args, is.Args)
		c := GraphQLChange{Type: owner, Field: was.Name, OldLine: was.Line, NewLine: is.Line}
		if !graphqlSafeOutput(was.Type, is.Type) {
			c.Kind, c.Class = "FIELD_CHANGED_KIND", GraphQLBreaking
		} else if was.Type != is.Type {
			c.Kind, c.Class = "FIELD_TYPE_CHANGED", GraphQLSafe
		} else {
			continue
		}
		d.add(c, owner, was.Type, is.Type)
	}
}

func (d *graphqlDiffer) args(owner, field string, old, new []extractor.GraphQLMember) {
	removed, both, added := graphqlPairs(old, new, graphqlMemberOf)
	for _, a := range removed {
		d.add(GraphQLChange{Kind: "ARG_REMOVED", Class: GraphQLBreaking, Type: owner, Field: field, Argument: a.Name, OldLine: a.Line}, owner, a.Type)
	}
	for _, a := range added {
		c := GraphQLChange{Kind: "OPTIONAL_ARG_ADDED", Class: GraphQLDangerous, Type: owner, Field: field, Argument: a.Name, NewLine: a.Line}
		if d.new.required(a) {
			c.Kind, c.Class = "REQUIRED_ARG_ADDED", GraphQLBreaking
		}
		d.add(c, owner, a.Type)
	}
	for _, p := range both {
		was, is := p[0], p[1]
		c := GraphQLChange{Type: owner, Field: field, Argument: was.Name, OldLine: was.Line, NewLine: is.Line}
		oldDefault, newDefault := d.old.constant(was), d.new.constant(is)
		safe := graphqlSafeInput(was.Type, is.Type)
		if !safe {
			c.Kind, c.Class = "ARG_CHANGED_KIND", GraphQLBreaking
			d.add(c, owner, was.Type, is.Type)
		} else if was.Type != is.Type {
			c.Kind, c.Class = "ARG_TYPE_CHANGED", GraphQLSafe
			d.add(c, owner, was.Type, is.Type)
		}
		if oldDefault != newDefault {
			// graphql-js looks at a default only where the type change is safe and there was one.
			c.Kind, c.Class = "DEFAULT_VALUE_CHANGED", GraphQLSafe
			if safe && oldDefault != "" {
				c.Kind, c.Class = "ARG_DEFAULT_VALUE_CHANGE", GraphQLDangerous
			}
			d.add(c, owner, was.Type, is.Type)
		}
	}
}

func (d *graphqlDiffer) directives() {
	all := func(s graphqlSide) []*extractor.GraphQLDirective { return slices.Collect(maps.Values(s.Directives)) }
	removed, both, added := graphqlPairs(all(d.old), all(d.new), func(v *extractor.GraphQLDirective) string { return v.Name })
	for _, v := range removed {
		d.add(GraphQLChange{Kind: "DIRECTIVE_REMOVED", Class: GraphQLBreaking, Type: "@" + v.Name, OldLine: v.Line}, "@"+v.Name)
	}
	for _, v := range added {
		d.add(GraphQLChange{Kind: "DIRECTIVE_ADDED", Class: GraphQLSafe, Type: "@" + v.Name, NewLine: v.Line}, "@"+v.Name)
	}
	for _, p := range both {
		was, is := p[0], p[1]
		owner := "@" + was.Name
		gone, same, came := graphqlPairs(was.Args, is.Args, graphqlMemberOf)
		for _, a := range gone {
			d.add(GraphQLChange{Kind: "DIRECTIVE_ARG_REMOVED", Class: GraphQLBreaking, Type: owner, Argument: a.Name, OldLine: a.Line}, a.Type)
		}
		for _, a := range came {
			c := GraphQLChange{Kind: "DIRECTIVE_ARG_ADDED", Class: GraphQLSafe, Type: owner, Argument: a.Name, NewLine: a.Line}
			if d.new.required(a) {
				c.Kind, c.Class = "REQUIRED_DIRECTIVE_ARG_ADDED", GraphQLBreaking
			}
			d.add(c, a.Type)
		}
		for _, q := range same {
			c := GraphQLChange{Type: owner, Argument: q[0].Name, OldLine: q[0].Line, NewLine: q[1].Line}
			if q[0].Type != q[1].Type {
				// graphql-js has no rule for this, so no class is claimed.
				c.Kind, c.Class, c.Reason = "DIRECTIVE_ARG_TYPE_CHANGED", GraphQLUnknown, "no_rule"
				d.add(c, q[0].Type, q[1].Type)
				c.Reason = ""
			}
			if d.old.constant(q[0]) != d.new.constant(q[1]) {
				c.Kind, c.Class = "DEFAULT_VALUE_CHANGED", GraphQLSafe
				d.add(c, q[0].Type, q[1].Type)
			}
		}
		if was.Repeatable != is.Repeatable {
			c := GraphQLChange{Kind: "DIRECTIVE_REPEATABLE_ADDED", Class: GraphQLSafe, Type: owner, OldLine: was.Line, NewLine: is.Line}
			if was.Repeatable {
				c.Kind, c.Class = "DIRECTIVE_REPEATABLE_REMOVED", GraphQLBreaking
			}
			d.add(c)
		}
		lost, _, won := graphqlPairs(was.Locations, is.Locations, graphqlNameOf)
		for _, l := range lost {
			d.add(GraphQLChange{Kind: "DIRECTIVE_LOCATION_REMOVED", Class: GraphQLBreaking, Type: owner, Member: l.Name, OldLine: l.Line})
		}
		for _, l := range won {
			d.add(GraphQLChange{Kind: "DIRECTIVE_LOCATION_ADDED", Class: GraphQLSafe, Type: owner, Member: l.Name, NewLine: l.Line})
		}
	}
}

func (s graphqlSide) required(m extractor.GraphQLMember) bool {
	return strings.HasSuffix(m.Type, "!") && s.constant(m) == ""
}

// constant writes a member's default in one form for each value, as a client sees it. It is empty when there is none.
func (s graphqlSide) constant(m extractor.GraphQLMember) string {
	if m.Default == nil {
		return ""
	}
	return s.canonical(m.Default, m.Type, 0)
}

func (s graphqlSide) canonical(v *extractor.GraphQLValue, typ string, depth int) string {
	if inner, ok := strings.CutSuffix(typ, "!"); ok {
		if v.Kind == "null" {
			return ""
		}
		typ = inner
	}
	if v.Kind == "null" {
		return "null"
	}
	if inner, ok := strings.CutPrefix(typ, "["); ok {
		items := v.Items
		if v.Kind != "list" {
			items = []*extractor.GraphQLValue{v}
		}
		parts := make([]string, len(items))
		for i, item := range items {
			parts[i] = s.canonical(item, strings.TrimSuffix(inner, "]"), depth)
		}
		return "[" + strings.Join(parts, ",") + "]"
	}
	switch v.Kind {
	case "int", "float":
		if typ == "ID" {
			return strconv.Quote(v.Text)
		}
		if n, err := strconv.ParseFloat(v.Text, 64); err == nil && (v.Kind == "float" || typ == "Float") {
			return strconv.FormatFloat(n, 'g', -1, 64)
		}
		return v.Text
	case "string", "enum":
		return strconv.Quote(v.Text)
	case "list":
		parts := make([]string, len(v.Items))
		for i, item := range v.Items {
			parts[i] = s.canonical(item, typ, depth)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case "object":
		// An input object takes the defaults of the fields the value does not write.
		fields := map[string]string{}
		if t := s.Types[typ]; t != nil && t.Kind == extractor.GraphQLInput && depth < 16 {
			for _, f := range t.Fields {
				value := v.Fields[f.Name]
				if value == nil {
					value = f.Default
				}
				if value != nil {
					fields[f.Name] = s.canonical(value, f.Type, depth+1)
				}
			}
		} else {
			for name, value := range v.Fields {
				fields[name] = s.canonical(value, "", depth)
			}
		}
		var parts []string
		for _, name := range slices.Sorted(maps.Keys(fields)) {
			parts = append(parts, name+":"+fields[name])
		}
		return "{" + strings.Join(parts, ",") + "}"
	}
	return v.Text
}

func graphqlBase(typ string) string { return strings.Trim(typ, "[]!") }

// graphqlSafeOutput says a field's type change breaks no query: a nullable type may become non-null.
func graphqlSafeOutput(old, new string) bool {
	newInner, newNonNull := strings.CutSuffix(new, "!")
	if inner, ok := strings.CutSuffix(old, "!"); ok {
		return newNonNull && graphqlSafeOutput(inner, newInner)
	}
	if newNonNull {
		return graphqlSafeOutput(old, newInner)
	}
	if strings.HasPrefix(old, "[") {
		return strings.HasPrefix(new, "[") && graphqlSafeOutput(old[1:len(old)-1], new[1:len(new)-1])
	}
	return old == new
}

// graphqlSafeInput says an argument's or input field's type change breaks no query: a non-null type may become
// nullable.
func graphqlSafeInput(old, new string) bool {
	newInner, newNonNull := strings.CutSuffix(new, "!")
	if inner, ok := strings.CutSuffix(old, "!"); ok {
		return graphqlSafeInput(inner, newInner)
	}
	if newNonNull {
		return false
	}
	if strings.HasPrefix(old, "[") {
		return strings.HasPrefix(new, "[") && graphqlSafeInput(old[1:len(old)-1], new[1:len(new)-1])
	}
	return old == new
}
