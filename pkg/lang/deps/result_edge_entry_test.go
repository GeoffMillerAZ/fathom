package deps

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

func TestResultEdgesEnterThroughAddEdge(t *testing.T) {
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	// Every use of the writable slice is accounted for, including reads
	// that would otherwise allow an alias to be mutated. A newly added
	// writer requires a deliberate change to this test.
	allowedUses := map[string]int{
		"result.go:addEdge":               2,
		"result.go:finish":                3,
		"result.go:resolveExtension":      2,
		"dockerfile_context.go:local":     4,
		"python_paths.go:finishFromLists": 1,
		// LX-58 inspects finalized edges when making its scoped claim.
		"reader.go:finishWithAdmission": 1,
		// HLP-15 reads the edges to emit one edge row each: the capacity and the loop. It never writes them.
		"rows.go:Rows": 2,
	}
	allowedWrites := map[string]bool{
		"result.go:addEdge:f.Edges = append(f.Edges, e)":                true,
		"result.go:finish:f.Edges = slices.Compact(f.Edges)":            true,
		"dockerfile_context.go:local:d.out.Edges = d.out.Edges[:start]": true,
	}
	sources := token.NewFileSet()
	insertions := 0
	for _, file := range files {
		name := file.Name()
		if file.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		syntax, err := parser.ParseFile(sources, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range syntax.Decls {
			fn, isFunc := decl.(*ast.FuncDecl)
			scope := name + ":"
			if isFunc {
				scope += fn.Name.Name
			}
			ast.Inspect(decl, func(node ast.Node) bool {
				switch n := node.(type) {
				case *ast.CompositeLit:
					typ, ok := n.Type.(*ast.Ident)
					if ok && typ.Name == "FileDeps" && len(n.Elts) != 0 && scope != "result.go:newResult" {
						t.Errorf("%v: nonempty result initialized outside newResult", sources.Position(n.Pos()))
					}
				case *ast.KeyValueExpr:
					key, ok := n.Key.(*ast.Ident)
					if ok && key.Name == "Edges" {
						literal, isSlice := n.Value.(*ast.CompositeLit)
						if scope != "result.go:newResult" || !isSlice || len(literal.Elts) != 0 {
							t.Errorf("%v: initial edge slice must be empty", sources.Position(n.Pos()))
						}
					}
				case *ast.SelectorExpr:
					if n.Sel.Name == "Edges" {
						allowedUses[scope]--
						if allowedUses[scope] < 0 {
							t.Errorf("%v: new access to the edge slice in %s", sources.Position(n.Pos()), scope)
						}
					}
				case *ast.AssignStmt:
					for _, lhs := range n.Lhs {
						ast.Inspect(lhs, func(node ast.Node) bool {
							field, ok := node.(*ast.SelectorExpr)
							if ok && field.Sel.Name == "Edges" {
								var statement bytes.Buffer
								if err := format.Node(&statement, sources, n); err != nil {
									t.Fatal(err)
								}
								key := scope + ":" + statement.String()
								if !allowedWrites[key] {
									t.Errorf("%v: unexpected edge-slice write %s", sources.Position(n.Pos()), statement.String())
								}
								if key == "result.go:addEdge:f.Edges = append(f.Edges, e)" {
									insertions++
								}
							}
							return true
						})
					}
				}
				return true
			})
		}
	}
	if insertions != 1 {
		t.Errorf("edge insertion sites = %d, want 1", insertions)
	}
}
