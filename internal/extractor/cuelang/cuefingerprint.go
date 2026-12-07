package cuelang

import (
	"bytes"
	"sort"
	"strings"

	"cuelang.org/go/cue/scanner"
	"cuelang.org/go/cue/token"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// cueDocumentOrder keeps authored facts attached to their original symbols,
// including repeated names on a single line and synthesized test symbols.
type cueDocumentOrder struct {
	nodes []core.SymbolNode
	facts []extractor.NodeFingerprint
}

func (s cueDocumentOrder) Len() int { return len(s.nodes) }

func (s cueDocumentOrder) Less(i, j int) bool {
	if s.nodes[i].Line != s.nodes[j].Line {
		return s.nodes[i].Line < s.nodes[j].Line
	}
	return s.nodes[i].Name < s.nodes[j].Name
}

func (s cueDocumentOrder) Swap(i, j int) {
	s.nodes[i], s.nodes[j] = s.nodes[j], s.nodes[i]
	if s.facts != nil {
		s.facts[i], s.facts[j] = s.facts[j], s.facts[i]
	}
}

type cueFingerprintToken struct {
	start, end int
	depth      int // interpolation nesting, with segments outside their expressions
	kind       token.Token
	text       string
}

type cueInterpolation struct {
	parens int
	open   bool
}

func cueFingerprintTokens(relPath string, src []byte) ([]cueFingerprintToken, bool) {
	var lexer scanner.Scanner
	lexer.Init(token.NewFile(relPath, -1, len(src)), src, nil, scanner.ScanComments)
	var out []cueFingerprintToken
	var frames []cueInterpolation
	for {
		pos, kind, lit := lexer.Scan()
		if kind == token.EOF {
			break
		}
		start, end := pos.Offset(), lexer.Offset()
		depth := len(frames)
		if len(frames) != 0 {
			top := &frames[len(frames)-1]
			switch kind {
			case token.LPAREN:
				if top.open {
					top.open = false // included in the preceding literal segment
					continue
				}
				top.parens++
			case token.RPAREN:
				if top.parens != 0 {
					top.parens--
					break
				}
				lit = lexer.ResumeInterpolation()
				depth--
				end, kind = lexer.Offset(), token.STRING
				if strings.HasSuffix(lit, "(") {
					end++
					top.open = true
				} else {
					frames = frames[:len(frames)-1]
				}
			}
		}
		switch kind {
		case token.INTERPOLATION:
			frames = append(frames, cueInterpolation{open: true})
			kind = token.STRING
			end++ // scanner stops immediately before the interpolation's '('
		case token.COMMENT:
			continue
		}
		if kind == token.COMMA && lit == "\n" {
			out = append(out, cueFingerprintToken{start, start, depth, token.COMMA, ","})
			continue
		}
		if start < 0 || start >= end || end > len(src) || kind == token.ILLEGAL {
			return nil, false
		}
		t := cueFingerprintToken{start, end, depth, kind, string(src[start:end])}
		if kind == token.ATTRIBUTE {
			name, _, _ := strings.Cut(t.text, "(")
			if strings.TrimSpace(name) == "@experiment" {
				return nil, false
			}
		}
		out = append(out, t)
	}
	return out, lexer.ErrorCount == 0 && len(frames) == 0
}

func cueFingerprints(relPath string, src []byte, incomplete string, declarations []*cueDecl, count int) []extractor.NodeFingerprint {
	out := make([]extractor.NodeFingerprint, count)
	for i := range out {
		out[i].Withheld = extractor.WithheldNoExactNode
	}
	if incomplete != "" || bytes.HasPrefix(src, []byte("\xef\xbb\xbf")) ||
		bytes.IndexByte(src, '\r') >= 0 || strings.HasSuffix(relPath, "cue.mod/module.cue") {
		return out
	}
	tokens, ok := cueFingerprintTokens(relPath, src)
	if !ok {
		return out
	}
	index := core.NewSourceIndex(src)
	for _, declaration := range declarations {
		if declaration.node < 0 {
			continue
		}
		fp, exact := cueFieldFingerprint(index, tokens, declaration.field.Pos().Offset())
		if exact {
			out[declaration.node] = fp
		}
	}
	return out
}

func cueFieldFingerprint(index core.SourceIndex, tokens []cueFingerprintToken, start int) (extractor.NodeFingerprint, bool) {
	first := sort.Search(len(tokens), func(i int) bool { return tokens[i].start >= start })
	for first < len(tokens) && tokens[first].start == start && tokens[first].end == start {
		first++ // an inserted comma is not an authored field anchor
	}
	if first == len(tokens) || tokens[first].start != start {
		return extractor.NodeFingerprint{}, false
	}
	colon := first
	for colon < len(tokens) && tokens[colon].kind != token.COLON {
		colon++
	}
	if colon == first || colon+1 >= len(tokens) {
		return extractor.NodeFingerprint{}, false
	}
	end := colon + 1
	depth := 0
	for ; end < len(tokens); end++ {
		t := tokens[end]
		if t.depth < tokens[first].depth {
			break
		}
		if t.depth > tokens[first].depth {
			continue
		}
		kind := t.kind
		if depth == 0 && (kind == token.COMMA || cueClosing(kind)) {
			break
		}
		switch kind {
		case token.LPAREN, token.LBRACK, token.LBRACE:
			depth++
		case token.RPAREN, token.RBRACK, token.RBRACE:
			depth--
		}
	}
	if end == colon+1 || depth != 0 {
		return extractor.NodeFingerprint{}, false
	}
	span, ok := index.Range(start, tokens[end-1].end)
	if !ok {
		return extractor.NodeFingerprint{}, false
	}
	return extractor.NodeFingerprint{
		Node:      &span,
		Signature: cueFingerprintValue(tokens[first:colon]),
		Body:      cueFingerprintValue(tokens[colon+1 : end]),
	}, true
}

func cueClosing(kind token.Token) bool {
	return kind == token.RPAREN || kind == token.RBRACK || kind == token.RBRACE
}

func cueFingerprintValue(tokens []cueFingerprintToken) string {
	return extractor.EncodeFingerprintTokens(func(yield func(string, string) bool) {
		for i, t := range tokens {
			if t.kind == token.COMMA && (i+1 == len(tokens) || cueClosing(tokens[i+1].kind)) {
				continue
			}
			if !yield(cueFingerprintClass(t.kind), t.text) {
				return
			}
		}
	})
}

func cueFingerprintClass(kind token.Token) string {
	switch kind {
	case token.INT, token.FLOAT:
		return "number"
	case token.STRING:
		return "string"
	case token.ATTRIBUTE:
		return "attr"
	default:
		if kind == token.IDENT || kind.IsKeyword() || kind == token.IQUO || kind == token.IREM || kind == token.IDIV || kind == token.IMOD {
			return "ident"
		}
		return "punct"
	}
}
