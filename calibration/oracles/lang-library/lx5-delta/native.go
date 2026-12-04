package main

import (
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
)

type nativeName struct{ kind, name, owner string }

type nativeToken struct {
	kind token.Token
	text string
}

type nativeNode struct {
	start, end    int
	exact         bool
	refusal       string
	signature     []nativeToken
	body          []nativeToken
	context       *nativeContext
	implicit      bool
	line, endLine int
}

type nativeSnapshot struct {
	names map[nativeName][]nativeNode
	count int
}

func nativeTokens(src []byte) []nativeToken {
	file := token.NewFileSet().AddFile("", -1, len(src))
	var lex scanner.Scanner
	lex.Init(file, src, nil, 0)
	var all []nativeToken
	for {
		_, t, text := lex.Scan()
		all = append(all, nativeToken{t, text})
		if t == token.EOF {
			break
		}
	}
	var normalized []nativeToken
	for i, current := range all[:len(all)-1] {
		if current.kind == token.SEMICOLON {
			switch all[i+1].kind {
			case token.RPAREN, token.RBRACE, token.EOF:
				continue
			}
			current.text = ""
		}
		normalized = append(normalized, current)
	}
	return normalized
}

func parseNative(src []byte) (nativeSnapshot, error) {
	out := nativeSnapshot{names: map[nativeName][]nativeNode{}}
	if len(src) == 0 {
		return out, nil
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "snapshot.go", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return out, err
	}
	off := fset.File(file.Pos()).Offset
	pkg := file.Name.Name
	contexts := authoredContext(file, src, off)
	read := func(n ast.Node, signatureEnd, bodyStart, bodyEnd token.Pos, scope *nativeContext) nativeNode {
		row := nativeNode{start: off(n.Pos()), end: off(n.End()), exact: true, context: scope}
		row.signature = nativeTokens(src[row.start:off(signatureEnd)])
		if bodyStart.IsValid() && bodyEnd.IsValid() {
			row.body = nativeTokens(src[off(bodyStart):off(bodyEnd)])
		}
		return row
	}
	add := func(id nativeName, row nativeNode) {
		out.names[id] = append(out.names[id], row)
		out.count++
	}
	for _, decl := range file.Decls {
		switch node := decl.(type) {
		case *ast.FuncDecl:
			id := nativeName{"GoFunc", node.Name.Name, pkg}
			if node.Recv != nil && len(node.Recv.List) > 0 {
				base := nativeBaseName(node.Recv.List[0].Type, false)
				id = nativeName{"GoMethod", base + "." + node.Name.Name, base}
			}
			var b, e token.Pos
			if node.Body != nil {
				b, e = node.Body.Pos(), node.Body.End()
			}
			linkName := ""
			if node.Recv == nil {
				linkName = node.Name.Name
			}
			add(id, read(node, node.Type.End(), b, e, contexts.decl(token.FUNC, linkName, -1, nil, node.Doc)))
		case *ast.GenDecl:
			constGroup := node.Tok == token.CONST && node.Lparen.IsValid()
			var effective *ast.ValueSpec
			for index, spec := range node.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					kind := "GoType"
					if _, ok := s.Type.(*ast.InterfaceType); ok {
						kind = "GoInterface"
					}
					end := s.Name.End()
					if s.TypeParams != nil {
						end = s.TypeParams.End()
					}
					if s.Assign.IsValid() {
						end = s.Assign + 1
					}
					add(nativeName{kind, s.Name.Name, pkg}, read(s, end, s.Type.Pos(), s.Type.End(), contexts.decl(node.Tok, "", -1, nil, node.Doc, s.Doc)))
					if st, ok := s.Type.(*ast.StructType); ok && !s.Assign.IsValid() {
						for _, field := range st.Fields.List {
							if len(field.Names) == 0 {
								if name := nativeBaseName(field.Type, true); name != "" {
									add(nativeName{"GoField", s.Name.Name + "." + name, s.Name.Name}, nativeNode{refusal: "no-fingerprint"})
								}
							}
							for _, name := range field.Names {
								if name.Name != "_" {
									add(nativeName{"GoField", s.Name.Name + "." + name.Name, s.Name.Name}, nativeNode{refusal: "no-fingerprint"})
								}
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
					groupIndex := -1
					if constGroup {
						groupIndex = index
					}
					for _, name := range s.Names {
						if name.Name == "_" {
							continue
						}
						id := nativeName{kind, name.Name, pkg}
						switch {
						case len(s.Names) > 1:
							add(id, nativeNode{refusal: "no-fingerprint"})
						case node.Tok == token.CONST && len(s.Values) == 0:
							scope := contexts.decl(node.Tok, "", groupIndex, effective, node.Doc, s.Doc)
							if groupIndex < 0 || scope == nil {
								add(id, nativeNode{refusal: "const-group-context"})
								continue
							}
							row := nativeNode{start: off(s.Pos()), end: off(s.End()), exact: true,
								implicit: true, context: scope,
								line: fset.PositionFor(name.Pos(), false).Line, endLine: fset.PositionFor(s.End(), false).Line}
							add(id, row)
						default:
							end := s.End()
							var b, e token.Pos
							if len(s.Values) != 0 {
								b, e = s.Values[0].Pos(), s.Values[len(s.Values)-1].End()
								end = b
							}
							linkName := ""
							if node.Tok == token.VAR {
								linkName = name.Name
							}
							scope := contexts.decl(node.Tok, linkName, groupIndex, effective, node.Doc, s.Doc)
							add(id, read(s, end, b, e, scope))
						}
					}
				}
			}
		}
	}
	return out, nil
}

func nativeBaseName(expr ast.Expr, field bool) string {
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
		case *ast.ParenExpr:
			if !field {
				return ""
			}
			expr = value.X
		default:
			return ""
		}
	}
}
