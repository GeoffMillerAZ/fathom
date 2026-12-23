package main

import (
	"bytes"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/scanner"
	"go/token"
	"strconv"
	"strings"
)

// The Go recount follows calibration/oracles/lang-library/lx5-delta. It reads
// go/ast and go/scanner and never fathom's extractor.

func goStream(src []byte) string {
	if len(src) == 0 {
		return ""
	}
	file := token.NewFileSet().AddFile("", -1, len(src))
	var lex scanner.Scanner
	lex.Init(file, src, nil, 0)
	type tok struct {
		kind token.Token
		text string
	}
	var all []tok
	for {
		_, t, text := lex.Scan()
		all = append(all, tok{t, text})
		if t == token.EOF {
			break
		}
	}
	var out strings.Builder
	for i, current := range all[:len(all)-1] {
		if current.kind == token.SEMICOLON {
			switch all[i+1].kind {
			case token.RPAREN, token.RBRACE, token.EOF:
				continue
			}
			current.text = ""
		}
		out.WriteString(strconv.Itoa(int(current.kind)) + strconv.Quote(current.text))
	}
	return digest(out.String())
}

func goDecls(src []byte) ([]decl, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "f.go", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	off := fset.File(file.Pos()).Offset
	raw := func(c *ast.Comment) string {
		rest := src[off(c.Pos()):]
		if strings.HasPrefix(c.Text, "/*") {
			if body, _, ok := bytes.Cut(rest[2:], []byte("*/")); ok {
				return string(rest[:len(body)+4])
			}
		}
		line, _, _ := bytes.Cut(rest, []byte("\n"))
		return string(line)
	}
	linkname := func(text string) bool {
		verb, _, operand := strings.Cut(text, " ")
		return operand && (verb == "//go:linkname" || verb == "//go:linknamestd")
	}
	// The file context: build constraints, cgo preambles and linknames.
	var fileContext []string
	links := map[string][]string{}
	lastBlank, scanned := 0, 0
	for _, line := range bytes.SplitAfter(src[:off(file.Package)], []byte("\n")) {
		if !bytes.HasSuffix(line, []byte("\n")) {
			break
		}
		scanned += len(line)
		trimmed := bytes.TrimSpace(bytes.TrimPrefix(line, []byte("\ufeff")))
		if len(trimmed) == 0 {
			lastBlank = scanned
		} else if !bytes.HasPrefix(trimmed, []byte("//")) {
			break
		}
	}
	for _, group := range file.Comments {
		for _, c := range group.List {
			at := off(c.Pos())
			start := bytes.LastIndexByte(src[:at], '\n') + 1
			leading := len(bytes.TrimSpace(bytes.TrimPrefix(src[start:at], []byte("\ufeff")))) == 0
			if (c.Pos() < file.Package && leading && constraint.IsGoBuild(c.Text)) || (at < lastBlank && constraint.IsPlusBuild(c.Text)) {
				fileContext = append(fileContext, "build "+raw(c))
			}
			if fields := strings.Fields(c.Text); leading && linkname(c.Text) && (len(fields) == 2 || len(fields) == 3) {
				links[fields[1]] = append(links[fields[1]], raw(c))
			}
		}
	}
	for _, top := range file.Decls {
		group, ok := top.(*ast.GenDecl)
		if !ok || group.Tok != token.IMPORT {
			continue
		}
		for _, s := range group.Specs {
			spec := s.(*ast.ImportSpec)
			doc := spec.Doc
			if doc == nil && len(group.Specs) == 1 {
				doc = group.Doc
			}
			if spec.Path.Value == `"C"` && doc != nil {
				for _, c := range doc.List {
					fileContext = append(fileContext, "cgo "+raw(c))
				}
			}
		}
	}
	text := func(a, b token.Pos) string { return goStream(src[off(a):off(b)]) }
	scope := func(keyword token.Token, link string, extra []string, docs ...*ast.CommentGroup) string {
		parts := append([]string{keyword.String()}, fileContext...)
		parts = append(parts, links[link]...)
		parts = append(parts, extra...)
		for _, group := range docs {
			if group == nil {
				continue
			}
			for _, c := range group.List {
				if strings.HasPrefix(c.Text, "//go:") && !linkname(c.Text) {
					parts = append(parts, "doc "+raw(c))
				}
			}
		}
		return digest(strings.Join(parts, "\x00"))
	}
	var out []decl
	add := func(kind, name string, at token.Pos, sig, body, context string) {
		out = append(out, decl{Kind: kind, Name: name, Line: fset.PositionFor(at, false).Line, Signature: sig, Body: body, Context: context})
	}
	for _, top := range file.Decls {
		switch node := top.(type) {
		case *ast.FuncDecl:
			kind, name, link := "GoFunc", node.Name.Name, node.Name.Name
			if node.Recv != nil && len(node.Recv.List) > 0 {
				kind, name, link = "GoMethod", baseName(node.Recv.List[0].Type, false)+"."+name, ""
			}
			body := ""
			if node.Body != nil {
				body = text(node.Body.Pos(), node.Body.End())
			}
			add(kind, name, node.Pos(), text(node.Pos(), node.Type.End()), body, scope(token.FUNC, link, nil, node.Doc))
		case *ast.GenDecl:
			var effective *ast.ValueSpec
			for index, spec := range node.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					kind, end := "GoType", s.Name.End()
					if _, ok := s.Type.(*ast.InterfaceType); ok {
						kind = "GoInterface"
					}
					if s.TypeParams != nil {
						end = s.TypeParams.End()
					}
					if s.Assign.IsValid() {
						end = s.Assign + 1
					}
					add(kind, s.Name.Name, s.Pos(), text(s.Pos(), end), text(s.Type.Pos(), s.Type.End()), scope(node.Tok, "", nil, node.Doc, s.Doc))
					st, ok := s.Type.(*ast.StructType)
					if !ok || s.Assign.IsValid() {
						continue
					}
					for _, field := range st.Fields.List {
						if len(field.Names) == 0 {
							if name := baseName(field.Type, true); name != "" {
								add("GoField", s.Name.Name+"."+name, field.Pos(), "", "", "")
							}
						}
						for _, name := range field.Names {
							if name.Name != "_" {
								add("GoField", s.Name.Name+"."+name.Name, name.Pos(), "", "", "")
							}
						}
					}
				case *ast.ValueSpec:
					kind := "GoVar"
					if node.Tok == token.CONST {
						kind = "GoConst"
					}
					if len(s.Values) != 0 {
						effective = s
					}
					var group []string
					grouped := node.Tok == token.CONST && node.Lparen.IsValid()
					known := true
					if grouped {
						if effective == nil || len(effective.Values) != 1 {
							known = false
						} else {
							typed := ""
							if effective.Type != nil {
								typed = text(effective.Type.Pos(), effective.Type.End())
							}
							group = []string{strconv.Itoa(index), typed, text(effective.Values[0].Pos(), effective.Values[0].End())}
						}
					}
					for _, name := range s.Names {
						switch {
						case name.Name == "_":
						case len(s.Names) > 1 || (node.Tok == token.CONST && len(s.Values) == 0):
							add(kind, name.Name, name.Pos(), "", "", "")
						default:
							end, body, context, link := s.End(), "", "", ""
							if len(s.Values) != 0 {
								end = s.Values[0].Pos()
								body = text(s.Values[0].Pos(), s.Values[len(s.Values)-1].End())
							}
							if node.Tok == token.VAR {
								link = name.Name
							}
							if known {
								context = scope(node.Tok, link, group, node.Doc, s.Doc)
							}
							add(kind, name.Name, name.Pos(), text(s.Pos(), end), body, context)
						}
					}
				}
			}
		}
	}
	return out, nil
}

func baseName(expr ast.Expr, field bool) string {
	for {
		switch value := expr.(type) {
		case *ast.Ident:
			return value.Name
		case *ast.StarExpr:
			expr = value.X
		case *ast.IndexExpr:
			expr = value.X
		case *ast.IndexListExpr:
			expr = value.X
		case *ast.SelectorExpr:
			if field {
				return value.Sel.Name
			}
			return ""
		default:
			return ""
		}
	}
}
