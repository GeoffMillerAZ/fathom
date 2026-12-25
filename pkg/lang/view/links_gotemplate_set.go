package view

import (
	"cmp"
	"go/ast"
	"go/token"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"text/template/parse"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The reasons a load or an execute reads unknown.
const (
	reasonUntraced      = "receiver-not-traced"
	reasonComputedName  = "computed-name"
	reasonComputedGlob  = "computed-pattern"
	reasonComputedFS    = "computed-file-system"
	reasonWorkDir       = "working-directory-not-known"
	reasonDirMatch      = "pattern-matches-directory"
	reasonBadPattern    = "bad-pattern"
	goTemplateFSDepth   = 4
	goTemplateSetFormed = "template-set"
)

// goTemplateUpgrade is one call in a template file whose definition a traced
// template value proves.
type goTemplateUpgrade struct {
	from, name string
	to         LinkEnd
}

// goTemplateTree is the files of the tree and the paths that were not read.
type goTemplateTree struct {
	byPath map[string]FileResult
	names  []string
	unread []string
	parsed map[string]map[string]*parse.Tree
}

// goTemplatePackage is the Go files of one package in one directory.
type goTemplatePackage struct {
	tree    *goTemplateTree
	dir     string
	sources []goTemplateSource
	// unread reports a Go file of the directory that may add to any value.
	unread  bool
	globals map[string]bool
	// assigned holds every expression a variable takes, nil for one that
	// cannot be followed.
	assigned map[any][]ast.Expr
	embeds   map[string][]string
	values   map[any]*goTemplateValue
	loads    map[*ast.CallExpr]goTemplateLoad
}

// goTemplateValue is what is done to the template one variable holds.
type goTemplateValue struct {
	built   int
	control []ast.Node
	ops     []goTemplateOp
	open    string
}

type goTemplateOp struct {
	call    *ast.CallExpr
	method  string
	file    *goTemplateSource
	control []ast.Node
	// first starts a chain, and stored reports that the variable takes the
	// chain's result, so a New in it renames what the variable holds.
	first, stored bool
}

func goTemplateChain(calls []*ast.CallExpr, file *goTemplateSource, control []ast.Node, stored bool) []goTemplateOp {
	ops := make([]goTemplateOp, len(calls))
	for i, call := range calls {
		ops[i] = goTemplateOp{call: call, file: file, control: control, first: i == 0, stored: stored}
	}
	return ops
}

type goTemplateLoad struct {
	files []string
	open  string
}

type goTemplateDefinition struct {
	end   LinkEnd
	empty bool
}

// goTemplateSetState is the names one template value holds. Open says why more
// or other definitions may exist. Root is the name of the template the variable
// holds, and current that of the template the running chain is on.
type goTemplateSetState struct {
	names   map[string]goTemplateDefinition
	files   []string
	root    string
	current string
	open    string
}

func (s *goTemplateSetState) fail(reason string) {
	if s.open == "" {
		s.open = reason
	}
}

// define follows text/template: a later definition replaces an earlier one,
// except that an empty one keeps a body.
func (s *goTemplateSetState) define(name string, d goTemplateDefinition) {
	if old, ok := s.names[name]; ok && d.empty && !old.empty {
		return
	}
	s.names[name] = d
}

// goTemplateSetLinks follows the template values of each package: what each
// load reads, and which definition each ExecuteTemplate name reaches.
func goTemplateSetLinks(files []FileResult, sources []goTemplateSource, parsed map[string]map[string]*parse.Tree, upgrades map[goTemplateUpgrade]bool, out []Link) []Link {
	tree := &goTemplateTree{byPath: map[string]FileResult{}, parsed: parsed}
	for _, file := range files {
		switch {
		case file.Err == lang.SkipFolder || file.Err == "unreadable" || file.Err == "inventory-limit" || file.Path == ".":
			name := file.Path
			if file.Err == "inventory-limit" {
				name = "."
			}
			tree.unread = append(tree.unread, name)
		}
		if file.Err != lang.SkipFolder && file.Path != "." {
			tree.byPath[file.Path] = file
		}
	}
	tree.names = slices.Sorted(maps.Keys(tree.byPath))
	// A Go file that was not read or did not parse is in no package below.
	parsedGo := map[string]bool{}
	for _, source := range sources {
		parsedGo[source.path] = true
	}
	unreadGo, unlisted := map[string]bool{}, slices.Contains(tree.unread, ".")
	for _, file := range files {
		if path.Ext(file.Path) == ".go" && file.Err != lang.SkipFolder && (file.Err != "" || !parsedGo[file.Path]) {
			unreadGo[path.Dir(file.Path)] = true
		}
	}
	packages := map[string]*goTemplatePackage{}
	imports := map[string]bool{}
	for _, source := range sources {
		key := path.Dir(source.path) + "\x00" + source.tree.Name.Name
		p := packages[key]
		if p == nil {
			dir := path.Dir(source.path)
			p = &goTemplatePackage{tree: tree, dir: dir, unread: unlisted || unreadGo[dir], globals: map[string]bool{},
				assigned: map[any][]ast.Expr{}, embeds: map[string][]string{},
				values: map[any]*goTemplateValue{}, loads: map[*ast.CallExpr]goTemplateLoad{}}
			packages[key] = p
		}
		p.sources = append(p.sources, source)
		for _, name := range []string{"text/template", "html/template"} {
			imports[key] = imports[key] || goTemplateImport(source.tree, name) != ""
		}
	}
	for _, key := range slices.Sorted(maps.Keys(packages)) {
		if imports[key] {
			out = packages[key].links(upgrades, out)
		}
	}
	return out
}

func goTemplateImport(file *ast.File, imported string) string {
	for _, spec := range file.Imports {
		if p, err := strconv.Unquote(spec.Path.Value); err == nil && p == imported {
			if spec.Name != nil {
				return spec.Name.Name
			}
			return path.Base(p)
		}
	}
	return ""
}

// isPackage reports that e names one of the imports of file.
func isPackage(file *ast.File, e ast.Expr, imported ...string) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Obj == nil && slices.ContainsFunc(imported, func(p string) bool { return goTemplateImport(file, p) == id.Name })
}

func isTemplatePackage(file *ast.File, e ast.Expr) bool {
	return isPackage(file, e, "text/template", "html/template")
}

// key names the variable behind an identifier: a string for a package one, the
// parser's object for a local one, nil for anything else.
func (p *goTemplatePackage) key(file *ast.File, id *ast.Ident) any {
	switch {
	case id.Obj == nil || id.Obj == file.Scope.Lookup(id.Name):
		if p.globals[id.Name] {
			return id.Name
		}
	case id.Obj.Kind == ast.Var:
		if _, param := id.Obj.Decl.(*ast.Field); !param {
			return id.Obj
		}
	}
	return nil
}

func goAssignment(n ast.Node) (lhs, rhs []ast.Expr) {
	switch x := n.(type) {
	case *ast.AssignStmt:
		return x.Lhs, x.Rhs
	case *ast.ValueSpec:
		for _, name := range x.Names {
			lhs = append(lhs, name)
		}
		return lhs, x.Values
	}
	return nil, nil
}

func (p *goTemplatePackage) links(upgrades map[goTemplateUpgrade]bool, out []Link) []Link {
	for _, source := range p.sources {
		p.declare(source)
	}
	for _, source := range p.sources {
		ast.Inspect(source.tree, func(n ast.Node) bool {
			lhs, rhs := goAssignment(n)
			for i, l := range lhs {
				id, ok := l.(*ast.Ident)
				if !ok || len(rhs) == 0 {
					continue
				}
				if key := p.key(source.tree, id); key != nil {
					var value ast.Expr
					switch {
					case len(rhs) == len(lhs):
						value = rhs[i]
					case i == 0:
						value = rhs[0]
					}
					p.assigned[key] = append(p.assigned[key], value)
				}
			}
			return true
		})
	}
	var executes []goTemplateOp
	for i := range p.sources {
		out = p.walk(&p.sources[i], &executes, out)
	}
	for _, key := range p.keys() {
		p.upgrade(p.state(p.values[key]), upgrades)
	}
	for _, execute := range executes {
		out = p.execute(execute, upgrades, out)
	}
	return out
}

// keys lists the traced variables in a fixed order.
func (p *goTemplatePackage) keys() []any {
	return slices.SortedFunc(maps.Keys(p.values), func(a, b any) int {
		order := func(k any) (string, token.Pos) {
			if o, ok := k.(*ast.Object); ok {
				return o.Name, o.Pos()
			}
			return k.(string), token.NoPos
		}
		an, ap := order(a)
		bn, bp := order(b)
		return cmp.Or(cmp.Compare(an, bn), cmp.Compare(ap, bp))
	})
}

// declare notes the package variables and the go:embed patterns of one file.
func (p *goTemplatePackage) declare(source goTemplateSource) {
	for _, decl := range source.tree.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			value := spec.(*ast.ValueSpec)
			doc := value.Doc
			if doc == nil && !gen.Lparen.IsValid() {
				doc = gen.Doc
			}
			for _, name := range value.Names {
				p.globals[name.Name] = true
				sel, ok := value.Type.(*ast.SelectorExpr)
				if doc == nil || !ok || sel.Sel.Name != "FS" || !isPackage(source.tree, sel.X, "embed") {
					continue
				}
				for _, comment := range doc.List {
					if rest, ok := strings.CutPrefix(comment.Text, "//go:embed "); ok {
						p.embeds[name.Name] = append(p.embeds[name.Name], goEmbedPatterns(rest)...)
					}
				}
			}
		}
	}
}

func goEmbedPatterns(line string) []string {
	var out []string
	for line = strings.TrimSpace(line); line != ""; line = strings.TrimSpace(line) {
		if quoted, err := strconv.QuotedPrefix(line); err == nil {
			text, _ := strconv.Unquote(quoted)
			out, line = append(out, text), line[len(quoted):]
			continue
		}
		word, rest, _ := strings.Cut(line, " ")
		out, line = append(out, word), rest
	}
	return out
}

// chain reads an expression that yields a template: the variable or the
// constructor it starts at, and the calls made on it.
func (p *goTemplatePackage) chain(source *goTemplateSource, e ast.Expr) (root ast.Expr, ops []*ast.CallExpr, ok bool) {
	switch x := e.(type) {
	case *ast.ParenExpr:
		return p.chain(source, x.X)
	case *ast.Ident:
		return x, nil, p.key(source.tree, x) != nil
	case *ast.CallExpr:
		sel, isSel := x.Fun.(*ast.SelectorExpr)
		if !isSel {
			return nil, nil, false
		}
		if isTemplatePackage(source.tree, sel.X) {
			switch sel.Sel.Name {
			case "Must":
				if len(x.Args) == 1 {
					return p.chain(source, x.Args[0])
				}
			case "New", "ParseFS", "ParseFiles", "ParseGlob":
				return x, []*ast.CallExpr{x}, true
			}
			return nil, nil, false
		}
		switch sel.Sel.Name {
		case "New", "Funcs", "Option", "Parse", "ParseFS", "ParseFiles", "ParseGlob", "Delims":
			root, ops, ok = p.chain(source, sel.X)
			return root, append(ops, x), ok
		}
	}
	return nil, nil, false
}

// walk records the loads, the values and the executes of one file.
func (p *goTemplatePackage) walk(source *goTemplateSource, executes *[]goTemplateOp, out []Link) []Link {
	var stack []ast.Node
	control := func() []ast.Node {
		var c []ast.Node
		for _, n := range stack {
			switch n.(type) {
			case *ast.FuncDecl, *ast.FuncLit, *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.CaseClause, *ast.CommClause:
				c = append(c, n)
			}
		}
		return c
	}
	value := func(key any) *goTemplateValue {
		if p.values[key] == nil {
			p.values[key] = &goTemplateValue{}
			// Another package can add to an exported variable.
			if name, ok := key.(string); ok && ast.IsExported(name) && source.tree.Name.Name != "main" {
				p.values[key].open = reasonUntraced
			}
		}
		return p.values[key]
	}
	ast.Inspect(source.tree, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		switch x := n.(type) {
		case *ast.CallExpr:
			if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
				switch sel.Sel.Name {
				case "ParseFS", "ParseFiles", "ParseGlob":
					if isTemplatePackage(source.tree, sel.X) || !p.otherPackage(source.tree, sel.X) {
						out = p.load(source, x, sel.Sel.Name, out)
					}
				case "ExecuteTemplate":
					if len(x.Args) == 3 {
						*executes = append(*executes, goTemplateOp{call: x, file: source})
					}
				}
			}
		case *ast.ExprStmt:
			root, ops, ok := p.chain(source, x.X)
			if id, isVar := root.(*ast.Ident); ok && isVar {
				v := value(p.key(source.tree, id))
				v.ops = append(v.ops, goTemplateChain(ops, source, control(), false)...)
			}
		case *ast.AssignStmt, *ast.ValueSpec:
			lhs, rhs := goAssignment(x)
			for i, l := range lhs {
				id, ok := l.(*ast.Ident)
				if !ok || len(rhs) == 0 || len(rhs) != len(lhs) && i > 0 {
					continue
				}
				// A result that is thrown away still changes its receiver.
				if id.Name == "_" {
					root, ops, ok := p.chain(source, rhs[i])
					if from, isVar := root.(*ast.Ident); ok && isVar {
						v := value(p.key(source.tree, from))
						v.ops = append(v.ops, goTemplateChain(ops, source, control(), false)...)
					}
					continue
				}
				key := p.key(source.tree, id)
				if key == nil {
					continue
				}
				root, ops, ok := p.chain(source, rhs[i])
				from, isVar := root.(*ast.Ident)
				switch {
				case ok && !isVar:
					v := value(key)
					v.built++
					v.control = control()
					v.ops = append(v.ops, goTemplateChain(ops, source, v.control, true)...)
				case ok && p.key(source.tree, from) == key:
					v := value(key)
					v.ops = append(v.ops, goTemplateChain(ops, source, control(), true)...)
				default:
					value(key).open = reasonUntraced
				}
			}
		case *ast.Ident:
			if key := p.key(source.tree, x); key != nil && p.escapes(source, x, stack) {
				value(key).open = reasonUntraced
			}
		}
		stack = append(stack, n)
		return true
	})
	return out
}

// otherPackage reports that e names an import that is not a template package.
func (p *goTemplatePackage) otherPackage(file *ast.File, e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Obj == nil && !p.globals[id.Name] && slices.ContainsFunc(file.Imports, func(spec *ast.ImportSpec) bool {
		imported, err := strconv.Unquote(spec.Path.Value)
		return err == nil && goTemplateImport(file, imported) == id.Name
	})
}

// escapes reports a use of a variable after which something unread may add to
// the template it holds.
func (p *goTemplatePackage) escapes(source *goTemplateSource, id *ast.Ident, stack []ast.Node) bool {
	node := ast.Expr(id)
	chained := false
	for i := len(stack) - 1; i >= 0; i-- {
		switch parent := stack[i].(type) {
		case *ast.ParenExpr:
			node = parent
		case *ast.SelectorExpr:
			if parent.X != node {
				return false // the identifier is the selected name
			}
			if i == 0 {
				return true
			}
			call, ok := stack[i-1].(*ast.CallExpr)
			if !ok || call.Fun != parent {
				return true
			}
			switch parent.Sel.Name {
			case "ExecuteTemplate", "Execute", "Name", "DefinedTemplates", "Clone":
				return false
			case "New", "Funcs", "Option", "Parse", "ParseFS", "ParseFiles", "ParseGlob", "Delims":
				node, chained = call, true
				i--
			default:
				return true
			}
		case *ast.CallExpr:
			sel, ok := parent.Fun.(*ast.SelectorExpr)
			if !chained || !ok || sel.Sel.Name != "Must" || !isTemplatePackage(source.tree, sel.X) {
				return true
			}
			node = parent
		case *ast.ExprStmt:
			return false
		case *ast.BinaryExpr:
			return chained
		case *ast.AssignStmt, *ast.ValueSpec:
			lhs, _ := goAssignment(parent)
			if slices.Contains(lhs, node) {
				return false
			}
			if !chained {
				return true
			}
			_, rhs := goAssignment(parent)
			target := lhs[0]
			if i := slices.Index(rhs, node); i >= 0 && len(rhs) == len(lhs) {
				target = lhs[i]
			}
			to, ok := target.(*ast.Ident)
			return !ok || to.Name != "_" && p.key(source.tree, to) != p.key(source.tree, id)
		default:
			return true
		}
	}
	return true
}

// goTemplateFiles is one folder that a file system or a relative path may name.
type goTemplateFiles struct {
	root  string
	names []string // relative to root
	open  string
}

func (t *goTemplateTree) unreadUnder(dir string) bool {
	return slices.ContainsFunc(t.unread, func(name string) bool { return within(dir, name) || within(name, dir) })
}

func (t *goTemplateTree) folder(root string) goTemplateFiles {
	f := goTemplateFiles{root: root}
	for _, name := range t.names {
		switch {
		case root == ".":
			f.names = append(f.names, name)
		case strings.HasPrefix(name, root+"/"):
			f.names = append(f.names, name[len(root)+1:])
		}
	}
	if t.unreadUnder(root) {
		f.open = reasonOpenSet
	}
	return f
}

// embedded is the files the go:embed patterns of one variable put in it.
func (p *goTemplatePackage) embedded(patterns []string) goTemplateFiles {
	all := p.tree.folder(p.dir)
	f := goTemplateFiles{root: p.dir}
	modules := map[string]bool{}
	for _, name := range all.names {
		if path.Base(name) == "go.mod" && path.Dir(name) != "." {
			modules[path.Dir(name)] = true
		}
	}
	held := map[string]bool{}
	for _, pattern := range patterns {
		pattern, hidden := strings.CutPrefix(pattern, "all:")
		found := false
		for _, name := range all.names {
			ok := false
			for prefix := name; prefix != "." && !ok; prefix = path.Dir(prefix) {
				if matched, _ := path.Match(pattern, prefix); !matched {
					continue
				}
				below := strings.TrimPrefix(strings.TrimPrefix(name, prefix), "/")
				ok = hidden || below == "" || !slices.ContainsFunc(strings.Split(below, "/"), func(part string) bool {
					return strings.HasPrefix(part, ".") || strings.HasPrefix(part, "_")
				})
			}
			for dir := path.Dir(name); dir != "." && ok; dir = path.Dir(dir) {
				ok = !modules[dir]
			}
			if ok {
				found, held[name] = true, true
			}
		}
		if !found {
			f.open = reasonOpenSet
		}
		for _, skipped := range p.tree.unread {
			rel, ok := strings.CutPrefix(skipped, strings.TrimPrefix(p.dir+"/", "./"))
			literal, _, _ := strings.Cut(pattern, "*")
			matched, _ := path.Match(pattern, rel)
			if skipped == "." || within(p.dir, skipped) || ok && (matched || within(rel, pattern) || within(literal, rel)) {
				f.open = reasonOpenSet
			}
		}
	}
	f.names = slices.Sorted(maps.Keys(held))
	return f
}

// fileSystem reads the file system argument of ParseFS. Relative reports that
// the working directory of the program chooses the folder.
func (p *goTemplatePackage) fileSystem(source *goTemplateSource, e ast.Expr, depth int) (folders []goTemplateFiles, relative bool, reason string) {
	if depth > goTemplateFSDepth {
		return nil, false, reasonComputedFS
	}
	switch x := e.(type) {
	case *ast.Ident:
		key := p.key(source.tree, x)
		if name, ok := key.(string); ok && len(p.embeds[name]) > 0 && len(p.assigned[key]) == 0 {
			return []goTemplateFiles{p.embedded(p.embeds[name])}, false, ""
		}
		if values := p.assigned[key]; key != nil && len(values) == 1 && values[0] != nil {
			// A package variable may be assigned in another file.
			for i := range p.sources {
				if file := p.sources[i].tree; values[0].Pos().IsValid() && p.holds(file, values[0]) {
					return p.fileSystem(&p.sources[i], values[0], depth+1)
				}
			}
		}
	case *ast.CallExpr:
		sel, ok := x.Fun.(*ast.SelectorExpr)
		switch {
		case ok && sel.Sel.Name == "DirFS" && len(x.Args) == 1 && isPackage(source.tree, sel.X, "os"):
			dir, literal := goStringLiteral(x.Args[0])
			if !literal {
				break
			}
			for _, base := range p.bases() {
				root := path.Join(base, dir)
				if path.IsAbs(dir) || !fsInTree(root) {
					return nil, false, reasonWorkDir
				}
				folders = append(folders, p.tree.folder(root))
			}
			return folders, true, ""
		case ok && sel.Sel.Name == "Sub" && len(x.Args) == 2 && isPackage(source.tree, sel.X, "io/fs"):
			dir, literal := goStringLiteral(x.Args[1])
			if !literal {
				break
			}
			under, relative, reason := p.fileSystem(source, x.Args[0], depth+1)
			for _, f := range under {
				sub := goTemplateFiles{root: path.Join(f.root, dir), open: f.open}
				for _, name := range f.names {
					if rest, ok := strings.CutPrefix(name, dir+"/"); ok {
						sub.names = append(sub.names, rest)
					} else if dir == "." {
						sub.names = append(sub.names, name)
					}
				}
				folders = append(folders, sub)
			}
			return folders, relative, reason
		}
	}
	return nil, false, reasonComputedFS
}

func (p *goTemplatePackage) holds(file *ast.File, e ast.Expr) bool {
	found := false
	ast.Inspect(file, func(n ast.Node) bool {
		found = found || n == ast.Node(e)
		return !found
	})
	return found
}

func fsInTree(name string) bool { return name != ".." && !strings.HasPrefix(name, "../") }

// bases are the folders a relative path may start at: the package's and the
// root.
func (p *goTemplatePackage) bases() []string {
	if p.dir == "." {
		return []string{"."}
	}
	return []string{p.dir, "."}
}

// load links one load call to the files it reads and keeps them for the value.
func (p *goTemplatePackage) load(source *goTemplateSource, call *ast.CallExpr, method string, out []Link) []Link {
	link := Link{Family: goTemplateFamily, Edge: "loads", From: LinkEnd{Path: source.path},
		Line: source.fset.Position(call.Pos()).Line}
	link.Strategy = map[string]string{"ParseFS": "parse-fs", "ParseFiles": "parse-files", "ParseGlob": "parse-glob"}[method]
	load := goTemplateLoad{}
	unknown := func(reason string) {
		load.open = cmp.Or(load.open, reason)
		u := link
		u.Status, u.Reason = "unknown", reason
		out = append(out, u)
	}
	defer func() { p.loads[call] = load }()

	args := call.Args
	var folders []goTemplateFiles
	relative := true
	if method == "ParseFS" {
		if len(args) == 0 {
			return out
		}
		var reason string
		folders, relative, reason = p.fileSystem(source, args[0], 0)
		if reason != "" {
			unknown(reason)
			return out
		}
		args = args[1:]
	}
	var patterns []string
	for i, arg := range args {
		text, literal := goStringLiteral(arg)
		if !literal || call.Ellipsis.IsValid() && i == len(args)-1 {
			unknown(reasonComputedGlob)
			continue
		}
		patterns = append(patterns, text)
	}
	if len(patterns) == 0 {
		return out
	}
	if method != "ParseFS" {
		for _, base := range p.bases() {
			folders = append(folders, goTemplateFiles{root: base})
		}
	}

	// matches lists what one pattern reads in one folder.
	matches := func(f goTemplateFiles, pattern string) (found []string, reason string) {
		switch method {
		case "ParseFiles":
			name := path.Join(f.root, pattern)
			if _, ok := p.tree.byPath[name]; ok && !path.IsAbs(pattern) {
				found = []string{name}
			}
			return found, ""
		case "ParseGlob":
			glob := path.Join(f.root, pattern)
			for _, name := range p.tree.names {
				ok, err := path.Match(glob, name)
				if err != nil {
					return nil, reasonBadPattern
				}
				if ok && !path.IsAbs(pattern) {
					found = append(found, name)
				}
			}
			if len(found) > 0 && p.tree.unreadUnder(path.Dir(glob)) {
				reason = reasonOpenSet
			}
			return found, reason
		}
		for _, name := range f.names {
			ok, err := path.Match(pattern, name)
			if err != nil {
				return nil, reasonBadPattern
			}
			if ok {
				found = append(found, path.Join(f.root, name))
			}
			for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
				if ok, _ := path.Match(pattern, dir); ok {
					return nil, reasonDirMatch
				}
			}
		}
		return found, f.open
	}

	if relative {
		var fits []goTemplateFiles
		for _, f := range folders {
			if !slices.ContainsFunc(patterns, func(pattern string) bool {
				found, _ := matches(f, pattern)
				return len(found) == 0
			}) {
				fits = append(fits, f)
			}
		}
		if len(fits) != 1 {
			unknown(reasonWorkDir)
			return out
		}
		folders = fits
	}
	for _, pattern := range patterns {
		found, reason := matches(folders[0], pattern)
		if reason != "" {
			load.open = cmp.Or(load.open, reason)
		}
		switch {
		case len(found) == 0 && reason != "":
			unknown(reason)
		case len(found) == 0:
			load.open = cmp.Or(load.open, reasonOpenSet)
			missing := link
			missing.missing(path.Join(folders[0].root, pattern))
			out = append(out, missing)
		}
		for _, name := range found {
			load.files = append(load.files, name)
			linked := link
			linked.Status, linked.To = "linked", &LinkEnd{Path: name}
			out = append(out, linked)
		}
	}
	return out
}

// state replays what is done to one template value.
func (p *goTemplatePackage) state(v *goTemplateValue) *goTemplateSetState {
	s := &goTemplateSetState{names: map[string]goTemplateDefinition{}, open: v.open}
	if p.unread {
		s.fail(reasonOpenSet)
	}
	if v.built != 1 {
		s.fail(reasonUntraced)
	}
	for _, op := range v.ops {
		if !slices.Equal(op.control, v.control) {
			s.fail(reasonUntraced)
		}
		p.apply(s, op)
	}
	return s
}

func (p *goTemplatePackage) apply(s *goTemplateSetState, op goTemplateOp) {
	if op.first {
		s.current = s.root
	}
	switch method := op.call.Fun.(*ast.SelectorExpr).Sel.Name; method {
	case "Delims":
		s.fail(reasonOpenSet)
	case "New":
		var literal bool
		if len(op.call.Args) == 1 {
			s.current, literal = goStringLiteral(op.call.Args[0])
		}
		if op.stored {
			s.root = s.current
		}
		if !literal {
			s.fail(reasonComputedName)
		}
	case "Parse":
		var text string
		literal := false
		if len(op.call.Args) == 1 {
			text, literal = goStringLiteral(op.call.Args[0])
		}
		trees := map[string]*parse.Tree{}
		tree := parse.New("")
		tree.Mode = parse.SkipFuncCheck
		if _, err := tree.Parse(text, "", "", trees); !literal || err != nil {
			s.fail(reasonOpenSet)
			return
		}
		s.addTrees(trees, s.current, LinkEnd{Path: op.file.path, Key: s.current}, func(name string) LinkEnd {
			return LinkEnd{Path: op.file.path, Key: name}
		})
	case "ParseFS", "ParseFiles", "ParseGlob":
		load := p.loads[op.call]
		if load.open != "" {
			s.fail(load.open)
		}
		// The package function names its template after the first file.
		if isTemplatePackage(op.file.tree, op.call.Fun.(*ast.SelectorExpr).X) && len(load.files) > 0 {
			s.root = path.Base(load.files[0])
			s.current = s.root
		}
		for _, name := range load.files {
			file := p.tree.byPath[name]
			var trees map[string]*parse.Tree
			if file.Src != nil && file.Err == "" {
				trees = helmParse(file, p.tree.parsed)
			}
			s.files = append(s.files, name)
			if trees == nil {
				s.fail(reasonOpenSet)
				s.define(path.Base(name), goTemplateDefinition{end: LinkEnd{Path: name}})
				continue
			}
			s.addTrees(trees, path.Base(name), LinkEnd{Path: name}, func(define string) LinkEnd {
				return LinkEnd{Path: name, Key: cmp.Or(goTemplateKey(file, define), define)}
			})
		}
	}
}

// addTrees adds one parsed text: its body under the name own, when it has one,
// and its defines.
func (s *goTemplateSetState) addTrees(trees map[string]*parse.Tree, own string, body LinkEnd, define func(string) LinkEnd) {
	empty := trees[""] == nil || parse.IsEmptyTree(trees[""].Root)
	// New(name) alone defines nothing, and neither does an empty text on it.
	if own != "" && (body.Key == "" || !empty) {
		s.define(own, goTemplateDefinition{body, empty})
	}
	for _, name := range slices.Sorted(maps.Keys(trees)) {
		if name != "" {
			s.define(name, goTemplateDefinition{define(name), parse.IsEmptyTree(trees[name].Root)})
		}
	}
}

// upgrade notes the calls that a fully read value resolves.
func (p *goTemplatePackage) upgrade(s *goTemplateSetState, upgrades map[goTemplateUpgrade]bool) {
	if s.open != "" {
		return
	}
	for _, name := range s.files {
		for _, tree := range p.tree.parsed[name] {
			for _, call := range goTemplateCallNodes(tree.Root, nil) {
				if d, ok := s.names[call.Name]; ok {
					upgrades[goTemplateUpgrade{name, call.Name, d.end}] = true
				}
			}
		}
	}
}

func (p *goTemplatePackage) execute(op goTemplateOp, upgrades map[goTemplateUpgrade]bool, out []Link) []Link {
	link := Link{Family: goTemplateFamily, Edge: "executes", From: LinkEnd{Path: op.file.path},
		Line: op.file.fset.Position(op.call.Pos()).Line, Strategy: "template-name"}
	receiver := op.call.Fun.(*ast.SelectorExpr).X
	var s *goTemplateSetState
	if root, ops, ok := p.chain(op.file, receiver); ok {
		v := &goTemplateValue{built: 1}
		id, isVar := root.(*ast.Ident)
		if isVar {
			v = p.values[p.key(op.file.tree, id)]
		}
		if v != nil && v.built > 0 {
			// The calls written on the receiver itself apply after its own.
			all := *v
			all.ops = append(slices.Clip(all.ops), goTemplateChain(ops, op.file, v.control, !isVar)...)
			s = p.state(&all)
			p.upgrade(s, upgrades)
		}
	}
	name, literal := goStringLiteral(op.call.Args[1])
	var d goTemplateDefinition
	found := false
	if s != nil && literal {
		d, found = s.names[name]
	}
	switch {
	case s == nil:
		link.Status, link.Reason = "unknown", reasonUntraced
	case !literal:
		link.Status, link.Reason = "unknown", reasonComputedName
	case found:
		link.Status, link.Strategy, link.To = "linked", goTemplateSetFormed, &d.end
		if s.open != "" {
			link.Status = "candidate"
		}
	case s.open != "":
		link.Status, link.Reason = "unknown", s.open
	default:
		link.Status, link.Reason, link.Target = "missing", reasonNoTemplate, &LinkEnd{Path: op.file.path, Key: name}
	}
	return append(out, link)
}
