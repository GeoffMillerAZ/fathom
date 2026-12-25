package cuelang

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/format"
	"cuelang.org/go/cue/literal"
	"cuelang.org/go/cue/token"
)

// proofShape is the part of a definition the proof can read. A construct outside that list is opaque, and two
// opaque shapes are only compared by their text.
type proofShape struct {
	kind   int
	fields map[string]proofField // struct
	open   bool                  // struct
	elems  []*proofShape         // list
	rest   *proofShape           // open list
	arms   []scalarArm           // scalar: its disjunction, without default marks
	set    string                // the text of an opaque shape
	full   string                // scalar as written
	alone  bool                  // opaque text that names nothing the file declares
}

// scalarArm is one conjunction of scalar atoms.
type scalarArm []scalarAtom

type scalarAtom struct {
	src  string
	kind cue.Kind // of a bound, from its literal; cue.BottomKind leaves it to cue
}

func atomShape(src string, kind cue.Kind) *proofShape {
	return &proofShape{kind: shapeScalar, full: src, arms: []scalarArm{{{src, kind}}}}
}

func topShape() *proofShape {
	s := atomShape("_", cue.BottomKind)
	s.kind = shapeTop
	return s
}

type proofField struct {
	marker token.Token // token.ILLEGAL, token.OPTION or token.NOT
	value  *proofShape
}

const (
	shapeOpaque = iota
	shapeTop
	shapeScalar
	shapeStruct
	shapeList
)

type proofReader struct {
	side  deltaSide
	path  map[string]bool // definitions being read
	nodes int
	limit bool
}

func (r *proofReader) opaque(e ast.Expr) *proofShape {
	s := &proofShape{kind: shapeOpaque, set: "?", alone: true}
	if out, err := format.Node(e); err == nil {
		s.set = string(out)
	} else {
		s.alone = false
	}
	ast.Walk(e, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && (!r.side.free[id] || !predeclared(id.Name) || id.Name == "self") {
			s.alone = false
		}
		return true
	}, nil)
	return s
}

// definition is the value of the one declaration of an exported definition.
func (r *proofReader) definition(name string) *proofShape {
	decls := r.side.defs[name]
	if r.side.merge && len(decls) > 1 {
		decls = mergeStructs(decls)
	}
	if len(decls) != 1 || r.path[name] {
		return &proofShape{kind: shapeOpaque}
	}
	f, ok := decls[0].(*ast.Field)
	if !ok || f.Constraint != token.ILLEGAL || f.Alias != nil {
		return &proofShape{kind: shapeOpaque}
	}
	if _, plain := f.Label.(*ast.Ident); !plain {
		return &proofShape{kind: shapeOpaque}
	}
	r.path[name] = true
	defer delete(r.path, name)
	return r.read(f.Value)
}

// mergeStructs reads plain closed structs written for one definition as the one struct cue unifies them to.
// Anything else is returned as it is.
func mergeStructs(decls []ast.Decl) []ast.Decl {
	merged := &ast.StructLit{}
	for _, d := range decls {
		f, ok := d.(*ast.Field)
		if !ok || f.Constraint != token.ILLEGAL || f.Alias != nil {
			return decls
		}
		body, ok := f.Value.(*ast.StructLit)
		if !ok || slices.ContainsFunc(body.Elts, func(e ast.Decl) bool { _, open := e.(*ast.Ellipsis); return open }) {
			return decls
		}
		merged.Elts = append(merged.Elts, body.Elts...)
	}
	return []ast.Decl{&ast.Field{Label: decls[0].(*ast.Field).Label, Value: merged}}
}

func (r *proofReader) read(e ast.Expr) *proofShape {
	r.nodes++
	if r.nodes > deltaMaxNodes {
		r.limit = true
		return &proofShape{kind: shapeOpaque}
	}
	switch x := e.(type) {
	case *ast.ParenExpr:
		return r.read(x.X)
	case *ast.Ident:
		switch {
		case strings.HasPrefix(x.Name, "#") && r.side.defs[x.Name] != nil:
			return r.definition(x.Name)
		case !r.side.free[x]:
		case x.Name == "_":
			return topShape()
		case x.Name != "_|_" && x.Name != "self" && predeclared(x.Name) && !builtinFunc(x.Name):
			return atomShape(x.Name, cue.BottomKind)
		}
	case *ast.BasicLit:
		return atomShape(x.Value, cue.BottomKind)
	case *ast.UnaryExpr:
		return r.unary(e, x)
	case *ast.BinaryExpr:
		if x.Op != token.AND && x.Op != token.OR {
			break
		}
		var arms [2][]scalarArm
		var full [2]string
		for i, operand := range []ast.Expr{x.X, x.Y} {
			marked := false
			if u, ok := operand.(*ast.UnaryExpr); ok && u.Op == token.MUL && x.Op == token.OR {
				operand, marked = u.X, true
			}
			s := r.read(operand)
			if s.kind != shapeScalar && s.kind != shapeTop {
				return r.opaque(e)
			}
			arms[i], full[i] = s.arms, "("+s.full+")"
			if marked {
				full[i] = "*" + full[i]
			}
		}
		joined := &proofShape{kind: shapeScalar, full: full[0] + " " + x.Op.String() + " " + full[1]}
		if x.Op == token.OR {
			joined.arms = slices.Concat(arms[0], arms[1])
		} else if r.nodes += len(arms[0]) * len(arms[1]); r.nodes <= deltaMaxNodes {
			for _, a := range arms[0] {
				for _, b := range arms[1] {
					joined.arms = append(joined.arms, slices.Concat(a, b))
				}
			}
		}
		if r.nodes > deltaMaxNodes || len(joined.arms) > deltaMaxCandidates {
			r.limit = true
			return &proofShape{kind: shapeOpaque}
		}
		return joined
	case *ast.StructLit:
		return r.structLit(x)
	case *ast.ListLit:
		return r.listLit(x)
	case *ast.CallExpr:
		if id, ok := x.Fun.(*ast.Ident); ok && id.Name == "close" && r.side.free[id] && len(x.Args) == 1 {
			// cue keeps a struct that writes ... open through close() in a definition.
			if s := r.read(x.Args[0]); s.kind == shapeStruct {
				return s
			}
		}
	}
	return r.opaque(e)
}

func builtinFunc(name string) bool {
	switch name {
	case "len", "close", "and", "or", "div", "mod", "quo", "rem":
		return true
	}
	return strings.HasPrefix(name, "__")
}

// unary reads a bound on a literal, or a signed number.
func (r *proofReader) unary(e ast.Expr, x *ast.UnaryExpr) *proofShape {
	operand := x.X
	switch x.Op {
	case token.LSS, token.LEQ, token.GTR, token.GEQ, token.NEQ, token.MAT, token.NMAT:
		if sign, ok := operand.(*ast.UnaryExpr); ok && (sign.Op == token.SUB || sign.Op == token.ADD) {
			operand = sign.X
		}
	case token.SUB, token.ADD:
	default:
		return r.opaque(e)
	}
	lit, ok := operand.(*ast.BasicLit)
	if !ok {
		return r.opaque(e)
	}
	out, err := format.Node(e)
	if err != nil {
		return r.opaque(e)
	}
	kind := cue.BottomKind
	switch {
	case x.Op == token.SUB || x.Op == token.ADD:
	case lit.Kind == token.INT || lit.Kind == token.FLOAT:
		kind = cue.NumberKind
	case lit.Kind == token.TRUE || lit.Kind == token.FALSE:
		kind = cue.BoolKind
	case lit.Kind == token.STRING && strings.HasSuffix(strings.TrimRight(lit.Value, "#"), "'"):
		kind = cue.BytesKind
	case lit.Kind == token.STRING:
		kind = cue.StringKind
	default:
		return r.opaque(e) // != null
	}
	return atomShape(string(out), kind)
}

func (r *proofReader) structLit(x *ast.StructLit) *proofShape {
	s := &proofShape{kind: shapeStruct, fields: map[string]proofField{}}
	for _, d := range x.Elts {
		switch f := d.(type) {
		case *ast.CommentGroup, *ast.Attribute:
		case *ast.Ellipsis:
			if f.Type != nil {
				return r.opaque(x)
			}
			s.open = true
		case *ast.Field:
			var name string
			switch label := f.Label.(type) {
			case *ast.Ident:
				if strings.HasPrefix(label.Name, "#") || strings.HasPrefix(label.Name, "_") {
					return r.opaque(x)
				}
				name = label.Name
			case *ast.BasicLit:
				n, err := literal.Unquote(label.Value)
				if label.Kind != token.STRING || err != nil {
					return r.opaque(x)
				}
				name = n
			default:
				return r.opaque(x)
			}
			if _, twice := s.fields[name]; twice || f.Alias != nil {
				return r.opaque(x)
			}
			s.fields[name] = proofField{f.Constraint, r.read(f.Value)}
		default:
			return r.opaque(x)
		}
	}
	return s
}

func (r *proofReader) listLit(x *ast.ListLit) *proofShape {
	s := &proofShape{kind: shapeList}
	for i, el := range x.Elts {
		switch v := el.(type) {
		case *ast.Ellipsis:
			if i != len(x.Elts)-1 {
				return r.opaque(x)
			}
			s.rest = topShape()
			if v.Type != nil {
				s.rest = r.read(v.Type)
			}
		case *ast.Comprehension:
			return r.opaque(x)
		default:
			s.elems = append(s.elems, r.read(el))
		}
	}
	return s
}

type proofRun struct {
	cc       *cue.Context
	unproven bool
	defaults []string
}

func (p *proofRun) compile(src string) (cue.Value, bool) {
	v := p.cc.CompileString(src)
	return v, v.Err() == nil
}

// concrete says that a field of this shape is filled in when the data leaves it out. Where that is not read, it
// answers unread.
func (p *proofRun) concrete(s *proofShape, unread bool) bool {
	switch s.kind {
	case shapeTop:
		return false
	case shapeScalar:
		v, ok := p.compile(s.full)
		if !ok {
			return unread
		}
		d, _ := v.Default()
		return d.Err() == nil && d.IsConcrete()
	case shapeStruct:
		for _, f := range s.fields {
			if f.marker == token.NOT || f.marker == token.ILLEGAL && !p.concrete(f.value, unread) {
				return false
			}
		}
		return true
	case shapeList:
		return !slices.ContainsFunc(s.elems, func(e *proofShape) bool { return !p.concrete(e, unread) })
	}
	return unread
}

// subset says that every value was accepts is accepted by is.
func (p *proofRun) subset(was, is *proofShape, path []string) bool {
	if is.kind == shapeTop {
		return true
	}
	if was.kind == shapeOpaque || is.kind == shapeOpaque {
		same := was.kind == is.kind && was.alone && is.alone && was.set == is.set
		p.unproven = p.unproven || !same
		return same
	}
	if was.kind != is.kind {
		return false
	}
	switch was.kind {
	case shapeScalar:
		for _, a := range was.arms {
			if !p.covered(a, is.arms) {
				return false
			}
		}
		p.defaultChange(was, is, path)
		return true
	case shapeStruct:
		return p.structSubset(was, is, path)
	case shapeList:
		if is.rest == nil && (was.rest != nil || len(was.elems) != len(is.elems)) || len(is.elems) > len(was.elems) {
			return false
		}
		ok := true
		for i, e := range was.elems {
			to := is.rest
			if i < len(is.elems) {
				to = is.elems[i]
			}
			ok = p.subset(e, to, append(path, strconv.Itoa(i))) && ok
		}
		if was.rest != nil {
			ok = p.subset(was.rest, is.rest, append(path, "*")) && ok
		}
		return ok
	}
	return false
}

// arm is the value of one conjunction and the kinds it accepts.
func (p *proofRun) arm(a scalarArm) (cue.Value, cue.Kind, bool) {
	parts := make([]string, len(a))
	kind := cue.TopKind
	for i, atom := range a {
		parts[i] = "(" + atom.src + ")"
		k := atom.kind
		if k == cue.BottomKind {
			v, ok := p.compile(atom.src)
			if !ok {
				p.unproven = true
				return v, 0, false
			}
			k = v.IncompleteKind()
		}
		kind &= k
	}
	v, ok := p.compile(strings.Join(parts, " & "))
	p.unproven = p.unproven || !ok
	return v, kind, ok
}

// covered says that one arm of arms accepts every value of was. Subsume lets a != accept other kinds than its
// literal's, so the kinds are compared first.
func (p *proofRun) covered(was scalarArm, arms []scalarArm) bool {
	before, kind, ok := p.arm(was)
	if !ok {
		return false
	}
	return slices.ContainsFunc(arms, func(a scalarArm) bool {
		after, accepted, ok := p.arm(a)
		return ok && kind&^accepted == 0 && after.Subsume(before, cue.Schema()) == nil
	})
}

// structSubset walks every label of both sides, so an unread construct is found even after a failure.
func (p *proofRun) structSubset(was, is *proofShape, path []string) bool {
	ok := is.open || !was.open
	names := slices.Collect(maps.Keys(was.fields))
	for name := range is.fields {
		if _, both := was.fields[name]; !both {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	top := topShape()
	for _, name := range names {
		a, had := was.fields[name]
		b, has := is.fields[name]
		at := append(path, name)
		switch {
		case !has:
			ok = is.open && ok
			continue
		case had:
			ok = p.subset(a.value, b.value, at) && ok
		case was.open:
			ok = p.subset(top, b.value, at) && ok
		}
		// The data may leave the label out under the old definition, so the new one has to allow that.
		mayLack := !had || a.marker == token.OPTION || a.marker == token.ILLEGAL && p.concrete(a.value, true)
		unchanged := had && a.marker == b.marker && a.value.kind == shapeOpaque && b.value.kind == shapeOpaque &&
			a.value.alone && b.value.alone && a.value.set == b.value.set
		if mayLack && !unchanged && b.marker != token.OPTION && (b.marker == token.NOT || !p.concrete(b.value, false)) {
			ok = false
		}
	}
	return ok
}

// defaultChange records the path of a scalar whose marked default is not the one it had.
func (p *proofRun) defaultChange(was, is *proofShape, path []string) {
	if !strings.Contains(was.full, "*") && !strings.Contains(is.full, "*") {
		return
	}
	read := func(s *proofShape) string {
		v, ok := p.compile(s.full)
		if !ok {
			return "?"
		}
		d, marked := v.Default()
		if !marked || !d.IsConcrete() {
			return ""
		}
		out, err := d.MarshalJSON()
		if err != nil {
			return "?"
		}
		return string(out)
	}
	if read(was) != read(is) {
		p.defaults = append(p.defaults, strings.Join(path, "."))
	}
}

type cueProof struct {
	safe, unproven, limit bool
	defaults              []string // paths, sorted; only when safe
}

// proveCUESafe says that the structure of a definition proves that every value old accepts is accepted by new.
// Not safe says nothing about a break.
func proveCUESafe(cc *cue.Context, old, new deltaSide, name string) cueProof {
	// A top-level embedding or comprehension can touch any definition, and a file that does not load accepts nothing.
	if len(old.loose) > 0 || len(new.loose) > 0 {
		return cueProof{unproven: true}
	}
	if new.value.Validate() != nil {
		return cueProof{}
	}
	before := &proofReader{side: old, path: map[string]bool{}}
	after := &proofReader{side: new, path: map[string]bool{}}
	was, is := before.definition(name), after.definition(name)
	run := &proofRun{cc: cc}
	safe := run.subset(was, is, nil)
	if before.limit || after.limit {
		return cueProof{limit: true}
	}
	if !safe {
		return cueProof{unproven: run.unproven}
	}
	slices.Sort(run.defaults)
	return cueProof{safe: true, defaults: run.defaults}
}
