//go:build ignore

// Command mutate seeds one fault in a Go file. With no index it prints the
// number of candidates, else it rewrites the file with that candidate.
//
//	go run mutate.go FILE [INDEX]
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strconv"
)

type fault struct {
	from, to   int
	text, rule string
}

var swapped = map[token.Token]token.Token{
	token.EQL: token.NEQ, token.NEQ: token.EQL, token.LSS: token.LEQ, token.LEQ: token.LSS,
	token.GTR: token.GEQ, token.GEQ: token.GTR, token.ADD: token.SUB, token.SUB: token.ADD,
	token.LAND: token.LOR, token.LOR: token.LAND,
}

func main() {
	src, err := os.ReadFile(os.Args[1])
	check(err)
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, os.Args[1], src, 0)
	check(err)
	at := func(p token.Pos) int { return set.Position(p).Offset }
	var faults []fault
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ImportSpec:
			return false
		case *ast.Field:
			return false // struct tags
		case *ast.IfStmt:
			from, to := at(n.Cond.Pos()), at(n.Cond.End())
			faults = append(faults, fault{from, to, "!(" + string(src[from:to]) + ")", "negate-condition"})
		case *ast.BinaryExpr:
			if op, ok := swapped[n.Op]; ok {
				from := at(n.OpPos)
				faults = append(faults, fault{from, from + len(n.Op.String()), op.String(), "swap-operator"})
			}
		case *ast.Ident:
			if to, ok := map[string]string{"true": "false", "false": "true"}[n.Name]; ok {
				faults = append(faults, fault{at(n.Pos()), at(n.End()), to, "flip-bool"})
			}
		case *ast.BasicLit:
			switch n.Kind {
			case token.INT:
				if v, err := strconv.ParseInt(n.Value, 0, 32); err == nil {
					faults = append(faults, fault{at(n.Pos()), at(n.End()), strconv.FormatInt(v+1, 10), "change-int"})
				}
			case token.STRING:
				end := at(n.End()) - 1
				faults = append(faults, fault{end, end, "_", "change-string"})
			}
		}
		return true
	})
	slices.SortStableFunc(faults, func(a, b fault) int { return a.from - b.from })
	if len(os.Args) == 2 {
		fmt.Println(len(faults))
		return
	}
	i, err := strconv.Atoi(os.Args[2])
	check(err)
	f := faults[i]
	check(os.WriteFile(os.Args[1], slices.Concat(src[:f.from], []byte(f.text), src[f.to:]), 0o644))
	fmt.Println(f.rule, set.File(file.Pos()).Line(set.File(file.Pos()).Pos(f.from)))
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
