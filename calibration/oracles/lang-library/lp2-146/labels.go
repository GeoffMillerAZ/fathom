//go:build ignore

// labels prints, for each CUE file argument, the line and label (with its ? or !
// mark) of every field, as the parser of the CUE version it is built with reads it.
// record.py builds it in a scratch module that requires that version.
package main

import (
	"encoding/json"
	"os"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/parser"
	"cuelang.org/go/cue/token"
)

type label struct {
	Line  int    `json:"line"`
	Label string `json:"label"`
	Ident bool   `json:"ident"`
}

func main() {
	out := map[string][]label{}
	for _, path := range os.Args[1:] {
		f, err := parser.ParseFile(path, nil)
		if err != nil {
			continue
		}
		rows := []label{}
		ast.Walk(f, func(n ast.Node) bool {
			x, ok := n.(*ast.Field)
			if !ok {
				return true
			}
			name, _, err := ast.LabelName(x.Label)
			if err != nil {
				return true
			}
			l := label{Line: x.Pos().Line(), Label: name, Ident: ast.IsValidIdent(name)}
			if _, quoted := x.Label.(*ast.BasicLit); quoted && l.Ident && (name[0] == '#' || name[0] == '_') {
				l.Ident = false
			}
			if x.Constraint == token.OPTION || x.Constraint == token.NOT {
				l.Label += x.Constraint.String()
			}
			rows = append(rows, l)
			return true
		}, nil)
		out[path] = rows
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		os.Exit(1)
	}
}
