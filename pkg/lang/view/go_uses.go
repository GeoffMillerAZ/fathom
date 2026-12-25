package view

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The reasons a place that writes the name cannot be decided by syntax.
const (
	goUseDotImport    = "dot-import"
	goUseSyntaxError  = "syntax-error"
	goUseCompositeKey = "composite-key"
	goUseNoModule     = "no-module-path"
)

// ReadGoUses lists the places that mean the package level function, type,
// variable or constant that file declares as name, in its package and in every
// file that imports it. name may carry the package name, as in pkg.Name. It
// refuses a method, a field and a name the file does not declare.
// Comment and string counts cover the package and its importers only.
func ReadGoUses(ctx context.Context, fsys fs.FS, file, name string, opts TreeOptions) (OccurrenceTreeResult, error) {
	return readGoUses(ctx, fsys, file, name, opts)
}

// goUseTarget is one package level declaration.
type goUseTarget struct {
	dir, pkg, name string
	// module is the folder of the go.mod and importPath is empty without one.
	module, importPath string
	test               bool
}

func readGoUses(ctx context.Context, fsys fs.FS, file, name string, opts TreeOptions) (OccurrenceTreeResult, error) {
	target, err := goUseDeclaration(fsys, file, name, opts.limits().MaxFileBytes)
	if err != nil {
		return OccurrenceTreeResult{}, err
	}
	skipFile := func(file string) string {
		if path.Ext(file) != ".go" {
			return SkipUnmeasuredDialect
		}
		return ""
	}
	scanned := scanTree(ctx, fsys, opts, skipFile, func() (treeReader[OccurrenceResult], func(), error) {
		return func(_ context.Context, file lang.File) (*OccurrenceResult, string) {
			return target.read(fsys, file.Path, file.Src)
		}, func() {}, nil
	})
	result := OccurrenceTreeResult{
		Files: make([]OccurrenceFile, 0, scanned.filesRead), FilesRead: scanned.filesRead, Skipped: scanned.skipped,
	}
	for _, file := range scanned.files {
		if file.result != nil {
			result.Files = append(result.Files, OccurrenceFile{Path: file.path, Dialect: "go", OccurrenceResult: *file.result})
		}
	}
	return result, nil
}

func goUseDeclaration(fsys fs.FS, file, name string, maxBytes int64) (goUseTarget, error) {
	if !fs.ValidPath(file) || path.Ext(file) != ".go" {
		return goUseTarget{}, errors.New("not-a-go-file")
	}
	info, err := fs.Stat(fsys, file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxBytes {
		return goUseTarget{}, errors.New("unreadable")
	}
	source, err := fs.ReadFile(fsys, file)
	if err != nil {
		return goUseTarget{}, errors.New("unreadable")
	}
	parsed, err := parser.ParseFile(token.NewFileSet(), file, source, 0)
	if err != nil {
		return goUseTarget{}, errors.New(goUseSyntaxError)
	}
	target := goUseTarget{dir: path.Dir(file), pkg: parsed.Name.Name, name: name, test: strings.HasSuffix(file, "_test.go")}
	if pkg, short, found := strings.Cut(name, "."); found && pkg == target.pkg {
		target.name = short
	}
	declared := false
	for node := range goPackageDecls(parsed) {
		switch node := node.(type) {
		case *ast.FuncDecl:
			declared = declared || node.Name.Name == target.name && target.name != "init"
		case *ast.TypeSpec:
			declared = declared || node.Name.Name == target.name
		case *ast.ValueSpec:
			declared = declared || slices.ContainsFunc(node.Names, func(id *ast.Ident) bool { return id.Name == target.name })
		}
	}
	if !declared || target.name == "_" {
		return goUseTarget{}, errors.New("not-package-level")
	}
	if module, modulePath := goUseModule(fsys, target.dir); modulePath != "" {
		target.module = module
		target.importPath = modulePath
		if target.dir != module {
			target.importPath = path.Join(modulePath, strings.TrimPrefix(target.dir, module+"/"))
		}
	}
	return target, nil
}

// goPackageDecls is the set of a file's package level declarations, without methods.
func goPackageDecls(file *ast.File) map[any]bool {
	out := map[any]bool{}
	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			if decl.Recv == nil {
				out[decl] = true
			}
		case *ast.GenDecl:
			for _, spec := range decl.Specs {
				out[spec] = true
			}
		}
	}
	return out
}

// goUseModule is the folder and module path of the nearest go.mod.
func goUseModule(fsys fs.FS, dir string) (string, string) {
	for {
		data, err := fs.ReadFile(fsys, path.Join(dir, "go.mod"))
		if err == nil {
			return dir, modfile.ModulePath(data)
		}
		if !errors.Is(err, fs.ErrNotExist) || dir == "." {
			return dir, ""
		}
		dir = path.Dir(dir)
	}
}

func (t goUseTarget) read(fsys fs.FS, name string, source []byte) (*OccurrenceResult, string) {
	out := &OccurrenceResult{Ranges: []lang.SourceRange{}}
	// The go tool does not compile these files.
	if base := path.Base(name); strings.HasPrefix(base, "_") || strings.HasPrefix(base, ".") {
		return out, ""
	}
	set := token.NewFileSet()
	file, parseErr := parser.ParseFile(set, name, source, 0)
	index := lang.NewSourceIndex(source)
	span := func(start int) lang.SourceRange {
		r, _ := index.Range(start, start+len(t.name))
		return r
	}
	unknown := func(start int, reason string) {
		out.Unknown = append(out.Unknown, OccurrenceUnknown{Range: span(start), Reason: reason})
	}
	count := func() bool {
		counts, err := readGoOccurrences(source, t.name)
		out.CommentMatches, out.StringMatches = counts.CommentMatches, counts.StringMatches
		return err == nil
	}
	if parseErr != nil {
		err := scanGoTokens(source, func(kind token.Token, start, end int) {
			if kind == token.IDENT && string(source[start:end]) == t.name {
				unknown(start, goUseSyntaxError)
			}
		})
		if err != nil || !count() {
			return nil, "unreadable"
		}
		return out, ""
	}
	offset := func(pos token.Pos) int { return set.PositionFor(pos, false).Offset }
	same := path.Dir(name) == t.dir && file.Name.Name == t.pkg
	locals, dot := map[string]bool{}, false
	// A test file's declarations reach only its own folder, and main reaches nothing.
	if !same && t.pkg != "main" && (!t.test || path.Dir(name) == t.dir && !strings.HasSuffix(t.pkg, "_test")) {
		for _, spec := range file.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil || imported != t.importPath {
				continue
			}
			// Another module with the same path imports its own copy.
			if module, modulePath := goUseModule(fsys, path.Dir(name)); module != t.module {
				if _, own := goUseModule(fsys, t.module); own == modulePath {
					continue
				}
			}
			switch {
			case spec.Name == nil:
				locals[t.pkg] = true
			case spec.Name.Name == ".":
				dot = true
			case spec.Name.Name != "_":
				locals[spec.Name.Name] = true
			}
		}
	}
	// Without a module path no import can be matched, so a selector may mean the name.
	lost := !same && t.importPath == "" && t.pkg != "main"
	// Any dot import may then be the target, so a bare name may mean it.
	if lost {
		dot = slices.ContainsFunc(file.Imports, func(spec *ast.ImportSpec) bool { return spec.Name != nil && spec.Name.Name == "." })
	}
	if !same && !dot && len(locals) == 0 && !lost {
		return out, ""
	}
	decls := goPackageDecls(file)
	// named holds identifiers that declare or select something else.
	named := map[*ast.Ident]bool{file.Name: true}
	keys := map[*ast.Ident]bool{}
	ast.Inspect(file, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.ImportSpec:
			return false
		case *ast.SelectorExpr:
			named[node.Sel] = true
			x, ok := node.X.(*ast.Ident)
			if !ok || x.Obj != nil || node.Sel.Name != t.name {
				break
			}
			switch {
			case locals[x.Name]:
				out.Ranges = append(out.Ranges, span(offset(node.Sel.Pos())))
			case lost && slices.ContainsFunc(file.Imports, func(spec *ast.ImportSpec) bool { return goUseMayName(spec, x.Name, t.pkg) }):
				unknown(offset(node.Sel.Pos()), goUseNoModule)
			}
		case *ast.FuncDecl:
			if node.Recv != nil {
				named[node.Name] = true
			}
		case *ast.Field:
			for _, id := range node.Names {
				named[id] = true
			}
		case *ast.LabeledStmt:
			named[node.Label] = true
		case *ast.BranchStmt:
			if node.Label != nil {
				named[node.Label] = true
			}
		case *ast.CompositeLit:
			for _, element := range node.Elts {
				if pair, ok := element.(*ast.KeyValueExpr); ok {
					if id, ok := pair.Key.(*ast.Ident); ok {
						keys[id] = true
					}
				}
			}
		case *ast.Ident:
			if node.Name != t.name || named[node] || !same && !dot || node.Obj != nil && !decls[node.Obj.Decl] {
				break
			}
			switch {
			case lost && dot:
				unknown(offset(node.Pos()), goUseNoModule)
			case dot:
				unknown(offset(node.Pos()), goUseDotImport)
			case keys[node]:
				unknown(offset(node.Pos()), goUseCompositeKey)
			default:
				out.Ranges = append(out.Ranges, span(offset(node.Pos())))
			}
		}
		return true
	})
	// A selector in a file that only may import the package is not a reason to count its text.
	if (!lost || len(out.Unknown) != 0) && !count() {
		return nil, "unreadable"
	}
	return out, ""
}

// goUseMayName reports whether an import may bind the local name x to a package named pkg.
func goUseMayName(spec *ast.ImportSpec, x, pkg string) bool {
	if spec.Name != nil {
		return spec.Name.Name == x
	}
	return x == pkg
}
