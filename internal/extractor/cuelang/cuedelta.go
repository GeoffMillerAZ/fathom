package cuelang

import (
	"context"
	"encoding/json"
	"maps"
	"math"
	"regexp/syntax"
	"slices"
	"strconv"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/cuecontext"
	cueerrors "cuelang.org/go/cue/errors"
	"cuelang.org/go/cue/format"
	"cuelang.org/go/cue/literal"
	"cuelang.org/go/cue/token"
)

// SchemaDiff is the provisional comparison of two CUE schema files. Changes is null when State is unknown,
// and Unread then names each side that was not read.
type SchemaDiff struct {
	State   string         `json:"state"`
	Unread  []SchemaUnread `json:"unread,omitempty"`
	Changes []SchemaChange `json:"changes"`
}

// SchemaUnread is one file that was not read: before or after, and why.
type SchemaUnread struct {
	Side   string `json:"side"`
	Reason string `json:"reason"`
}

// SchemaChange is the answer for one exported definition (Type), or for the declarations outside them (no Type).
// A breaking change that is not a removal names in Field the path the new definition rejects. Witness is the JSON
// data the old definition accepts and the new one rejects. It holds values, so it is never written out.
type SchemaChange struct {
	Kind    string `json:"kind"`
	Class   string `json:"class"`
	Type    string `json:"type,omitempty"`
	Field   string `json:"field,omitempty"`
	OldLine int    `json:"old_line,omitempty"`
	NewLine int    `json:"new_line,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Witness []byte `json:"-"`

	defaults []string
}

// The states, classes and reasons of a SchemaDiff.
const (
	SchemaCompared = "compared"
	SchemaUnknown  = "unknown"
)

const (
	deltaMaxBytes      = 2 << 20 // per side
	deltaMaxCandidates = 256     // per definition
	deltaMaxNodes      = 4096    // generator steps per definition
	deltaMaxDepth      = 8
)

type deltaSide struct {
	value cue.Value
	defs  map[string][]ast.Decl // exported definitions
	decls map[string][]ast.Decl // every other named top-level declaration, imports included
	loose []ast.Decl            // embeddings, comprehensions, patterns: they can touch any definition
	free  map[*ast.Ident]bool   // identifiers the file does not resolve
}

// DiffSchema says for each exported definition of before whether data it accepted is still accepted by after.
func DiffSchema(ctx context.Context, before, after []byte) SchemaDiff {
	cc := cuecontext.New()
	var sides [2]deltaSide
	var unread []SchemaUnread
	for i, src := range [][]byte{before, after} {
		side, reason := readDeltaSide(cc, src)
		if reason != "" {
			unread = append(unread, SchemaUnread{Side: []string{"before", "after"}[i], Reason: reason})
		}
		sides[i] = side
	}
	if len(unread) > 0 {
		return SchemaDiff{State: SchemaUnknown, Unread: unread}
	}
	old, new := sides[0], sides[1]
	changes := []SchemaChange{}
	names := slices.Sorted(maps.Keys(old.defs))
	for name := range new.defs {
		if old.defs[name] == nil {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, name := range names {
		if ctx.Err() != nil {
			return SchemaDiff{State: SchemaUnknown}
		}
		c := SchemaChange{Type: name, OldLine: declLine(old.defs[name]), NewLine: declLine(new.defs[name])}
		switch {
		// An embedding or comprehension may declare the name the other side writes as a field.
		case new.defs[name] == nil && len(new.loose) > 0, old.defs[name] == nil && len(old.loose) > 0:
			c.Kind, c.Class, c.Reason = "DEFINITION_UNKNOWN", SchemaUnknown, "outside_definition"
		case new.defs[name] == nil:
			c.Kind, c.Class = "DEFINITION_REMOVED", "breaking"
		case old.defs[name] == nil:
			c.Kind, c.Class = "DEFINITION_ADDED", "safe"
		default:
			judgeDefinition(ctx, cc, old, new, &c)
		}
		changes = append(changes, c)
		for _, path := range c.defaults {
			changes = append(changes, SchemaChange{Kind: "default-changed", Class: "safe", Type: name, Field: path,
				OldLine: c.OldLine, NewLine: c.NewLine})
		}
		changes[len(changes)-1-len(c.defaults)].defaults = nil
	}
	if outsideSyntax(old) != outsideSyntax(new) {
		changes = append(changes, SchemaChange{Kind: "TOP_LEVEL_CHANGED", Class: SchemaUnknown, Reason: "outside_definition"})
	}
	return SchemaDiff{State: SchemaCompared, Changes: changes}
}

func readDeltaSide(cc *cue.Context, src []byte) (deltaSide, string) {
	side := deltaSide{defs: map[string][]ast.Decl{}, decls: map[string][]ast.Decl{}, free: map[*ast.Ident]bool{}}
	if len(src) > deltaMaxBytes {
		return side, "read_limit"
	}
	f, refused, err := parseCUE("schema.cue", src)
	if refused != "" {
		return side, "read_limit"
	}
	if err != nil {
		return side, "syntax_error"
	}
	for spec := range f.ImportSpecs() {
		path, err := literal.Unquote(spec.Path.Value)
		first, _, _ := strings.Cut(path, "/")
		if err != nil || strings.Contains(first, ".") {
			return side, "load_failed"
		}
		name := path[strings.LastIndexAny(path, "/:")+1:]
		if spec.Name != nil {
			name = spec.Name.Name
		}
		side.decls[name] = append(side.decls[name], &ast.ImportDecl{Specs: []*ast.ImportSpec{spec}})
		if v := cc.CompileString("import " + spec.Path.Value + "\n_x: " + path[strings.LastIndex(path, "/")+1:]); v.Err() != nil {
			return side, "load_failed"
		}
	}
	for _, id := range f.Unresolved {
		side.free[id] = true
	}
	for _, d := range f.Decls {
		switch x := d.(type) {
		case *ast.Package, *ast.ImportDecl, *ast.CommentGroup, *ast.Attribute:
		case *ast.Field:
			label := x.Label
			if a, ok := label.(*ast.Alias); ok {
				label, _ = a.Expr.(ast.Label)
			}
			name, _, err := ast.LabelName(label)
			id, isIdent := label.(*ast.Ident)
			switch {
			case err != nil:
				side.loose = append(side.loose, d)
			case isIdent && strings.HasPrefix(id.Name, "#"):
				side.defs[name] = append(side.defs[name], d)
			default:
				side.decls[name] = append(side.decls[name], d)
			}
		case *ast.LetClause:
			side.decls[x.Ident.Name] = append(side.decls[x.Ident.Name], d)
		case *ast.Alias:
			side.decls[x.Ident.Name] = append(side.decls[x.Ident.Name], d)
		default:
			side.loose = append(side.loose, d)
		}
	}
	side.value = cc.CompileBytes(src)
	return side, ""
}

func declLine(decls []ast.Decl) int {
	if len(decls) == 0 {
		return 0
	}
	return decls[0].Pos().Line()
}

func declSyntax(decls []ast.Decl) string {
	var b strings.Builder
	for _, d := range decls {
		// The formatter panics on a comprehension that is not inside a file.
		out, err := format.Node(&ast.File{Decls: []ast.Decl{d}})
		if err != nil {
			return "?"
		}
		b.Write(out)
		b.WriteByte('\n')
	}
	return b.String()
}

// outsideSyntax is the text of every top-level declaration that is not an exported definition or an import.
func outsideSyntax(s deltaSide) string {
	var parts []string
	for _, decls := range s.decls {
		if _, imported := decls[0].(*ast.ImportDecl); !imported {
			parts = append(parts, declSyntax(decls))
		}
	}
	slices.Sort(parts)
	return strings.Join(parts, "") + declSyntax(s.loose)
}

// closure is the definition and every declaration it references by name. unread says that one of them names
// something the file does not declare.
func (s deltaSide) closure(name string) (decls []ast.Decl, unread bool) {
	seen := map[string]bool{name: true}
	queue := append(slices.Clone(s.defs[name]), s.loose...)
	for i := 0; i < len(queue); i++ {
		ast.Walk(queue[i], func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			next := append(slices.Clone(s.defs[id.Name]), s.decls[id.Name]...)
			if len(next) == 0 {
				unread = unread || s.free[id] && !predeclared(id.Name)
			} else if !seen[id.Name] {
				seen[id.Name] = true
				queue = append(queue, next...)
			}
			return true
		}, nil)
	}
	return queue, unread
}

func predeclared(name string) bool {
	switch name {
	case "_", "_|_", "bool", "int", "float", "number", "string", "bytes", "null", "true", "false",
		"len", "close", "and", "or", "div", "mod", "quo", "rem", "self",
		"uint", "uint8", "uint16", "uint32", "uint64", "uint128",
		"int8", "int16", "int32", "int64", "int128", "rune", "float32", "float64":
		return true
	}
	return strings.HasPrefix(name, "__")
}

func judgeDefinition(ctx context.Context, cc *cue.Context, old, new deltaSide, c *SchemaChange) {
	before, unreadBefore := old.closure(c.Type)
	after, unreadAfter := new.closure(c.Type)
	c.Kind, c.Class = "DEFINITION_CHANGED", SchemaUnknown
	if unreadBefore || unreadAfter {
		c.Reason = "incomplete_value"
		return
	}
	if declSyntax(before) == declSyntax(after) {
		c.Kind, c.Class = "DEFINITION_UNCHANGED", "safe"
		return
	}
	path := cue.MakePath(cue.Def(c.Type))
	was, is := old.value.LookupPath(path), new.value.LookupPath(path)
	if !was.Exists() || !is.Exists() {
		c.Reason = "incomplete_value"
		return
	}
	proof := proveCUESafe(cc, old, new, c.Type)
	if proof.safe {
		c.Class, c.defaults = "safe", proof.defaults
		return
	}
	g := newDeltaGen(before)
	candidates := g.values(was, 0)
	accepted := false
	for _, cand := range candidates {
		if ctx.Err() != nil {
			break
		}
		data, err := json.Marshal(cand.value)
		if err != nil {
			continue
		}
		d := cc.CompileBytes(data)
		if d.Err() != nil || was.Unify(d).Validate(cue.Concrete(true)) != nil {
			continue
		}
		accepted = true
		if err := is.Unify(d).Validate(cue.Concrete(true)); err != nil {
			c.Class, c.Field, c.Witness = "breaking", rejectedPath(err, c.Type), data
			if c.Field == "" {
				c.Field = strings.Join(cand.path, ".")
			}
			return
		}
	}
	switch {
	case proof.unproven:
		c.Reason = "unproven-construct"
	case g.truncated || proof.limit:
		c.Reason = "read_limit"
	case !accepted:
		c.Reason = "incomplete_value"
	default:
		c.Reason = "no_counterexample"
	}
}

// rejectedPath is the first field path under the definition that err names. The error's text holds values and
// is never read.
func rejectedPath(err error, definition string) string {
	var paths []string
	for _, e := range cueerrors.Errors(err) {
		p := e.Path()
		if len(p) > 0 && p[0] == definition {
			p = p[1:]
		}
		if len(p) > 0 {
			paths = append(paths, strings.Join(p, "."))
		}
	}
	if len(paths) == 0 {
		return ""
	}
	return slices.Min(paths)
}

type deltaCandidate struct {
	value any
	path  []string // where it differs from the first candidate
}

// deltaGen builds JSON data from a value of the old definition, with the literals the definition writes.
type deltaGen struct {
	numbers   []any
	strings   []any
	nodes     int
	truncated bool
}

func newDeltaGen(decls []ast.Decl) *deltaGen {
	strs, lengths := []string{""}, []int{}
	numbers := []float64{-1000000, -1, 0, 1, 1000000}
	var patterns []string
	for _, d := range decls {
		ast.Walk(d, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.UnaryExpr:
				if lit, ok := x.X.(*ast.BasicLit); ok && (x.Op == token.MAT || x.Op == token.NMAT) {
					if s, err := literal.Unquote(lit.Value); err == nil {
						patterns = append(patterns, s)
					}
				}
			case *ast.BasicLit:
				switch x.Kind {
				case token.STRING:
					if s, err := literal.Unquote(x.Value); err == nil {
						strs = append(strs, s)
					}
				case token.INT, token.FLOAT:
					var info literal.NumInfo
					if literal.ParseNum(x.Value, &info) != nil {
						return true
					}
					v, err := strconv.ParseFloat(info.String(), 64)
					if err != nil || math.Abs(v) > 1<<52 {
						return true
					}
					for _, at := range []float64{v, -v} {
						numbers = append(numbers, at-1, at, at+1)
					}
					if v >= 0 && v <= 64 && v == math.Trunc(v) {
						lengths = append(lengths, int(v))
					}
				}
			}
			return true
		}, nil)
	}
	for _, p := range patterns {
		if re, err := syntax.Parse(p, syntax.Perl); err == nil {
			strs = append(strs, regexSamples(re.Simplify())...)
		}
	}
	strs = append(strs, "a")
	for _, n := range lengths {
		for _, k := range []int{n - 1, n, n + 1} {
			if k > 0 {
				strs = append(strs, strings.Repeat("a", k))
			}
		}
	}
	g := &deltaGen{}
	seen := map[string]bool{}
	for _, s := range strs {
		if !seen[s] {
			seen[s] = true
			g.strings = append(g.strings, s)
		}
	}
	// A float is written with a point so that CUE does not read it as an int.
	slices.Sort(numbers)
	numbers = slices.Compact(numbers)
	for _, v := range numbers {
		if v == math.Trunc(v) {
			g.numbers = append(g.numbers, json.Number(strconv.FormatFloat(v, 'f', 0, 64)))
		}
	}
	for _, v := range append(numbers, -0.5, 0.5, 1.5) {
		s := strconv.FormatFloat(v, 'f', -1, 64)
		if !strings.Contains(s, ".") {
			s += ".0"
		}
		g.numbers = append(g.numbers, json.Number(s))
	}
	return g
}

// regexSamples are a few short strings the expression matches: the ends of each class, each alternative,
// and each repetition at its least and one more.
func regexSamples(re *syntax.Regexp) []string {
	const most = 12
	var out []string
	switch re.Op {
	case syntax.OpLiteral:
		out = []string{string(re.Rune)}
	case syntax.OpCharClass:
		for i := 0; i < len(re.Rune) && i < 8; i += 2 {
			out = append(out, string(re.Rune[i]))
		}
		if n := len(re.Rune); n > 0 {
			out = slices.Insert(out, min(1, len(out)), string(re.Rune[n-1]))
		}
	case syntax.OpAnyChar, syntax.OpAnyCharNotNL:
		out = []string{"a", "0"}
	case syntax.OpCapture:
		out = regexSamples(re.Sub[0])
	case syntax.OpStar, syntax.OpQuest:
		out = append([]string{""}, regexSamples(re.Sub[0])...)
	case syntax.OpPlus:
		sub := regexSamples(re.Sub[0])
		out = slices.Clone(sub)
		for _, s := range sub {
			out = append(out, s+s)
		}
	case syntax.OpConcat:
		out = []string{""}
		for _, part := range re.Sub {
			var next []string
			for _, tail := range regexSamples(part) {
				for _, head := range out {
					if len(next) < most {
						next = append(next, head+tail)
					}
				}
			}
			out = next
		}
	case syntax.OpAlternate:
		for _, part := range re.Sub {
			out = append(out, regexSamples(part)...)
		}
	default:
		out = []string{""}
	}
	return out[:min(len(out), most)]
}

// values are the candidates for v. The first is the one to build a larger value from: the first that v accepts.
func (g *deltaGen) values(v cue.Value, depth int) []deltaCandidate {
	g.nodes++
	if g.nodes > deltaMaxNodes || depth > deltaMaxDepth {
		g.truncated = true
		return nil
	}
	var out []deltaCandidate
	add := func(c deltaCandidate) {
		if len(out) >= deltaMaxCandidates {
			g.truncated = true
			return
		}
		out = append(out, c)
	}
	if op, args := v.Eval().Expr(); op == cue.OrOp {
		for _, arm := range args {
			for _, c := range g.values(arm, depth+1) {
				add(c)
			}
		}
	}
	if d, ok := v.Default(); ok && d.IsConcrete() {
		var x any
		if d.Kind()&(cue.BoolKind|cue.StringKind) != 0 && d.Decode(&x) == nil {
			add(deltaCandidate{value: x})
		}
	}
	kind := v.IncompleteKind()
	if kind&cue.StructKind != 0 {
		for _, c := range g.structs(v, depth) {
			add(c)
		}
	}
	if kind&cue.ListKind != 0 {
		for _, c := range g.lists(v, depth) {
			add(c)
		}
	}
	if kind&cue.StringKind != 0 {
		for _, s := range g.strings {
			add(deltaCandidate{value: s})
		}
	}
	if kind&cue.NumberKind != 0 {
		for _, n := range g.numbers {
			add(deltaCandidate{value: n})
		}
	}
	if kind&cue.BoolKind != 0 {
		add(deltaCandidate{value: true})
		add(deltaCandidate{value: false})
	}
	if kind&cue.NullKind != 0 {
		add(deltaCandidate{value: nil})
	}
	// Move the first accepted candidate to the front.
	for i, c := range out {
		data, err := json.Marshal(c.value)
		if err != nil {
			continue
		}
		if d := v.Context().CompileBytes(data); v.Unify(d).Validate(cue.Concrete(true)) == nil {
			out = append([]deltaCandidate{c}, slices.Delete(out, i, i+1)...)
			break
		}
	}
	return out
}

func under(label string, c deltaCandidate) []string { return append([]string{label}, c.path...) }

func (g *deltaGen) structs(v cue.Value, depth int) []deltaCandidate {
	type field struct {
		name     string
		optional bool
		values   []deltaCandidate
	}
	var fields []field
	it, err := v.Fields(cue.Optional(true))
	if err != nil {
		return nil
	}
	for it.Next() {
		sel := it.Selector()
		if sel.LabelType() != cue.StringLabel {
			continue
		}
		name := sel.Unquoted()
		values := g.values(it.Value(), depth+1)
		fields = append(fields, field{name, sel.ConstraintType() == cue.OptionalConstraint, values})
	}
	minimal, full := map[string]any{}, map[string]any{}
	for _, f := range fields {
		if len(f.values) == 0 {
			continue
		}
		full[f.name] = f.values[0].value
		if !f.optional {
			minimal[f.name] = f.values[0].value
		}
	}
	out := []deltaCandidate{{value: minimal}}
	add := func(base map[string]any, path []string, name string, value any, drop bool) {
		if len(out) >= deltaMaxCandidates {
			g.truncated = true
			return
		}
		m := maps.Clone(base)
		if drop {
			delete(m, name)
		} else {
			m[name] = value
		}
		out = append(out, deltaCandidate{m, path})
	}
	if len(full) > len(minimal) {
		out = append(out, deltaCandidate{value: full})
	}
	// Every field is tried at its first value and left out before any field is varied further.
	for _, f := range fields {
		if f.optional && len(f.values) > 0 {
			add(minimal, []string{f.name}, f.name, f.values[0].value, false)
		}
		add(minimal, []string{f.name}, f.name, nil, true)
		add(full, []string{f.name}, f.name, nil, true)
	}
	extra := "extra"
	for _, taken := full[extra]; taken; _, taken = full[extra] {
		extra += "x"
	}
	extras := []any{json.Number("1"), "", true, map[string]any{}}
	if pattern := v.LookupPath(cue.MakePath(cue.AnyString)); pattern.Exists() {
		for _, c := range g.values(pattern, depth+1) {
			extras = append(extras, c.value)
		}
	}
	for _, x := range extras {
		add(minimal, []string{extra}, extra, x, false)
	}
	for _, f := range fields {
		for _, c := range f.values[min(1, len(f.values)):] {
			add(minimal, under(f.name, c), f.name, c.value, false)
			if len(full) > len(minimal) {
				add(full, under(f.name, c), f.name, c.value, false)
			}
		}
	}
	return out
}

func (g *deltaGen) lists(v cue.Value, depth int) []deltaCandidate {
	var fixed [][]deltaCandidate
	if it, err := v.List(); err == nil {
		for it.Next() && len(fixed) < 16 {
			fixed = append(fixed, g.values(it.Value(), depth+1))
		}
	}
	base := []any{}
	for _, values := range fixed {
		if len(values) > 0 {
			base = append(base, values[0].value)
		}
	}
	out := []deltaCandidate{{value: base}}
	for i, values := range fixed {
		for _, c := range values[min(1, len(values)):] {
			if len(base) != len(fixed) || len(out) >= deltaMaxCandidates {
				break
			}
			list := slices.Clone(base)
			list[i] = c.value
			out = append(out, deltaCandidate{list, under(strconv.Itoa(i), c)})
		}
	}
	if rest := v.LookupPath(cue.MakePath(cue.AnyIndex)); rest.Exists() {
		at := strconv.Itoa(len(base))
		values := g.values(rest, depth+1)
		for _, c := range values {
			if len(out) >= deltaMaxCandidates {
				g.truncated = true
				break
			}
			out = append(out, deltaCandidate{append(slices.Clone(base), c.value), under(at, c)})
		}
		if len(values) > 0 {
			x := values[0].value
			out = append(out, deltaCandidate{append(slices.Clone(base), x, x), []string{at}})
		}
	}
	return out
}
