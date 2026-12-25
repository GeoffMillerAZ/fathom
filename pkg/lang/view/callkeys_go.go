package view

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"strconv"
)

// readGoCallUses is the Go adapter. It reports each selector on a name the file does not declare,
// and each bare name a dot import may provide. The parser resolves a name to its declaration by
// scope, so a parameter or local that hides a package carries an object and is left out.
// Handle and HandleFunc on any other value are reported as uses of http.ServeMux, unproven when
// the file does not prove that type.
func readGoCallUses(source []byte) ([]callUse, error) {
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, "", source, 0)
	if err != nil {
		return nil, err
	}
	imports := map[string]string{}
	var dots []string
	for _, spec := range file.Imports {
		module, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, err
		}
		switch {
		case spec.Name == nil:
			imports[goImportName(module)] = module
		case spec.Name.Name == ".":
			dots = append(dots, module)
		case spec.Name.Name != "_":
			imports[spec.Name.Name] = module
		}
	}

	names := goHTTPNames{imports: imports, dots: dots}
	var uses []callUse
	// calls maps a callee expression to its call. A parent is visited before its callee.
	calls := map[ast.Expr]*ast.CallExpr{}
	outer := map[ast.Expr]ast.Expr{}
	skip := map[*ast.Ident]bool{}
	add := func(expr ast.Expr, use callUse) {
		if wrapped, ok := outer[expr]; ok {
			expr = wrapped
		}
		var node ast.Node = expr
		if call := calls[expr]; call != nil {
			node, use.called = call, true
			for _, arg := range call.Args {
				var read callArg
				if lit, ok := ast.Unparen(arg).(*ast.BasicLit); ok {
					switch lit.Kind {
					case token.STRING:
						value, err := strconv.Unquote(lit.Value)
						read = callArg{literal: err == nil, value: value}
					case token.INT:
						read = callArg{number: lit.Value}
					default:
						read = callArg{constant: true}
					}
				}
				use.args = append(use.args, read)
			}
			if call.Ellipsis.IsValid() && len(use.args) > 0 {
				use.args[len(use.args)-1] = callArg{spread: true}
			}
		}
		use.start, use.end = set.Position(node.Pos()).Offset, set.Position(node.End()).Offset
		uses = append(uses, use)
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			calls[n.Fun] = n
		case *ast.ParenExpr:
			whole := ast.Expr(n)
			if wrapped, ok := outer[n]; ok {
				whole = wrapped
			}
			outer[n.X] = whole
		case *ast.FuncDecl:
			skip[n.Name] = true
		case *ast.Field:
			for _, name := range n.Names {
				skip[name] = true
			}
		case *ast.KeyValueExpr:
			if key, ok := n.Key.(*ast.Ident); ok {
				skip[key] = true
			}
		case *ast.SelectorExpr:
			skip[n.Sel] = true
			x, ok := ast.Unparen(n.X).(*ast.Ident)
			// A package name that the file does not hide is not a receiver.
			qualified := ok && x.Obj == nil && (imports[x.Name] != "" || x.Name == goImportName(httpModule)) //nolint:staticcheck // as below
			if !qualified && (n.Sel.Name == "Handle" || n.Sel.Name == "HandleFunc") {
				add(n, callUse{module: httpModule, member: muxType + "." + n.Sel.Name, unproven: !bindMuxReceiver(names, n.X)})
			}
			if !ok {
				return true
			}
			skip[x] = true
			if x.Obj != nil { //nolint:staticcheck // file-local scope resolution is all this needs
				return true
			}
			use := callUse{module: imports[x.Name], member: n.Sel.Name}
			if use.module == "" {
				use.receiver = x.Name
			}
			add(n, use)
		case *ast.Ident:
			if !skip[n] && n.Obj == nil { //nolint:staticcheck // as above
				for _, module := range dots {
					add(n, callUse{module: module, member: n.Name})
				}
			}
		}
		return true
	})
	return uses, nil
}

var (
	majorElement = regexp.MustCompile(`^v[0-9]+$`)
	dottedMajor  = regexp.MustCompile(`\.v[0-9]+$`)
)

// goImportName is the conventional name of an unaliased import: the last element, without a major
// version. A package that declares some other name is not found.
func goImportName(module string) string {
	name := path.Base(module)
	if majorElement.MatchString(name) && path.Dir(module) != "." {
		name = path.Base(path.Dir(module))
	}
	return dottedMajor.ReplaceAllString(name, "")
}
