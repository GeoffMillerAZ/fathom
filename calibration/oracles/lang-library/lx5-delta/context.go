package main

import (
	"bytes"
	"go/ast"
	"go/build/constraint"
	"go/token"
	"slices"
	"strings"
)

type nativeContext struct {
	keyword   token.Token
	index     int
	typeExpr  []nativeToken
	valueExpr []nativeToken
	file      nativeFileContext
	doc       []string
	link      []string
}

type nativeFileContext struct {
	build, cgo []string
}

func equivalentContext(a, b *nativeContext) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.keyword == b.keyword && a.index == b.index &&
		slices.Equal(a.typeExpr, b.typeExpr) && slices.Equal(a.valueExpr, b.valueExpr) &&
		slices.Equal(a.file.build, b.file.build) && slices.Equal(a.file.cgo, b.file.cgo) &&
		slices.Equal(a.doc, b.doc) && slices.Equal(a.link, b.link)
}

type nativeContextReader struct {
	source []byte
	offset func(token.Pos) int
	file   nativeFileContext
	links  map[string][]string
}

func authoredContext(file *ast.File, src []byte, offset func(token.Pos) int) nativeContextReader {
	out := nativeContextReader{source: src, offset: offset, links: map[string][]string{}}
	header := src[:offset(file.Package)]
	lastBlank := 0
	if bytes.HasPrefix(header, []byte{0xef, 0xbb, 0xbf}) {
		lastBlank = 3
	}
	scanned := lastBlank
	for rest := header[scanned:]; ; {
		line, tail, ok := bytes.Cut(rest, []byte("\n"))
		if !ok {
			break
		}
		scanned += len(line) + 1
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			lastBlank = scanned
		} else if !bytes.HasPrefix(line, []byte("//")) {
			break
		}
		rest = tail
	}
	for _, group := range file.Comments {
		for _, c := range group.List {
			at := offset(c.Pos())
			physicalLine := bytes.LastIndexByte(src[:at], '\n') + 1
			prefix := src[physicalLine:at]
			if physicalLine == 0 {
				prefix = bytes.TrimPrefix(prefix, []byte{0xef, 0xbb, 0xbf})
			}
			leading := len(bytes.TrimSpace(prefix)) == 0
			if (c.Pos() < file.Package && leading && constraint.IsGoBuild(c.Text)) ||
				(at < lastBlank && constraint.IsPlusBuild(c.Text)) {
				out.file.build = append(out.file.build, out.raw(c))
			}
			if !leading || !nativeLinkDirective(c.Text) {
				continue
			}
			fields := strings.Fields(c.Text)
			if (len(fields) == 2 || len(fields) == 3) && token.IsIdentifier(fields[1]) {
				out.links[fields[1]] = append(out.links[fields[1]], out.raw(c))
			}
		}
	}
	for _, top := range file.Decls {
		group, ok := top.(*ast.GenDecl)
		if !ok || group.Tok != token.IMPORT {
			continue
		}
		for _, decl := range group.Specs {
			spec := decl.(*ast.ImportSpec)
			if spec.Path.Value != `"C"` {
				continue
			}
			doc := spec.Doc
			if doc == nil && len(group.Specs) == 1 {
				doc = group.Doc
			}
			if doc != nil {
				for _, item := range doc.List {
					out.file.cgo = append(out.file.cgo, out.raw(item))
				}
			}
		}
	}
	return out
}

func (r nativeContextReader) raw(c *ast.Comment) string {
	raw := r.source[r.offset(c.Pos()):]
	if strings.HasPrefix(c.Text, "/*") {
		prefix, _, found := bytes.Cut(raw[2:], []byte("*/"))
		if found {
			return string(raw[:len(prefix)+4])
		}
	}
	prefix, _, _ := bytes.Cut(raw, []byte("\n"))
	return string(prefix)
}

func nativeLinkDirective(text string) bool {
	verb, _, hasOperand := strings.Cut(text, " ")
	return hasOperand && (verb == "//go:linkname" || verb == "//go:linknamestd")
}

func (r nativeContextReader) decl(keyword token.Token, name string, index int, effective *ast.ValueSpec,
	docs ...*ast.CommentGroup) *nativeContext {
	result := &nativeContext{keyword: keyword, index: index, file: r.file, link: r.links[name]}
	if index >= 0 {
		if effective == nil || len(effective.Values) != 1 {
			return nil
		}
		read := func(expr ast.Expr) []nativeToken {
			return nativeTokens(r.source[r.offset(expr.Pos()):r.offset(expr.End())])
		}
		if effective.Type != nil {
			result.typeExpr = read(effective.Type)
		}
		result.valueExpr = read(effective.Values[0])
	}
	for _, group := range docs {
		if group != nil {
			for _, c := range group.List {
				if strings.HasPrefix(c.Text, "//go:") && !nativeLinkDirective(c.Text) {
					result.doc = append(result.doc, r.raw(c))
				}
			}
		}
	}
	return result
}
