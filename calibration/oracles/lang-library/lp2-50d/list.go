//go:build ignore

// Command list reads file names on stdin and prints, per file, the nolint
// markers that go/scanner finds in comments, with the declaration go/parser
// puts each in. The grammar is golangci-lint's: //nolint[:name,...].
package main

import (
	"bufio"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"os"
	"regexp"
	"strings"
)

type marker struct {
	Line   int    `json:"line"`
	Tool   string `json:"tool"`
	Rule   string `json:"rule"`
	Symbol string `json:"symbol"`
}

var nolint = regexp.MustCompile(`^//\s*nolint\b(?::\s*([\w.-]+(?:\s*,\s*[\w.-]+)*))?`)

type decl struct {
	name     string
	from, to int
}

func main() {
	in := bufio.NewScanner(os.Stdin)
	out := json.NewEncoder(os.Stdout)
	for in.Scan() {
		src, err := os.ReadFile(in.Text())
		if err != nil {
			panic(err)
		}
		markers, ok := list(src)
		if err := out.Encode(map[string]any{"file": in.Text(), "ok": ok, "markers": markers}); err != nil {
			panic(err)
		}
	}
}

func list(src []byte) ([]marker, bool) {
	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, "x.go", src, parser.ParseComments)
	if err != nil {
		return nil, false
	}
	var decls []decl
	add := func(name string, n ast.Node) {
		decls = append(decls, decl{name, fset.Position(n.Pos()).Line, fset.Position(n.End()).Line})
	}
	ast.Inspect(parsed, func(n ast.Node) bool {
		switch d := n.(type) {
		case *ast.FuncDecl:
			name := d.Name.Name
			if d.Recv != nil && len(d.Recv.List) > 0 {
				t := d.Recv.List[0].Type
				if s, ok := t.(*ast.StarExpr); ok {
					t = s.X
				}
				if g, ok := t.(*ast.IndexExpr); ok {
					t = g.X
				}
				if id, ok := t.(*ast.Ident); ok {
					name = id.Name + "." + name
				}
			}
			add(name, d)
			return false
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				var at ast.Node = spec
				if len(d.Specs) == 1 {
					at = d
				}
				switch s := spec.(type) {
				case *ast.TypeSpec:
					add(s.Name.Name, at)
					if st, ok := s.Type.(*ast.StructType); ok {
						for _, f := range st.Fields.List {
							for _, id := range f.Names {
								add(s.Name.Name+"."+id.Name, f)
							}
						}
					}
				case *ast.ValueSpec:
					add(s.Names[0].Name, at)
				}
			}
			return false
		}
		return true
	})
	lines := strings.Split(string(src), "\n")
	var s scanner.Scanner
	file := token.NewFileSet().AddFile("x.go", -1, len(src))
	s.Init(file, src, nil, scanner.ScanComments)
	markers := []marker{}
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			return markers, true
		}
		if tok != token.COMMENT {
			continue
		}
		m := nolint.FindStringSubmatch(lit)
		if m == nil {
			continue
		}
		line := file.Position(pos).Line
		at := line
		if strings.HasPrefix(strings.TrimSpace(lines[line-1]), "//") {
			for at < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[at-1]), "//") {
				at++
			}
		}
		symbol, size := "", 1<<30
		for _, d := range decls {
			if d.from <= at && at <= d.to && d.to-d.from < size {
				symbol, size = d.name, d.to-d.from
			}
		}
		for _, rule := range strings.Split(m[1], ",") {
			markers = append(markers, marker{line, "nolint", strings.TrimSpace(rule), symbol})
		}
	}
}
