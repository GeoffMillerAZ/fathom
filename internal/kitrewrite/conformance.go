package kitrewrite

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// ConformanceTestFiles returns the test files in dir that call
// RunConformance through an import of decisiontestPath.
func ConformanceTestFiles(dir, decisiontestPath string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	var files []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		filename := filepath.Join(dir, entry.Name())
		file, err := parser.ParseFile(fset, filename, nil, 0)
		if err != nil {
			return nil, err
		}
		if callsConformance(file, decisiontestPath) {
			files = append(files, filename)
		}
	}
	return files, nil
}

func callsConformance(file *ast.File, decisiontestPath string) bool {
	aliases := make(map[string]bool)
	for _, imp := range file.Imports {
		importPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil || importPath != decisiontestPath {
			continue
		}
		name := path.Base(importPath)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name != "_" && name != "." {
			aliases[name] = true
		}
	}
	for node := range ast.Preorder(file) {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			continue
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "RunConformance" {
			continue
		}
		// Imports have no Go AST object. A local declaration that shadows
		// the package alias does.
		if id, ok := sel.X.(*ast.Ident); ok && id.Obj == nil && aliases[id.Name] {
			return true
		}
	}
	return false
}
