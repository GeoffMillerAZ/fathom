package extractor

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// GoExtractor implements Extractor for Go source files using go/parser.
// It is safe for concurrent use once constructed.
type GoExtractor struct{}

// NewGoExtractor returns a new GoExtractor.
func NewGoExtractor() *GoExtractor { return &GoExtractor{} }

// Extract parses a single Go source file and emits one core.SymbolNode for each
// top-level declaration:
//   - func   → KindGoFunc   (Package = file package name)
//   - method → KindGoMethod (Package = receiver type name, Name = "ReceiverType.MethodName")
//   - type struct → KindGoType
//   - struct field → KindGoField (Package = owner type, Name = "Owner.Field")
//   - type interface → KindGoInterface
//   - var → KindGoVar     (a package-level name, exported or not; never `_`)
//   - const → KindGoConst (likewise)
//
// For func/method nodes, Calls contains the sorted set of callee keys for calls
// that resolve to other symbols within the same service, plus unresolved callee
// names for calls outside the file. Unresolved callees take one of four forms:
//
//   - "Name"                      — bare identifier (builtin, or a same-package
//     symbol declared in another file of the package)
//   - "pkg.Name"                  — selector through an unaliased import (the
//     identifier in source IS the target's declared package name) or through a
//     receiver variable ("h.RunOnce")
//   - "seg.Name"                  — selector through an EXPLICIT import alias,
//     canonicalized to the import path's last segment, a major-version
//     suffix ("/v2" and up, since the Go modules reference puts "/vN" in a
//     path only from v2; gopkg.in ".vN" for any N) dropped, and "/v0" or
//     "/v1" kept as the package directory it is (importQualifier, which
//     names the residual limit: a package directory named v2 or higher is
//     qualified by the segment before it). The alias itself is
//     file-local and meaningless to any resolver; e.g. a call written
//     `sig.PreconditionSatisfied()` under `import sig ".../evidence-signature"`
//     is recorded as "evidence-signature.PreconditionSatisfied"
//   - "<import-path>#.Method"     — a method call on a receiver variable whose
//     initializer, in the same function body, is a constructor-shaped selector
//     call into an imported package: `l := ladder.New(...)` then `l.Run(...)`
//     records "example.com/kit/.../evidence-ladder#.Run" ALONGSIDE the legacy
//     "l.Run" form. The "#." form carries the constructor package's import
//     path so a resolver can scope the method lookup to that package's
//     directory; the legacy form keeps the global unique-suffix method
//     fallback as the secondary path.
//
// All of these are derived from syntactically-present facts of the single file
// (its AST import table, assignment statements within the same function body) —
// never from type information or cross-file inference.
func (g *GoExtractor) Extract(service, relPath string, src []byte) ([]core.SymbolNode, error) {
	return g.extract(service, relPath, src, nil)
}

func (g *GoExtractor) ExtractCallLines(service, relPath string, src []byte) ([]core.SymbolNode, []CallLines, string, error) {
	nodes, out, why, err := g.ExtractDoor(service, relPath, src, DoorWant{CallLines: true})
	return nodes, out.CallLines, why, err
}

// ExtractDoor is Extract and the door-only outputs want asks for, each indexed
// by the returned nodes: call lines, and the LX-54 fingerprint facts (computed
// only when asked).
func (g *GoExtractor) ExtractDoor(service, relPath string, src []byte, want DoorWant) ([]core.SymbolNode, DoorOut, string, error) {
	// Go's doc spans are pkg/lang's (go/ast, LX-6 Phase 1): this engine yields none.
	out := DoorOut{Want: DoorWant{CallLines: want.CallLines, Fingerprints: want.Fingerprints}}
	nodes, err := g.extract(service, relPath, src, &out)
	return nodes, out, "", err
}

func (g *GoExtractor) extract(service, relPath string, src []byte, out *DoorOut) ([]core.SymbolNode, error) {
	fset := token.NewFileSet()
	var mode parser.Mode
	if out.wantsFingerprints() {
		mode = parser.ParseComments
	}
	f, err := parser.ParseFile(fset, relPath, src, mode)
	if err != nil {
		return nil, err
	}
	var fp *goFingerprinter
	if out.wantsFingerprints() {
		fp = newGoFingerprinter(fset, f, src)
	}

	pkgName := f.Name.Name
	imports := importIdents(f)

	// Build index of top-level func/method names defined in this file so we can
	// resolve intra-service call edges.
	// key: simple function name → true (for funcs)
	localFuncs := map[string]bool{}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name == nil {
			continue
		}
		if fn.Recv != nil {
			// method — record under the qualified name too, but for resolution
			// within the same file we index the bare method name.
			localFuncs[fn.Name.Name] = true
		} else {
			localFuncs[fn.Name.Name] = true
		}
	}

	var nodes []core.SymbolNode

	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Name == nil {
				continue
			}
			var record func(string, token.Pos)
			if out.wantsCallLines() {
				sites := make(CallLines)
				record = func(target string, pos token.Pos) {
					sites[target] = append(sites[target], fset.PositionFor(pos, false).Line)
				}
				out.CallLines = append(out.CallLines, sites)
			}
			node := g.funcNode(service, pkgName, relPath, fset, d, localFuncs, imports, record)
			if out.wantsCallLines() {
				// HK-8: the AST walk meets an outer call of a chain first; emit
				// each target's lines ascending (duplicates kept).
				for _, ls := range out.CallLines[len(out.CallLines)-1] {
					slices.Sort(ls)
				}
			}
			nodes = append(nodes, node)
			if out.wantsFingerprints() {
				site := goContextSite{keyword: token.FUNC, innerDoc: d.Doc}
				if d.Recv == nil {
					site.linkName = d.Name.Name
				}
				out.Fingerprints = append(out.Fingerprints, fp.withContext(fp.funcFact(d), site))
			}

		case *ast.GenDecl:
			ns := g.genDeclNodes(service, pkgName, relPath, fset, d, fp, out)
			nodes = append(nodes, ns...)
			if out.wantsCallLines() {
				for range ns {
					out.CallLines = append(out.CallLines, nil)
				}
			}
		}
	}

	// EW-15: a file no default build compiles still indexes, but is marked,
	// so the product wiring check never takes its main for an entry point.
	if defaultBuildExcludes(src) {
		for i := range nodes {
			nodes[i].ToolKind = core.ToolKindGoBuildExcluded
		}
	}

	// Sort nodes for determinism: by Line, then Name.
	if err := sortNodesWithSidecars(nodes, out); err != nil {
		return nil, fmt.Errorf("goextract %s: %w", relPath, err)
	}

	return nodes, nil
}

// funcNode builds a SymbolNode for a *ast.FuncDecl.
func (g *GoExtractor) funcNode(
	service, pkgName, relPath string,
	fset *token.FileSet,
	fn *ast.FuncDecl,
	localFuncs map[string]bool,
	imports map[string]string,
	record func(string, token.Pos),
) core.SymbolNode {
	pos := fset.PositionFor(fn.Pos(), false)
	endPos := fset.PositionFor(fn.End(), false)
	name := fn.Name.Name
	pkg := pkgName
	kind := core.KindGoFunc

	if fn.Recv != nil && len(fn.Recv.List) > 0 {
		kind = core.KindGoMethod
		recv := receiverTypeName(fn.Recv.List[0].Type)
		pkg = recv
		name = recv + "." + fn.Name.Name
	}

	sig := renderFuncSignature(fset, fn)
	calls := collectCalls(service, pkgName, fn, localFuncs, imports, record)
	complexity := cyclomaticComplexity(fn)

	return core.SymbolNode{
		Service:    service,
		Package:    pkg,
		Name:       name,
		Kind:       kind,
		FilePath:   relPath,
		Line:       pos.Line,
		EndLine:    endPos.Line,
		Signature:  sig,
		Calls:      calls,
		Tier:       core.TierVerified,
		Complexity: complexity,
	}
}

// genDeclNodes builds SymbolNodes for a *ast.GenDecl (type/var/const). A const or
// var is a symbol exported or not, as a func and a type are (LB-F60); the blank
// identifier declares nothing and is skipped.
func (g *GoExtractor) genDeclNodes(
	service, pkgName, relPath string,
	fset *token.FileSet,
	d *ast.GenDecl,
	fp *goFingerprinter,
	out *DoorOut,
) []core.SymbolNode {
	var nodes []core.SymbolNode
	// fact appends one fingerprint fact per node appended, when asked.
	fact := func(f func() NodeFingerprint) {
		if out.wantsFingerprints() {
			out.Fingerprints = append(out.Fingerprints, f())
		}
	}

	switch d.Tok {
	case token.TYPE:
		for _, spec := range d.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok || ts.Name == nil {
				continue
			}
			pos := fset.PositionFor(ts.Pos(), false)
			endPos := fset.PositionFor(ts.End(), false)
			kind := core.KindGoType
			if _, isIface := ts.Type.(*ast.InterfaceType); isIface {
				kind = core.KindGoInterface
			}
			nodes = append(nodes, core.SymbolNode{
				Service:  service,
				Package:  pkgName,
				Name:     ts.Name.Name,
				Kind:     kind,
				FilePath: relPath,
				Line:     pos.Line,
				EndLine:  endPos.Line,
				Tier:     core.TierVerified,
			})
			fact(func() NodeFingerprint {
				return fp.withContext(fp.typeFact(ts), goContextSite{keyword: d.Tok, outerDoc: d.Doc, innerDoc: ts.Doc})
			})
			fields := structFieldNodes(service, relPath, fset, ts)
			nodes = append(nodes, fields...)
			for range fields {
				fact(func() NodeFingerprint { return fp.withheld(WithheldField) })
			}
		}

	case token.CONST:
		var effective *ast.ValueSpec
		for i, spec := range d.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			if len(vs.Values) != 0 {
				effective = vs
			}
			endPos := fset.PositionFor(vs.End(), false)
			for _, name := range vs.Names {
				if name == nil || name.Name == "_" {
					continue
				}
				pos := fset.PositionFor(name.Pos(), false)
				nodes = append(nodes, core.SymbolNode{
					Service:  service,
					Package:  pkgName,
					Name:     name.Name,
					Kind:     core.KindGoConst,
					FilePath: relPath,
					Line:     pos.Line,
					EndLine:  endPos.Line,
					Tier:     core.TierVerified,
				})
				fact(func() NodeFingerprint {
					site := goContextSite{keyword: d.Tok, outerDoc: d.Doc, innerDoc: vs.Doc}
					if d.Lparen.IsValid() {
						site.constSpec = &goConstContext{index: i, effective: effective}
					}
					return fp.withContext(fp.valueFact(d.Tok, vs), site)
				})
			}
		}

	case token.VAR:
		for _, spec := range d.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			endPos := fset.PositionFor(vs.End(), false)
			for _, name := range vs.Names {
				if name == nil || name.Name == "_" {
					continue
				}
				pos := fset.PositionFor(name.Pos(), false)
				nodes = append(nodes, core.SymbolNode{
					Service:  service,
					Package:  pkgName,
					Name:     name.Name,
					Kind:     core.KindGoVar,
					FilePath: relPath,
					Line:     pos.Line,
					EndLine:  endPos.Line,
					Tier:     core.TierVerified,
				})
				fact(func() NodeFingerprint {
					site := goContextSite{keyword: d.Tok, linkName: name.Name, outerDoc: d.Doc, innerDoc: vs.Doc}
					return fp.withContext(fp.valueFact(d.Tok, vs), site)
				})
			}
		}
	}

	return nodes
}

// importIdents builds the file's import table: the identifier a package is
// referenced by in this file → its import path. Two entries per import class:
//
//   - explicit alias (`import sig "…/evidence-signature"`) → "sig" maps to the
//     path; "_" and "." imports are skipped (they introduce no selector ident).
//   - unaliased import → the path's last segment maps to the path. This is a
//     best-effort identity mapping: the identifier used in source is the
//     target's DECLARED package name, which we cannot see from this file; when
//     it differs from the last segment (e.g. ".../go-cmp" → package cmp) the
//     source ident simply misses this table and the callee is recorded as
//     written — which is already the declared-name form resolvers key on.
//
// If two imports would claim the same identifier the entry is dropped:
// genuine ambiguity resolves to nothing, never last-wins.
func importIdents(f *ast.File) map[string]string {
	idents := map[string]string{}
	dropped := map[string]bool{}
	add := func(ident, path string) {
		if dropped[ident] {
			return
		}
		if prev, ok := idents[ident]; ok && prev != path {
			delete(idents, ident)
			dropped[ident] = true
			return
		}
		idents[ident] = path
	}
	for _, imp := range f.Imports {
		if imp.Path == nil {
			continue
		}
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil || p == "" {
			continue
		}
		if imp.Name != nil {
			if imp.Name.Name == "_" || imp.Name.Name == "." {
				continue
			}
			add(imp.Name.Name, p)
			continue
		}
		add(path.Base(p), p)
	}
	return idents
}

// importQualifier is the package qualifier an aliased import's callee is
// recorded under: the import path's last segment, except that a major-version
// suffix names no package (B2). The Go modules reference (go.dev/ref/mod,
// "Major version suffixes") puts a "/vN" suffix in a module path only from
// v2 up, so a last segment "vN" with N >= 2 (".../semver/v3") gives way to
// the segment before it, while "/v0" and "/v1" are package directories and
// keep their name (".../meta/v1" is package v1). A gopkg.in ".vN" suffix
// ("yaml.v3", also ".v0" and ".v1") is dropped for any N.
//
// Residual limit: a directory named v2 or higher that is a package of its
// own (k8s.io/api/autoscaling/v2, package v2) is still qualified by the
// segment before it ("autoscaling"), because one file cannot see go.mod to
// tell a module's version suffix from a package directory.
func importQualifier(importPath string) string {
	base := path.Base(importPath)
	if isMajorVersion(base, 2) {
		if dir := path.Dir(importPath); dir != "." {
			return path.Base(dir)
		}
		return base
	}
	if i := strings.LastIndex(base, "."); i > 0 && isMajorVersion(base[i+1:], 0) {
		return base[:i]
	}
	return base
}

// isMajorVersion reports whether s is "v" followed by decimal digits only,
// with a value of at least min.
func isMajorVersion(s string, min int) bool {
	if len(s) < 2 || s[0] != 'v' {
		return false
	}
	n := 0
	for _, r := range s[1:] {
		if r < '0' || r > '9' {
			return false
		}
		if n <= min {
			n = n*10 + int(r-'0')
		}
	}
	return n >= min
}

// receiverTypeName extracts the base type name from a receiver type expression,
// stripping pointer indirection.
func receiverTypeName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.StarExpr:
		return receiverTypeName(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr:
		// Generic receiver: Foo[T]
		return receiverTypeName(t.X)
	case *ast.IndexListExpr:
		// Generic receiver with multiple type params: Foo[T, U]
		return receiverTypeName(t.X)
	}
	return ""
}

// renderFuncSignature renders the function signature (without body) using go/format
// so it matches canonical Go style: "func Name(params) results".
func renderFuncSignature(fset *token.FileSet, fn *ast.FuncDecl) string {
	// Clone a minimal FuncDecl to format — we only want signature, not the body.
	clone := &ast.FuncDecl{
		Name: fn.Name,
		Type: fn.Type,
	}
	// go/format.Node requires a complete file; build a synthetic one.
	file := &ast.File{
		Name:  ast.NewIdent("p"),
		Decls: []ast.Decl{clone},
	}
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, file); err != nil {
		// Fallback: just the function name.
		return "func " + fn.Name.Name
	}
	s := buf.String()
	// format.Node wraps in "package p\n\n", strip that prefix.
	s = strings.TrimPrefix(s, "package p\n\n")
	// The result is "func Name(...) ...\n" — strip trailing newline and braces.
	s = strings.TrimRight(s, "\n")
	// Strip empty body "{}" if format appended it.
	s = strings.TrimSuffix(s, " {}")
	s = strings.TrimRight(s, " ")
	return s
}

// cyclomaticComplexity computes the cyclomatic complexity of a function.
// Formula: 1 + count of decision points.
// Decision points counted:
//   - if statement (each *ast.IfStmt)
//   - for statement (each *ast.ForStmt)
//   - range statement (each *ast.RangeStmt with body)
//   - case clause inside switch (each *ast.CaseClause)
//   - comm clause inside select (each *ast.CommClause)
//   - binary logical && operator (each *ast.BinaryExpr with token.LAND)
//   - binary logical || operator (each *ast.BinaryExpr with token.LOR)
func cyclomaticComplexity(fn *ast.FuncDecl) int {
	if fn.Body == nil {
		return 1
	}
	count := 1 // base complexity
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.IfStmt:
			count++
		case *ast.ForStmt:
			count++
		case *ast.RangeStmt:
			count++
		case *ast.CaseClause:
			count++
		case *ast.CommClause:
			count++
		case *ast.BinaryExpr:
			be := n.(*ast.BinaryExpr)
			if be.Op == token.LAND || be.Op == token.LOR {
				count++
			}
		}
		return true
	})
	return count
}

// collectCalls inspects the body of fn and returns a sorted slice of callee keys.
//
// Resolution strategy:
//  1. If the callee name exists in localFuncs (defined in the same file/package),
//     emit core.SymbolKey(service, pkgName, callee) — unless the parser's
//     scope resolution binds the name to a parameter or local (B1).
//  2. For selector expressions (pkg.Func or receiver.Method), emit "pkg.Func" as a
//     bare unresolved key when the selector target is not a local variable (i.e., it
//     looks like a package-qualified call). When the selector base is an EXPLICIT
//     import alias from the file's import table, the callee is recorded under the
//     import path's last segment (less a version suffix, importQualifier)
//     instead of the file-local alias (see the Extract
//     doc comment). A local variable that shadows an import identifier is an
//     accepted AST-level approximation — scope tracking is out of budget here, and
//     a wrong "seg.Name" form can only fail to resolve (ambiguity → nothing), never
//     invent an edge to an unrelated symbol the way a raw alias string could.
//  3. All callee names are deduplicated and sorted.
//
// VS-6 (docs/plans/verify-spine.md): a function referenced as a VALUE, not
// called at this site — mux.HandleFunc(p, h), a route-table literal
// {p, h}, an http.HandlerFunc(h) conversion, middleware(h) — is recorded
// too, additively, using the same key forms: a package-local ident
// (localFuncs) or a "pkg.Func" import-table selector. Only these two
// precise, already-established-safe forms are recorded in value position —
// unlike call position, an arbitrary bare ident here is usually just a
// plain variable, and the syntax pass has no type information to tell the
// two apart, so recall is deliberately traded for precision (the typed
// pass, which DOES have type information, covers the rest — e.g. a method
// value on a local receiver var). Three positions are excluded because they
// are not references at all: a CallExpr's own Fun (already classified
// above), a composite-literal KEY (a field NAME), and the left side of an
// assignment (the ASSIGNED-TO variable).
//
// LB-F66 (O260): a selector's own Sel is a field or method name, never the
// package-level function of that name; and a value no function can be is no
// reference either (skipNonFuncValue): an operand of a comparison against
// anything but nil or of any other binary operator, a switch tag or case
// value, the base of a further selector, and a unary, slice or increment
// operand. A range operand is not one of them: since Go 1.23 it may be a
// function (`for x := range All`). A type stays a reference: `var t pkg.T` and
// `pkg.T{...}` are how a test reaches a type a plan row names (verify's
// test_reaches) and how product reach links a package only a type names. A
// method called on any receiver expression is a call too:
// "<receiver>.Method", the receiver rendered by calleeQualifier (a selector
// chain as written, a call's or an index's result as "f()" or "a[]"), so its
// last segment is the method's name as BareName and the store's CalleeName
// read it.
func collectCalls(service, pkgName string, fn *ast.FuncDecl, localFuncs map[string]bool, imports map[string]string, record func(string, token.Pos)) []string {
	if fn.Body == nil {
		return nil
	}

	seen := map[string]bool{}
	add := func(target string, pos token.Pos) {
		seen[target] = true
		if record != nil {
			record(target, pos)
		}
	}

	// skip marks AST nodes the value-ref pass below must not treat as a
	// reference (see the doc comment). Registered at the parent node's
	// visit — ast.Inspect is pre-order, so a child is marked before Inspect
	// itself reaches it.
	skip := map[ast.Expr]bool{}

	// varPkg tracks receiver variables whose initializer is a
	// constructor-shaped selector call into an imported package:
	// `l := ladder.New(...)` maps "l" → the ladder import path. AST-local
	// only: same function body, pre-order traversal (an assignment statement
	// is visited before any later statement that uses the variable). A
	// variable re-assigned from a DIFFERENT package is dropped — genuine
	// ambiguity resolves to nothing, never last-wins.
	varPkg := map[string]string{}
	varPkgDropped := map[string]bool{}

	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range node.Lhs {
				skip[lhs] = true
			}
			if node.Tok == token.ASSIGN && allBlank(node.Lhs) {
				skipBlankSinkRefs(skip, node.Rhs)
			}
			if len(node.Lhs) != len(node.Rhs) {
				return true
			}
			for i, lhs := range node.Lhs {
				lhsIdent, ok := lhs.(*ast.Ident)
				if !ok || lhsIdent.Name == "_" {
					continue
				}
				rhsCall, ok := node.Rhs[i].(*ast.CallExpr)
				if !ok {
					continue
				}
				sel, ok := rhsCall.Fun.(*ast.SelectorExpr)
				if !ok {
					continue
				}
				pkgIdent, ok := sel.X.(*ast.Ident)
				if !ok {
					continue
				}
				imp, ok := imports[pkgIdent.Name]
				if !ok || varPkgDropped[lhsIdent.Name] {
					continue
				}
				if prev, ok := varPkg[lhsIdent.Name]; ok && prev != imp {
					delete(varPkg, lhsIdent.Name)
					varPkgDropped[lhsIdent.Name] = true
					continue
				}
				varPkg[lhsIdent.Name] = imp
			}
			return true

		case *ast.BinaryExpr:
			// Function values compare only with nil: an operand of any other
			// comparison, or of any other operator, is no function (LB-F66).
			if (node.Op == token.EQL || node.Op == token.NEQ) && (isNilIdent(node.X) || isNilIdent(node.Y)) {
				return true
			}
			skipNonFuncValue(skip, node.X)
			skipNonFuncValue(skip, node.Y)
			return true
		case *ast.UnaryExpr:
			skipNonFuncValue(skip, node.X)
			return true
		case *ast.SliceExpr:
			skipNonFuncValue(skip, node.X)
			return true
		case *ast.SwitchStmt:
			skipNonFuncValue(skip, node.Tag)
			if node.Body != nil {
				for _, st := range node.Body.List {
					if cc, ok := st.(*ast.CaseClause); ok {
						for _, e := range cc.List {
							skipNonFuncValue(skip, e)
						}
					}
				}
			}
			return true
		// A range operand stays a reference: since Go 1.23 it may be a
		// function (`for x := range All` calls All).
		case *ast.IncDecStmt:
			skipNonFuncValue(skip, node.X)
			return true

		case *ast.ValueSpec:
			// `var _ = f` in a body: a blank sink is no reference (EW-15).
			for i, name := range node.Names {
				if name.Name == "_" && i < len(node.Values) && len(node.Names) == len(node.Values) {
					skipBlankSinkRefs(skip, node.Values[i:i+1])
				}
			}
			return true

		case *ast.CallExpr:
			skip[node.Fun] = true
			fun := node.Fun
			for {
				// A generic instantiation F[T](x) calls F (T stays a reference).
				switch ix := fun.(type) {
				case *ast.IndexExpr:
					skip[ix.X] = true
					fun = ix.X
					continue
				case *ast.IndexListExpr:
					skip[ix.X] = true
					fun = ix.X
					continue
				}
				break
			}
			switch fun := fun.(type) {
			case *ast.Ident:
				// Simple call: Foo()
				name := fun.Name
				if localFuncs[name] && !isLocalObject(fun) {
					key := core.SymbolKey(service, pkgName, name)
					add(key, fun.Pos())
				} else {
					// Record bare name for unresolved builtins/other symbols.
					add(name, fun.Pos())
				}
			case *ast.SelectorExpr:
				// Selector call: pkg.Func() or receiver.Method()
				sel := fun.Sel.Name
				if ident, ok := fun.X.(*ast.Ident); ok {
					if imp, ok := varPkg[ident.Name]; ok {
						// Method call on a constructor-initialized receiver:
						// record the constructor-scoped form alongside the
						// legacy "<var>.Method" form (checked before the import
						// table — a local variable shadows an import ident).
						add(imp+"#."+sel, fun.Sel.Pos())
						add(ident.Name+"."+sel, fun.Sel.Pos())
					} else if imp, ok := imports[ident.Name]; ok {
						// Canonical package identity: the import path's last
						// segment less any version suffix, never the
						// file-local alias.
						add(importQualifier(imp)+"."+sel, fun.Sel.Pos())
					} else {
						add(ident.Name+"."+sel, fun.Sel.Pos())
					}
				} else {
					// A method called on a selector chain or on a call's or an
					// index's result (LB-F66).
					add(calleeQualifier(fun.X, imports)+"."+sel, fun.Sel.Pos())
				}
			}
			return true

		case *ast.CompositeLit:
			for _, elt := range node.Elts {
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					if keyIdent, ok := kv.Key.(*ast.Ident); ok {
						skip[keyIdent] = true
					}
				}
			}
			return true

		case *ast.Ident:
			// Value position: only a known local func/method name counts
			// (see the doc comment) — everything else is silently ignored,
			// same as an unresolvable call target would be.
			if !skip[node] && localFuncs[node.Name] && !isLocalObject(node) {
				add(core.SymbolKey(service, pkgName, node.Name), node.Pos())
			}
			return true

		case *ast.SelectorExpr:
			// The selected name is a field or method, never the
			// package-level function of the same name; a selector's base
			// that is itself selected from is no function value (LB-F66).
			skip[node.Sel] = true
			skipNonFuncValue(skip, node.X)
			// Value position: only an explicit "pkg.Func" import-table
			// selector counts (see the doc comment).
			if !skip[node] {
				if ident, ok := node.X.(*ast.Ident); ok {
					if imp, ok := imports[ident.Name]; ok {
						add(importQualifier(imp)+"."+node.Sel.Name, node.Sel.Pos())
					}
				}
			}
			return true
		}
		return true
	})

	if len(seen) == 0 {
		return nil
	}

	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// skipNonFuncValue marks e (parentheses aside) when it is a name or a
// selector: called from a position no function value can take (LB-F66).
func skipNonFuncValue(skip map[ast.Expr]bool, e ast.Expr) {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			break
		}
		e = p.X
	}
	switch e.(type) {
	case *ast.Ident, *ast.SelectorExpr:
		skip[e] = true
	}
}

// isLocalObject reports whether the parser's scope resolution bound id to
// something other than a func: a parameter, a local variable, a constant or
// a type declared in this file. Such a name shadows (or merely shares) the
// name of a same-file func or method and is never a reference to it (B1).
// An unresolved name (Obj nil) is left to the localFuncs reading.
func isLocalObject(id *ast.Ident) bool {
	return id.Obj != nil && id.Obj.Kind != ast.Fun
}

// isNilIdent reports whether e is the predeclared nil.
func isNilIdent(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "nil"
}

// calleeQualifier renders a method call's receiver expression for the
// stored call text (LB-F66): a name (an import alias canonicalized to its
// path's last segment, as for "pkg.Func"), a selector chain as written, a
// call's result as "<fun>()" and an index's as "<x>[]"; anything else is
// "()". Its last segment is never mistaken for the callee: BareName and the
// store's CalleeName keep the text after the last '.'.
func calleeQualifier(e ast.Expr, imports map[string]string) string {
	switch x := e.(type) {
	case *ast.Ident:
		if imp, ok := imports[x.Name]; ok {
			return importQualifier(imp)
		}
		return x.Name
	case *ast.SelectorExpr:
		return calleeQualifier(x.X, imports) + "." + x.Sel.Name
	case *ast.CallExpr:
		return calleeQualifier(x.Fun, imports) + "()"
	case *ast.IndexExpr:
		return calleeQualifier(x.X, imports) + "[]"
	case *ast.IndexListExpr:
		return calleeQualifier(x.X, imports) + "[]"
	case *ast.ParenExpr:
		return calleeQualifier(x.X, imports)
	case *ast.StarExpr:
		return calleeQualifier(x.X, imports)
	}
	return "()"
}

// allBlank reports whether every expression is the blank identifier.
func allBlank(exprs []ast.Expr) bool {
	for _, e := range exprs {
		if id, ok := e.(*ast.Ident); !ok || id.Name != "_" {
			return false
		}
	}
	return len(exprs) > 0
}

// skipBlankSinkRefs marks each value that is a bare function reference
// (an identifier or a selector, parentheses aside) assigned to the blank
// identifier: `_ = f` and `var _ = f` keep a name alive for the compiler
// or a linter and never call it, so they are no reference (EW-15). A call
// in the same position (`_ = f()`) still runs and still counts.
func skipBlankSinkRefs(skip map[ast.Expr]bool, values []ast.Expr) {
	for _, v := range values {
		for {
			p, ok := v.(*ast.ParenExpr)
			if !ok {
				break
			}
			v = p.X
		}
		switch v.(type) {
		case *ast.Ident, *ast.SelectorExpr:
			skip[v] = true
		}
	}
}
