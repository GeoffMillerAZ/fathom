package extractor

// gofingerprint.go — LX-54's exact core for Go: a body and a signature value
// per symbol, each a SHA-256 over the normalized token stream of bytes the
// symbol's own go/ast node spans. Door-only (F15-R2): computed only when the
// standalone door asks, never stored and never on core.SymbolNode.
//
// This is its own v1 scheme on purpose. cluster.NormalizedHash,
// clone.FuncBodyHash and the integrity normalizer erase identifiers, so none
// gives exact identity; a local rename must change a v1 value.

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"go/ast"
	"go/scanner"
	"go/token"
	"iter"
	"slices"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// The closed reasons a Go symbol carries no fingerprint values.
const (
	// WithheldField: a struct field symbol (D2: its container's body value
	// covers it).
	WithheldField = "field"
	// WithheldSharedSpec: the name shares one var or const spec with another
	// name, so no node is the symbol's own.
	WithheldSharedSpec = "shared-spec"
	// WithheldImplicitRepeat: a const spec with no values of its own repeats
	// the previous spec's expression implicitly.
	WithheldImplicitRepeat = "implicit-repeat"
	// WithheldNoExactNode: the exact node is unavailable or the Python
	// declaration is outside the admitted shapes.
	WithheldNoExactNode = "no-exact-node"
	// WithheldContainerHeading: a Markdown heading held in a list, so its
	// section is not a document section (LX-74f). The delta reads a side
	// with one such section and one exact section in part.
	WithheldContainerHeading = "container-heading"
	// WithheldUnreadShell: a shell function holds a construct the Bash token
	// reader does not follow.
	WithheldUnreadShell = "unread-shell-construct"
)

// fingerprintPrefix names the scheme and digest of every value.
const fingerprintPrefix = "v1:sha256:"

// NodeFingerprint is the door-only exact-node fact for one extracted node,
// indexed like the nodes (the CallLines pattern), one struct per node
// (F15-R3). Body and Signature are absent ("") when there is no such region
// or no token in it; an absent value is never equality. Node is the byte
// range of the symbol's own syntax node over the raw bytes, so a //line
// directive does not move it. Context independently hashes admitted authored
// context. Withheld describes the absent body and signature values.
type NodeFingerprint struct {
	Body           string
	BodyTokenCount int // normalized body tokens, zero when Body is absent
	Signature      string
	// SignatureShape is Signature with the declared name masked (LP2-45c).
	// It is "" when the signature holds a string or number literal.
	SignatureShape string
	Context        string
	Node           *core.SourceRange
	Withheld       string
	// SelfContained is set for a JavaScript declaration that reads no name its
	// file or an enclosing function binds.
	SelfContained bool
}

// FingerprintExtractor is the standalone door's optional exact-node read: the
// nodes, their call lines and their fingerprints, all indexed by node.
type FingerprintExtractor interface {
	ExtractFingerprints(service, relPath string, src []byte) ([]core.SymbolNode, []CallLines, []NodeFingerprint, string, error)
}

// ExtractFingerprints is ExtractCallLines plus each node's fingerprint fact.
func (g *GoExtractor) ExtractFingerprints(service, relPath string, src []byte) ([]core.SymbolNode, []CallLines, []NodeFingerprint, string, error) {
	nodes, out, why, err := g.ExtractDoor(service, relPath, src, DoorWant{CallLines: true, Fingerprints: true})
	return nodes, out.CallLines, out.Fingerprints, why, err
}

// goFingerprinter computes facts from one parse of one file's bytes.
type goFingerprinter struct {
	src     []byte
	file    *token.File
	index   core.SourceIndex
	context goFingerprintContext
}

func newGoFingerprinter(fset *token.FileSet, f *ast.File, src []byte) *goFingerprinter {
	g := &goFingerprinter{src: src, file: fset.File(f.Pos()), index: core.NewSourceIndex(src)}
	g.context = g.readContext(f)
	return g
}

// offset is the raw byte offset of pos; File.Offset ignores //line.
func (g *goFingerprinter) offset(pos token.Pos) int { return g.file.Offset(pos) }

func (g *goFingerprinter) node(from, to token.Pos) *core.SourceRange {
	r, ok := g.index.Range(g.offset(from), g.offset(to))
	if !ok {
		return nil
	}
	return &r
}

// tokens reads the normalized stream between from and to, nil on a scan error.
func (g *goFingerprinter) tokens(from, to token.Pos) []goToken {
	start, end := g.offset(from), g.offset(to)
	if start < 0 || end < start || end > len(g.src) {
		return nil
	}
	toks, ok := scanGoTokens(g.src[start:end])
	if !ok {
		return nil
	}
	return toks
}

func (g *goFingerprinter) value(from, to token.Pos) string {
	toks := g.tokens(from, to)
	if len(toks) == 0 {
		return ""
	}
	return encodeTokens(toks)
}

// shape is the signature between from and to with the name token at name masked.
func (g *goFingerprinter) shape(from, to, name token.Pos) string {
	a, b := g.offset(from), g.offset(to)
	if a < 0 || b > len(g.src) || a >= b {
		return ""
	}
	toks, at, ok := scanGoTokensAt(g.src[a:b], g.offset(name)-a)
	if !ok {
		return ""
	}
	return maskDeclaredName(toks, at, goLiteral)
}

func goLiteral(t goToken) bool {
	switch t.kind {
	case token.INT.String(), token.FLOAT.String(), token.IMAG.String(), token.CHAR.String(), token.STRING.String():
		return true
	}
	return false
}

// maskDeclaredName hashes toks under its own domain, with the one token at
// index at replaced by a fixed mark. It is "" when at names no token or any
// token is a literal, so no digest covers a withheld scalar.
func maskDeclaredName(toks []goToken, at int, literal func(goToken) bool) string {
	if at < 0 || at >= len(toks) || slices.ContainsFunc(toks, literal) {
		return ""
	}
	masked := append([]goToken{{kind: "signature-shape-v1"}}, toks...)
	masked[at+1] = goToken{kind: "declared-name"}
	return encodeTokens(masked)
}

// setBody hashes and counts the same normalized stream.
func (g *goFingerprinter) setBody(fp *NodeFingerprint, from, to token.Pos) {
	toks := g.tokens(from, to)
	if len(toks) > 0 {
		fp.Body = encodeTokens(toks)
		fp.BodyTokenCount = len(toks)
	}
}

func (g *goFingerprinter) withheld(why string) NodeFingerprint {
	return NodeFingerprint{Withheld: why}
}

// funcFact: the signature runs from the func keyword through the end of the
// function type (receiver and name included); the body is the body block.
func (g *goFingerprinter) funcFact(fn *ast.FuncDecl) NodeFingerprint {
	fp := NodeFingerprint{
		Signature: g.value(fn.Pos(), fn.Type.End()),
		Node:      g.node(fn.Pos(), fn.End()),
	}
	fp.SignatureShape = g.shape(fn.Pos(), fn.Type.End(), fn.Name.Pos())
	if fn.Body != nil {
		g.setBody(&fp, fn.Body.Lbrace, fn.Body.End())
	}
	return g.complete(fp)
}

// typeFact: the signature is the name through type parameters and an alias
// =; the body is the whole type expression, struct fields included (D2).
func (g *goFingerprinter) typeFact(ts *ast.TypeSpec) NodeFingerprint {
	sigEnd := ts.Name.End()
	if ts.TypeParams != nil {
		sigEnd = ts.TypeParams.End()
	}
	if ts.Assign.IsValid() {
		sigEnd = ts.Assign + 1
	}
	fp := NodeFingerprint{
		Signature: g.value(ts.Pos(), sigEnd),
		Node:      g.node(ts.Pos(), ts.End()),
	}
	fp.SignatureShape = g.shape(ts.Pos(), sigEnd, ts.Name.Pos())
	g.setBody(&fp, ts.Type.Pos(), ts.Type.End())
	return g.complete(fp)
}

// valueFact: a var or const spec with one name. With values, the signature
// runs from the spec start to the first value and the body is the value; a
// var without values has the whole spec as signature and no body.
func (g *goFingerprinter) valueFact(tok token.Token, vs *ast.ValueSpec) NodeFingerprint {
	switch {
	case len(vs.Names) != 1:
		return g.withheld(WithheldSharedSpec)
	case len(vs.Values) == 0 && tok == token.CONST:
		return g.withheld(WithheldImplicitRepeat)
	case len(vs.Values) == 0:
		return g.complete(NodeFingerprint{
			Signature: g.value(vs.Pos(), vs.End()),
			Node:      g.node(vs.Pos(), vs.End()),
		})
	}
	first, last := vs.Values[0], vs.Values[len(vs.Values)-1]
	fp := NodeFingerprint{
		Signature: g.value(vs.Pos(), first.Pos()),
		Node:      g.node(vs.Pos(), vs.End()),
	}
	g.setBody(&fp, first.Pos(), last.End())
	return g.complete(fp)
}

// complete withholds a fact whose node or every value is missing: the
// engine had no exact node for it.
func (g *goFingerprinter) complete(fp NodeFingerprint) NodeFingerprint {
	if fp.Node == nil || (fp.Body == "" && fp.Signature == "") {
		return g.withheld(WithheldNoExactNode)
	}
	return fp
}

// goToken is one normalized token: its kind (token.Token.String()) and its
// text as the scanner returns it.
type goToken struct{ kind, text string }

// scanGoTokens scans span with a fresh scanner, comments off. Every
// separator, explicit or automatic, reads (";", ""), and a separator followed
// by ), } or the end of the span is dropped. ok is false on a scan error.
func scanGoTokens(span []byte) ([]goToken, bool) {
	toks, _, ok := scanGoTokensAt(span, -1)
	return toks, ok
}

// scanGoTokensAt is scanGoTokens that also returns the index of the token at
// byte offset mark, -1 when none starts there.
func scanGoTokensAt(span []byte, mark int) ([]goToken, int, bool) {
	at := -1
	fset := token.NewFileSet()
	file := fset.AddFile("", -1, len(span))
	var s scanner.Scanner
	failed := false
	s.Init(file, span, func(token.Position, string) { failed = true }, 0)
	var toks []goToken
	pending := 0 // separators read and not yet kept
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON {
			pending++
			continue
		}
		// Only the separator directly before ) or } is dropped; any earlier
		// one in a run (an empty statement) is followed by a separator.
		keep := pending
		if keep > 0 && (tok == token.RPAREN || tok == token.RBRACE) {
			keep--
		}
		for ; keep > 0; keep-- {
			toks = append(toks, goToken{token.SEMICOLON.String(), ""})
		}
		pending = 0
		if file.Offset(pos) == mark {
			at = len(toks)
		}
		toks = append(toks, goToken{tok.String(), lit})
	}
	// Separators at the end of the span: the last is dropped, and any before
	// it is followed by a separator.
	for ; pending > 1; pending-- {
		toks = append(toks, goToken{token.SEMICOLON.String(), ""})
	}
	return toks, at, !failed
}

func encodeTokens(toks []goToken) string {
	return EncodeFingerprintTokens(func(yield func(string, string) bool) {
		for _, t := range toks {
			if !yield(t.kind, t.text) {
				return
			}
		}
	})
}

// EncodeFingerprintTokens makes a v1 value from canonical (kind, text)
// tokens, with lengths framing each part before hashing the stream.
func EncodeFingerprintTokens(toks iter.Seq2[string, string]) string {
	var buf bytes.Buffer
	var n [binary.MaxVarintLen64]byte
	for kind, text := range toks {
		buf.Write(n[:binary.PutUvarint(n[:], uint64(len(kind)))])
		buf.WriteString(kind)
		buf.Write(n[:binary.PutUvarint(n[:], uint64(len(text)))])
		buf.WriteString(text)
	}
	sum := sha256.Sum256(buf.Bytes())
	return fingerprintPrefix + hex.EncodeToString(sum[:])
}
