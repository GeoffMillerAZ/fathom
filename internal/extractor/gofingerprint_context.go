package extractor

import (
	"bytes"
	"go/ast"
	"go/build/constraint"
	"go/token"
	"strconv"
	"strings"
)

// goFingerprintContext holds the authored inputs common to Go declarations
// and the written operands of file-wide linkname directives.
type goFingerprintContext struct {
	file     string
	linkname map[string][]goToken
}

type goContextSite struct {
	keyword   token.Token
	linkName  string
	outerDoc  *ast.CommentGroup
	innerDoc  *ast.CommentGroup
	constSpec *goConstContext
}

type goConstContext struct {
	index     int
	effective *ast.ValueSpec
}

func (g *goFingerprinter) withContext(fp NodeFingerprint, site goContextSite) NodeFingerprint {
	if fp.Node == nil && (fp.Withheld != WithheldImplicitRepeat || site.constSpec == nil) {
		return fp
	}
	parts := []goToken{{"domain", "go-fingerprint-context-v1"}, {"keyword", site.keyword.String()}}
	if c := site.constSpec; c != nil {
		// A repeat has no own RHS. Use the nearest preceding explicit
		// ConstSpec, including the optional type that Go repeats with it.
		if c.effective == nil || len(c.effective.Values) != 1 {
			return fp
		}
		parts = append(parts, goToken{"const-index", strconv.Itoa(c.index)})
		if c.effective.Type != nil {
			var ok bool
			parts, ok = g.appendContextExpression(parts, "const-type", c.effective.Type)
			if !ok {
				return fp
			}
		}
		var ok bool
		parts, ok = g.appendContextExpression(parts, "const-value", c.effective.Values[0])
		if !ok {
			return fp
		}
	}
	if g.context.file != "" {
		parts = append(parts, goToken{"file-context", g.context.file})
	}
	for _, doc := range []*ast.CommentGroup{site.outerDoc, site.innerDoc} {
		if doc == nil {
			continue
		}
		for _, c := range doc.List {
			if strings.HasPrefix(c.Text, "//go:") && !goLinknameComment(c.Text) {
				parts = append(parts, goToken{"directive", g.writtenComment(c)})
			}
		}
	}
	parts = append(parts, g.context.linkname[site.linkName]...)
	fp.Context = encodeTokens(parts)
	return fp
}

func (g *goFingerprinter) appendContextExpression(parts []goToken, label string, expr ast.Expr) ([]goToken, bool) {
	tokens, ok := scanGoTokens(g.src[g.offset(expr.Pos()):g.offset(expr.End())])
	if !ok || len(tokens) == 0 {
		return nil, false
	}
	parts = append(parts, goToken{label, ""})
	return append(parts, tokens...), true
}

func (g *goFingerprinter) readContext(f *ast.File) goFingerprintContext {
	var out goFingerprintContext
	var file []goToken
	legacyEnd := goLegacyBuildHeaderEnd(g.src[:g.offset(f.Package)])
	for _, group := range f.Comments {
		for _, c := range group.List {
			beforePackage := c.Pos() < f.Package
			switch {
			case beforePackage && constraint.IsGoBuild(c.Text) && g.commentStartsLine(c):
				file = append(file, goToken{"build", g.writtenComment(c)})
			case beforePackage && g.offset(c.Pos()) < legacyEnd && constraint.IsPlusBuild(c.Text):
				file = append(file, goToken{"build", g.writtenComment(c)})
			case goLinknameComment(c.Text) && g.commentStartsLine(c):
				words := strings.Fields(c.Text)
				if len(words) >= 2 && len(words) <= 3 && token.IsIdentifier(words[1]) {
					if out.linkname == nil {
						out.linkname = make(map[string][]goToken)
					}
					out.linkname[words[1]] = append(out.linkname[words[1]], goToken{"linkname", g.writtenComment(c)})
				}
			}
		}
	}
	for _, decl := range f.Decls {
		d, ok := decl.(*ast.GenDecl)
		if !ok || d.Tok != token.IMPORT {
			continue
		}
		for _, spec := range d.Specs {
			s, ok := spec.(*ast.ImportSpec)
			if !ok || s.Path.Value != `"C"` {
				continue
			}
			preamble := s.Doc
			if preamble == nil && len(d.Specs) == 1 {
				preamble = d.Doc
			}
			if preamble != nil {
				for _, c := range preamble.List {
					file = append(file, goToken{"cgo-preamble", g.writtenComment(c)})
				}
			}
		}
	}
	if len(file) > 0 {
		out.file = encodeTokens(file)
	}
	return out
}

func goLinknameComment(text string) bool {
	return strings.HasPrefix(text, "//go:linkname ") || strings.HasPrefix(text, "//go:linknamestd ")
}

// goLegacyBuildHeaderEnd is the end of the last blank separator in the
// leading line-comment prologue, where go/build admits legacy +build lines.
func goLegacyBuildHeaderEnd(header []byte) int {
	pos, end := 0, 0
	if bytes.HasPrefix(header, []byte{0xef, 0xbb, 0xbf}) {
		pos = 3
		header = header[3:]
	}
	for line := range bytes.SplitAfterSeq(header, []byte("\n")) {
		if !bytes.HasSuffix(line, []byte("\n")) {
			break
		}
		pos += len(line)
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			end = pos
		} else if !bytes.HasPrefix(line, []byte("//")) {
			break
		}
	}
	return end
}

func (g *goFingerprinter) commentStartsLine(c *ast.Comment) bool {
	before := g.src[:g.offset(c.Pos())]
	start := bytes.LastIndexByte(before, '\n') + 1
	linePrefix := before[start:]
	if start == 0 {
		linePrefix = bytes.TrimPrefix(linePrefix, []byte{0xef, 0xbb, 0xbf})
	}
	return len(bytes.TrimSpace(linePrefix)) == 0
}

// Go's AST removes carriage returns from comment text. Read the original
// comment extent so context remains a digest of the authored bytes.
func (g *goFingerprinter) writtenComment(c *ast.Comment) string {
	src := g.src[g.offset(c.Pos()):]
	if bytes.HasPrefix(src, []byte("/*")) {
		if end := bytes.Index(src[2:], []byte("*/")); end >= 0 {
			return string(src[:end+4])
		}
	}
	if end := bytes.IndexByte(src, '\n'); end >= 0 {
		return string(src[:end])
	}
	return string(src)
}
