package change

import (
	"cmp"
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// Steps of a pack, in the order they fill the budget. Provisional.
const (
	PackAnchorStep   = "anchor"
	PackHeaderStep   = "header"
	PackBodyStep     = "body"
	PackReferrerStep = "referrer"
)

// packAnchorShare is the part of the budget, one in this many, that TypeScript
// and JavaScript anchors take before the headers.
const packAnchorShare = 2

// Reasons an anchor or a file has no spans, beyond the tree reader's own.
const (
	packNotGo         = "not-go"
	packSyntax        = "syntax"
	packNotInTree     = "not-in-tree"
	packNoDeclaration = "no-declaration"
)

// PackAnchor is lines Line to EndLine of one tree file. Declarations of a lower
// Rank fill the budget first. Provisional.
type PackAnchor struct {
	Path          string
	Line, EndLine int
	Rank          int
}

// PackSpan is whole lines of one file. Candidate says that a name match chose
// it and nothing proved that the name means it. Partial says that the lines are
// those around an anchor of a declaration that Omitted lists whole.
// Provisional.
type PackSpan struct {
	Path      string           `json:"path"`
	Range     lang.SourceRange `json:"range"`
	Address   string           `json:"address"`
	Step      string           `json:"step"`
	Bytes     int              `json:"bytes"`
	Candidate bool             `json:"candidate"`
	Partial   bool             `json:"partial,omitempty"`
}

// PackGap is a file that was not read, or a place where the closure stopped,
// or an anchor no declaration holds. Line is 0 for a whole file. Provisional.
type PackGap struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

// PackPlanResult is the pack. Spans are in the order they were taken and
// Omitted in the order they did not fit. Provisional.
type PackPlanResult struct {
	Budget    int
	Used      int
	FilesRead int
	Spans     []PackSpan
	Omitted   []PackSpan
	Unread    []PackGap
	Stops     []PackGap
	Unheld    []PackGap
}

// packDecl is one top-level declaration, a spec of a grouped one. The offsets
// are of whole lines. header ends where body starts; body is empty when the
// declaration has none.
type packDecl struct {
	file               *packFile
	node               ast.Node
	name, recv         string
	members            []string // fields and interface methods of a type
	line, endLine      int
	start, header, end int
	bodyStart          int
	parent             *packDecl // the class of a script method
	isDefault          bool
	code               int // first line after the doc comment, or 0 for start
}

type packFile struct {
	path, dir, pkg string
	src            []byte
	index          lang.SourceIndex
	fset           *token.FileSet
	imports        []*ast.ImportSpec
	decls          []*packDecl
	script         *packScript // nil for Go
}

// packRef is one name a declaration writes. qualifier is the name before the
// dot, when that is a plain identifier.
type packRef struct {
	name, qualifier string
	selector        bool
}

type packer struct {
	ctx    context.Context
	fsys   fs.FS
	tree   compose.Tree
	reader *lang.Reader
	files  map[string]*packFile
	unread map[string]string
	goDirs map[string][]string
	edges  map[string][]deps.Edge
	addrs  map[*packFile]map[string]string
	out    PackPlanResult
	taken  map[string][][2]int
	// asked is the anchors of each held declaration.
	asked map[*packDecl][]PackAnchor
	// scriptTried is the Python, TypeScript and JavaScript files parsed or
	// refused.
	scriptTried map[string]bool
}

// PlanPack lists the spans of Go, Python, TypeScript and JavaScript source worth reading before a change at the
// anchors, under budget bytes. The order is fixed: the declarations that hold
// the anchors, then the headers of the declarations in the same package or in
// imported in-tree packages whose names they write, then those declarations'
// bodies, then the headers of the declarations that name an anchored one. A
// span is taken whole or listed in Omitted. An anchored declaration that is
// listed there also gives the whole lines around its anchors, marked Partial,
// in at most half the budget each, or the first anchored line alone when that
// is larger and fits. The first of bounds, if given,
// replaces lang.DefaultTreeBounds for the tree read; a zero Deadline sets
// none beyond ctx. A large TypeScript or JavaScript anchor comes after
// the headers, and their headers leave out doc comments. Provisional.
func PlanPack(ctx context.Context, repo *os.Root, anchors []PackAnchor, budget int, bounds ...lang.TreeBounds) (PackPlanResult, error) {
	p, err := newPacker(ctx, repo, bounds...)
	if err != nil {
		return PackPlanResult{}, err
	}
	defer p.reader.Close()
	return p.plan(anchors, budget)
}

// newPacker reads the tree of repo.
func newPacker(ctx context.Context, repo *os.Root, bounds ...lang.TreeBounds) (*packer, error) {
	read := lang.DefaultTreeBounds()
	if len(bounds) > 0 {
		read = bounds[0]
	}
	dependencies, err := deps.New()
	if err != nil {
		return nil, err
	}
	tree, err := compose.ReadTree(ctx, repo, compose.ReadOptions{
		Reader: dependencies,
		Kinds:  compose.Kinds{Deps: true, DepsKinds: []string{"import"}},
		Limits: compose.Limits{Entries: read.Entries, Files: read.Files, Bytes: read.Bytes, FileBytes: lang.DefaultMaxFileBytes},
	})
	if err != nil {
		return nil, err
	}
	reader, err := lang.New()
	if err != nil {
		return nil, err
	}
	p := &packer{
		ctx: ctx, fsys: repo.FS(), tree: tree, reader: reader,
		files: map[string]*packFile{}, unread: map[string]string{}, goDirs: map[string][]string{},
		edges: map[string][]deps.Edge{}, addrs: map[*packFile]map[string]string{}, taken: map[string][][2]int{},
		scriptTried: map[string]bool{}, asked: map[*packDecl][]PackAnchor{},
	}
	for _, name := range tree.Inventory {
		if strings.HasSuffix(name, ".go") {
			p.goDirs[path.Dir(name)] = append(p.goDirs[path.Dir(name)], name)
		}
	}
	for _, fd := range tree.Deps {
		p.edges[fd.Path] = fd.Edges
	}
	return p, nil
}

// plan packs the anchors from what p has read, and may be called again.
func (p *packer) plan(anchors []PackAnchor, budget int) (PackPlanResult, error) {
	ctx := p.ctx
	p.out = PackPlanResult{Budget: budget, Unheld: []PackGap{}}
	clear(p.asked)
	held := p.anchored(anchors)
	var goHeld []*packDecl
	for _, d := range held {
		if d.file.script == nil {
			goHeld = append(goHeld, d)
		}
	}
	named := append(p.named(goHeld), p.packScriptCandidates(held)...)
	referrers := append(p.referrers(goHeld), p.scriptReferrers(held)...)
	// A late anchor that the headers leave no room for takes its window before
	// them in a new fill.
	for windowed := map[*packDecl]bool{}; !p.fill(held, named, referrers, windowed); {
	}
	if err := ctx.Err(); err != nil {
		return PackPlanResult{}, err
	}
	p.finish(held)
	return p.out, nil
}

// fill takes the spans in order. It reports false, and marks the anchor in
// windowed, when a late anchor turns out not to fit.
func (p *packer) fill(held, named, referrers []*packDecl, windowed map[*packDecl]bool) bool {
	p.out.Used, p.out.Spans, p.out.Omitted = 0, []PackSpan{}, []PackSpan{}
	clear(p.taken)
	// A TypeScript or JavaScript anchor that would fill more than its share of
	// the budget waits until the headers of the names it writes are in.
	late := p.takeAnchors(held, windowed)
	// A method needs its class header too.
	headed := map[*packDecl]bool{}
	head := func(d *packDecl) {
		if !headed[d] && !slices.Contains(late, d.parent) {
			headed[d] = true
			p.take(d, PackHeaderStep, d.headStart(), d.header, true)
		}
	}
	for _, d := range held {
		if d.parent != nil {
			head(d.parent)
		}
	}
	for _, d := range named {
		if d.parent != nil {
			head(d.parent)
		}
		head(d)
	}
	for _, d := range late {
		switch {
		case p.fits(d):
			p.take(d, PackAnchorStep, d.start, d.end, false)
		case !p.holdsAsked(d):
			windowed[d] = true
			return false
		}
	}
	for _, d := range named {
		if d.bodyStart < d.end {
			p.take(d, PackBodyStep, d.bodyStart, d.end, true)
		}
	}
	for _, d := range referrers {
		p.take(d, PackReferrerStep, d.headStart(), d.header, true)
	}
	return true
}

// takeAnchors takes each anchored declaration whole, or lists it as omitted and
// takes a window for each of its anchors, in the order of their ranks. It
// returns the late ones.
func (p *packer) takeAnchors(held []*packDecl, windowed map[*packDecl]bool) []*packDecl {
	type ask struct {
		d *packDecl
		a PackAnchor
	}
	var asks []ask
	for _, d := range held {
		for _, a := range p.asked[d] {
			asks = append(asks, ask{d, a})
		}
	}
	// held is in rank order, so a stable sort keeps the order of declarations.
	slices.SortStableFunc(asks, func(a, b ask) int { return cmp.Compare(a.a.Rank, b.a.Rank) })
	var late []*packDecl
	seen, cut := map[*packDecl]bool{}, map[*packDecl]bool{}
	for _, k := range asks {
		d := k.d
		if !seen[d] {
			seen[d] = true
			fits := p.fits(d)
			switch {
			case fits && !windowed[d] && d.code > 0 && p.out.Used+d.end-d.start > p.out.Budget/packAnchorShare:
				late = append(late, d)
			case fits && !windowed[d]:
				p.take(d, PackAnchorStep, d.start, d.end, false)
			case !p.inWholeSpan(d) || !p.holdsAsked(d):
				p.out.Omitted = append(p.out.Omitted, p.span(d, PackAnchorStep, d.start, d.end, false))
				cut[d] = true
			}
		}
		if cut[d] {
			p.window(d, k.a)
		}
	}
	return late
}

func (p *packer) fits(d *packDecl) bool {
	return d.end-d.start <= p.out.Budget-p.out.Used && !p.overlaps(d.file.path, d.start, d.end)
}

func (p *packer) overlaps(name string, start, end int) bool {
	return slices.ContainsFunc(p.taken[name], func(t [2]int) bool { return start < t[1] && end > t[0] })
}

// inWholeSpan reports that a span which is not partial has lines of d.
func (p *packer) inWholeSpan(d *packDecl) bool {
	return slices.ContainsFunc(p.out.Spans, func(s PackSpan) bool {
		return !s.Partial && s.Path == d.file.path && d.start < int(s.Range.EndByte) && int(s.Range.StartByte) < d.end
	})
}

// holdsAsked reports that the pack already has every anchored line of d.
func (p *packer) holdsAsked(d *packDecl) bool {
	lines := d.lines()
	return !slices.ContainsFunc(p.asked[d], func(a PackAnchor) bool {
		for n := max(a.Line, d.line); n <= min(a.EndLine, d.endLine); n++ {
			if l := lines[n-d.line]; !p.overlaps(d.file.path, l[0], l[1]) {
				return true
			}
		}
		return false
	})
}

// lines is the offsets of each line of d, newline excluded.
func (d *packDecl) lines() [][2]int {
	var out [][2]int
	for at := d.start; len(out) <= d.endLine-d.line; {
		end := d.file.lineEnd(at)
		out = append(out, [2]int{at, end})
		at = min(end+1, d.end)
	}
	return out
}

// window takes the lines of d at the anchor that the pack lacks, or the first of
// them, then one line up and one down in turn.
func (p *packer) window(d *packDecl, a PackAnchor) {
	lines, name := d.lines(), d.file.path
	free := func(i int) bool { return !p.overlaps(name, lines[i][0], lines[i][1]) }
	i, last := max(a.Line, d.line)-d.line, min(a.EndLine, d.endLine)-d.line
	for i <= last && !free(i) {
		i++
	}
	if i > last {
		return
	}
	j := i
	for j < last && free(j+1) {
		j++
	}
	left := p.out.Budget - p.out.Used
	most := min(left, p.out.Budget/packAnchorShare)
	if lines[j][1]-lines[i][0] > most {
		j = i
	}
	if lines[j][1]-lines[i][0] > left {
		return
	}
	grows := func(k, from, to int) bool {
		return k >= 0 && k < len(lines) && free(k) && lines[to][1]-lines[from][0] <= most
	}
	for grown := true; grown; {
		grown = false
		if i > 0 && grows(i-1, i-1, j) {
			i, grown = i-1, true
		}
		if j+1 < len(lines) && grows(j+1, i, j+1) {
			j, grown = j+1, true
		}
	}
	out := p.span(d, PackAnchorStep, lines[i][0], lines[j][1], false)
	out.Partial = true
	p.add(out)
}

// load parses one Go file of the tree once. A file that cannot be read or
// parsed is unread and gives nil.
func (p *packer) load(name string) *packFile {
	if f, ok := p.files[name]; ok {
		return f
	}
	p.files[name] = nil
	f := p.loadSource(name)
	if f == nil {
		return nil
	}
	if python, ok := scriptExt(name); ok {
		p.scriptTried[name] = true
		if reason := p.loadScript(f, python); reason != "" {
			p.unread[name] = reason
			return nil
		}
		p.files[name] = f
		return f
	}
	src := f.src
	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, name, src, parser.ParseComments)
	if err != nil {
		p.unread[name] = packSyntax
		return nil
	}
	f.pkg, f.fset, f.imports = parsed.Name.Name, fset, parsed.Imports
	for _, decl := range parsed.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			out := f.decl(d, d.Doc, d.Pos(), d.End())
			out.name = d.Name.Name
			if d.Recv != nil && len(d.Recv.List) > 0 {
				out.recv = receiverName(d.Recv.List[0].Type)
			}
			if d.Body != nil {
				f.split(out, d.Body.Lbrace)
			}
		case *ast.GenDecl:
			if d.Tok == token.IMPORT {
				continue
			}
			for _, spec := range d.Specs {
				doc, from, to := d.Doc, d.Pos(), d.End()
				if d.Lparen.IsValid() {
					from, to = spec.Pos(), spec.End()
					switch s := spec.(type) {
					case *ast.TypeSpec:
						doc = s.Doc
					case *ast.ValueSpec:
						doc = s.Doc
					}
				}
				switch s := spec.(type) {
				case *ast.TypeSpec:
					out := f.decl(s, doc, from, to)
					out.name = s.Name.Name
					var fields *ast.FieldList
					switch t := s.Type.(type) {
					case *ast.StructType:
						fields = t.Fields
					case *ast.InterfaceType:
						fields = t.Methods
					}
					if fields != nil {
						for _, field := range fields.List {
							for _, n := range field.Names {
								out.members = append(out.members, n.Name)
							}
						}
						f.split(out, fields.Opening)
					}
				case *ast.ValueSpec:
					// One declaration per spec, found by any of its names.
					out := f.decl(s, doc, from, to)
					out.name = s.Names[0].Name
					for _, n := range s.Names[1:] {
						out.members = append(out.members, n.Name)
					}
					if len(s.Values) > 0 {
						switch v := s.Values[0].(type) {
						case *ast.CompositeLit:
							f.split(out, v.Lbrace)
						case *ast.FuncLit:
							f.split(out, v.Body.Lbrace)
						}
					}
				}
			}
		}
	}
	p.files[name] = f
	return f
}

func receiverName(e ast.Expr) string {
	for {
		switch t := e.(type) {
		case *ast.StarExpr:
			e = t.X
		case *ast.IndexExpr:
			e = t.X
		case *ast.IndexListExpr:
			e = t.X
		case *ast.ParenExpr:
			e = t.X
		case *ast.Ident:
			return t.Name
		default:
			return ""
		}
	}
}

// lineStart and lineEnd widen an offset to its line, newline excluded.
func (f *packFile) lineStart(offset int) int {
	for offset > 0 && f.src[offset-1] != '\n' {
		offset--
	}
	return offset
}

func (f *packFile) lineEnd(offset int) int {
	for offset < len(f.src) && f.src[offset] != '\n' {
		offset++
	}
	return offset
}

func (f *packFile) offset(pos token.Pos) int { return f.fset.File(pos).Offset(pos) }

// line is the authored line of pos, which no //line directive moves.
func (f *packFile) line(pos token.Pos) int { return f.fset.PositionFor(pos, false).Line }

func (f *packFile) decl(node ast.Node, doc *ast.CommentGroup, from, to token.Pos) *packDecl {
	first := from
	if doc != nil {
		first = doc.Pos()
	}
	d := &packDecl{file: f, node: node, line: f.line(first), endLine: f.line(to - 1),
		start: f.lineStart(f.offset(first)), end: f.lineEnd(f.offset(to - 1))}
	d.header, d.bodyStart = d.end, d.end
	f.decls = append(f.decls, d)
	return d
}

// split ends the header at the line of the body's opening brace.
func (f *packFile) split(d *packDecl, brace token.Pos) {
	if at := f.lineEnd(f.offset(brace)); at < d.end {
		d.header, d.bodyStart = at, at+1
	}
}

// anchored is the declarations that hold a line of an anchor, in rank, path and
// line order.
func (p *packer) anchored(anchors []PackAnchor) []*packDecl {
	rank := map[*packDecl]int{}
	var out []*packDecl
	for _, a := range anchors {
		gap := func(reason string) {
			p.out.Unheld = append(p.out.Unheld, PackGap{Path: a.Path, Line: a.Line, Reason: reason})
		}
		language := packLanguage(a.Path)
		if language == "" {
			gap(packNotGo)
			continue
		}
		if !slices.Contains(packGradedLanguages, language) {
			gap(packUnmeasured)
			continue
		}
		if !p.listed(a.Path) {
			gap(packNotInTree)
			continue
		}
		f := p.load(a.Path)
		if f == nil {
			gap(p.unread[a.Path])
			continue
		}
		found := false
		for _, d := range f.decls {
			if d.line <= a.EndLine && d.endLine >= a.Line && !f.onlyMembers(d, a) {
				found = true
				p.asked[d] = append(p.asked[d], a)
				if old, ok := rank[d]; !ok {
					rank[d] = a.Rank
					out = append(out, d)
				} else {
					rank[d] = min(old, a.Rank)
				}
			}
		}
		if !found {
			gap(packNoDeclaration)
		}
	}
	slices.SortFunc(out, func(a, b *packDecl) int {
		return cmp.Or(cmp.Compare(rank[a], rank[b]), cmp.Compare(a.file.path, b.file.path), cmp.Compare(a.start, b.start))
	})
	return out
}

// onlyMembers reports that every line the anchor has in the class d is in one
// of its methods, which then hold the anchor.
func (f *packFile) onlyMembers(d *packDecl, a PackAnchor) bool {
	for line := max(a.Line, d.line); line <= min(a.EndLine, d.endLine); line++ {
		if !slices.ContainsFunc(f.decls, func(m *packDecl) bool {
			return m.parent == d && m.line <= line && m.endLine >= line
		}) {
			return false
		}
	}
	return true
}

// imports maps the names a file gives its in-tree imports to their
// directories. Dot imports are under ".".
func (p *packer) imports(f *packFile) map[string][]string {
	out := map[string][]string{}
	for _, spec := range f.imports {
		written, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		for _, e := range p.edges[f.path] {
			if e.Raw != written || e.Resolution != deps.ResolvedDirectory {
				continue
			}
			name := ""
			if spec.Name != nil {
				name = spec.Name.Name
			} else {
				name = p.packageName(e.To)
			}
			if name != "" && name != "_" && !slices.Contains(out[name], e.To) {
				out[name] = append(out[name], e.To)
			}
		}
	}
	return out
}

func (p *packer) packageName(dir string) string {
	for _, name := range p.goDirs[dir] {
		if !strings.HasSuffix(name, "_test.go") {
			if f := p.load(name); f != nil {
				return f.pkg
			}
		}
	}
	return ""
}

// refs lists the names a declaration writes, without those the parser binds to
// something declared inside it.
func refs(d *packDecl) []packRef {
	seen := map[packRef]bool{}
	selected := map[*ast.Ident]bool{}
	var out []packRef
	add := func(r packRef) {
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	local := func(id *ast.Ident) bool {
		if id.Obj == nil {
			return false
		}
		at := id.Obj.Pos()
		return at >= d.node.Pos() && at < d.node.End()
	}
	ast.Inspect(d.node, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			selected[x.Sel] = true
			r := packRef{name: x.Sel.Name, selector: true}
			if q, ok := x.X.(*ast.Ident); ok && !local(q) {
				r.qualifier = q.Name
			}
			add(r)
		case *ast.Ident:
			if !selected[x] && !local(x) && x.Name != "_" {
				add(packRef{name: x.Name})
			}
		}
		return true
	})
	return out
}

// named is the declarations whose names the anchored ones write: first those
// written directly or through an import name, then the methods and members a
// selector may mean, the least ambiguous and smallest first.
func (p *packer) named(held []*packDecl) []*packDecl {
	type rank struct{ tier, ambiguity int }
	ranks := map[*packDecl]rank{}
	isHeld := map[*packDecl]bool{}
	for _, d := range held {
		isHeld[d] = true
	}
	note := func(found []*packDecl, tier int) {
		for _, d := range found {
			r := rank{tier, len(found)}
			old, ok := ranks[d]
			if !isHeld[d] && (!ok || cmp.Or(cmp.Compare(r.tier, old.tier), cmp.Compare(r.ambiguity, old.ambiguity)) < 0) {
				ranks[d] = r
			}
		}
	}
	for _, from := range held {
		f := from.file
		imports := p.imports(f)
		dirs := []string{f.dir}
		for _, name := range p.goDirs[f.dir] {
			if other := p.load(name); other != nil && other.pkg == f.pkg {
				for _, found := range p.imports(other) {
					dirs = append(dirs, found...)
				}
			}
		}
		slices.Sort(dirs)
		dirs = slices.Compact(dirs)
		test := strings.HasSuffix(f.path, "_test.go")
		for _, r := range refs(from) {
			plain := func(dir, pkg string, withTests bool) []*packDecl {
				return p.find(dir, pkg, withTests, func(d *packDecl) bool {
					return d.recv == "" && (d.name == r.name || d.isValue() && slices.Contains(d.members, r.name))
				})
			}
			switch {
			case !r.selector:
				found := plain(f.dir, f.pkg, test)
				for _, dir := range imports["."] {
					found = append(found, plain(dir, "", false)...)
				}
				note(found, 0)
			case len(imports[r.qualifier]) > 0:
				var found []*packDecl
				for _, dir := range imports[r.qualifier] {
					found = append(found, plain(dir, "", false)...)
				}
				note(found, 0)
			default:
				var found []*packDecl
				for _, dir := range dirs {
					pkg, withTests := "", false
					if dir == f.dir {
						pkg, withTests = f.pkg, test
					} else if !ast.IsExported(r.name) {
						continue
					}
					found = append(found, p.find(dir, pkg, withTests, func(d *packDecl) bool {
						return d.recv != "" && d.name == r.name || !d.isValue() && slices.Contains(d.members, r.name)
					})...)
				}
				note(found, 1)
			}
		}
	}
	out := make([]*packDecl, 0, len(ranks))
	for d := range ranks {
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b *packDecl) int {
		return cmp.Or(cmp.Compare(ranks[a].tier, ranks[b].tier), cmp.Compare(ranks[a].ambiguity, ranks[b].ambiguity),
			cmp.Compare(a.header-a.start, b.header-b.start),
			cmp.Compare(a.file.path, b.file.path), cmp.Compare(a.node.Pos(), b.node.Pos()))
	})
	return out
}

func (d *packDecl) isValue() bool {
	_, ok := d.node.(*ast.ValueSpec)
	return ok
}

// find lists the declarations of a directory that match. An empty pkg takes
// every package but the external test one.
func (p *packer) find(dir, pkg string, withTests bool, match func(*packDecl) bool) []*packDecl {
	var out []*packDecl
	for _, name := range p.goDirs[dir] {
		if !withTests && strings.HasSuffix(name, "_test.go") {
			continue
		}
		f := p.load(name)
		if f == nil || pkg != "" && f.pkg != pkg {
			continue
		}
		for _, d := range f.decls {
			if match(d) {
				out = append(out, d)
			}
		}
	}
	return out
}

// referrers is the declarations outside the anchored ones that write the name
// of an anchored one, in path and line order.
func (p *packer) referrers(held []*packDecl) []*packDecl {
	isHeld := map[*packDecl]bool{}
	for _, d := range held {
		isHeld[d] = true
	}
	var all []string
	for _, names := range p.goDirs {
		all = append(all, names...)
	}
	slices.Sort(all)
	var out []*packDecl
	for _, name := range all {
		dir := path.Dir(name)
		var near []*packDecl // anchored declarations this file can name
		var imports map[string][]string
		for _, h := range held {
			if h.file.dir == dir {
				near = append(near, h)
				continue
			}
			for _, e := range p.edges[name] {
				if e.Resolution == deps.ResolvedDirectory && e.To == h.file.dir {
					near = append(near, h)
					break
				}
			}
		}
		if len(near) == 0 {
			continue
		}
		f := p.load(name)
		if f == nil {
			continue
		}
		imports = p.imports(f)
		for _, d := range f.decls {
			if isHeld[d] {
				continue
			}
			written := refs(d)
			if slices.ContainsFunc(near, func(h *packDecl) bool {
				same := h.file.dir == f.dir && h.file.pkg == f.pkg
				return slices.ContainsFunc(written, func(r packRef) bool {
					switch {
					case h.recv != "":
						return r.selector && r.name == h.name && (same || ast.IsExported(r.name))
					case r.name != h.name && !(h.isValue() && slices.Contains(h.members, r.name)):
						return false
					case same:
						return !r.selector
					case r.selector:
						return slices.Contains(imports[r.qualifier], h.file.dir)
					}
					return slices.Contains(imports["."], h.file.dir)
				})
			}) {
				out = append(out, d)
			}
		}
	}
	return out
}

// headStart is where the header of a named or naming declaration starts.
func (d *packDecl) headStart() int { return max(d.start, d.code) }

// take adds the span from start to end when it fits, and lists it when not.
// Lines already in the pack are not taken twice.
func (p *packer) take(d *packDecl, step string, start, end int, candidate bool) {
	name := d.file.path
	if p.overlaps(name, start, end) {
		return
	}
	// A body goes in only after its header.
	headerless := step == PackBodyStep && !slices.ContainsFunc(p.taken[name], func(t [2]int) bool { return t[0] == d.headStart() })
	out := p.span(d, step, start, end, candidate)
	if headerless || out.Bytes > p.out.Budget-p.out.Used {
		p.out.Omitted = append(p.out.Omitted, out)
		return
	}
	p.add(out)
}

func (p *packer) span(d *packDecl, step string, start, end int, candidate bool) PackSpan {
	span, _ := d.file.index.Range(start, end)
	return PackSpan{Path: d.file.path, Range: span, Address: p.address(d), Step: step, Bytes: end - start, Candidate: candidate}
}

func (p *packer) add(s PackSpan) {
	p.out.Used += s.Bytes
	p.out.Spans = append(p.out.Spans, s)
	p.taken[s.Path] = append(p.taken[s.Path], [2]int{int(s.Range.StartByte), int(s.Range.EndByte)})
}

// address is the address of the symbol the Go extractor reads for d, and empty
// when it reads none.
func (p *packer) address(d *packDecl) string {
	f := d.file
	byName, ok := p.addrs[f]
	if !ok {
		byName = map[string]string{}
		p.addrs[f] = byName
		result, err := p.reader.Extract(p.ctx, lang.File{Path: f.path, Src: f.src})
		if err == nil {
			for i, a := range lang.SymbolAddresses(f.path, result.Symbols) {
				s := result.Symbols[i]
				byName[s.Name+"\x00"+strconv.Itoa(s.Line)] = a
			}
		}
	}
	name := d.name
	if d.recv != "" {
		name = d.recv + "." + name
	}
	for line := d.line; line <= d.endLine; line++ {
		if a := byName[name+"\x00"+strconv.Itoa(line)]; a != "" {
			return a
		}
	}
	return ""
}

// finish lists what was not read and where the closure of the files in the
// pack stopped.
func (p *packer) finish(held []*packDecl) {
	for _, s := range p.tree.Skipped {
		if s.Reason != "vcs-metadata" {
			p.unread[s.Path] = s.Reason
		}
	}
	p.out.Unread, p.out.Stops = []PackGap{}, []PackGap{}
	for name, reason := range p.unread {
		p.out.Unread = append(p.out.Unread, PackGap{Path: name, Reason: reason})
	}
	for _, f := range p.files {
		if f != nil {
			p.out.FilesRead++
		}
	}
	scope := map[string]bool{}
	for _, d := range held {
		scope[d.file.path] = true
	}
	for _, fd := range p.tree.Deps {
		if !scope[fd.Path] {
			continue
		}
		// Package membership is what this pack reads itself.
		for _, u := range fd.Unknowns {
			if !slices.Contains(fd.CompleteKinds, deps.KindImport) {
				p.out.Stops = append(p.out.Stops, PackGap{Path: fd.Path, Line: u.Line, Reason: string(u.Code)})
			}
		}
	}
	p.out.Stops = append(p.out.Stops, p.scriptStops(held)...)
	order := func(a, b PackGap) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Reason, b.Reason))
	}
	for _, list := range []*[]PackGap{&p.out.Unread, &p.out.Stops, &p.out.Unheld} {
		slices.SortFunc(*list, order)
		*list = slices.Compact(*list)
	}
}
