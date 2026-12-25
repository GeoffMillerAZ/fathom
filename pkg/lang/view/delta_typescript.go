package view

import (
	pathpkg "path"
	"slices"
	"strings"
	"sync"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func typeScriptDeltaDocument(path, before, after string) bool {
	switch {
	case before == "typescript":
		return after == "typescript" || after == ""
	case after == "typescript":
		return before == ""
	default:
		switch strings.ToLower(pathpkg.Ext(path)) {
		case ".ts", ".tsx", ".mts", ".cts":
			return before == "" && after == ""
		}
		return false
	}
}

// compareTypeScript compares declarations by their token values (LP2-209). A
// side with a syntax error is not compared, since a declaration the parser
// lost would read as removed. The module symbol is the file and a test block
// declares nothing.
func (doc *DeltaDoc) compareTypeScript(before, after lang.Result, src Sources) {
	before = readTypeScriptTokens(doc.Path, src.Before, before)
	after = readTypeScriptTokens(doc.Path, src.After, after)
	switch {
	case before.SyntaxErrorCount != 0 || after.SyntaxErrorCount != 0:
		doc.residual("symbol", "syntax-errors", len(before.Symbols), len(after.Symbols))
	case deltaOwnersDiffer(before, after):
		doc.residual("symbol", "unknown-identity", len(before.Symbols), len(after.Symbols))
	default:
		doc.compare(deltaRead(before, src.Before), deltaRead(after, src.After), src)
	}
}

// deltaTokenReader reads .ts and .tsx. It is built on the first comparison,
// so a read that compares no TypeScript costs nothing.
var deltaTokenReader = sync.OnceValues(func() (*extractor.TSExtractor, error) {
	return extractor.NewTSExtractor("javascript")
})

// readTypeScriptTokens returns result with the fingerprints of its
// declarations read from the tokens of src. A symbol the read does not give
// back has none, so it compares as unknown.
func readTypeScriptTokens(path string, src []byte, result lang.Result) lang.Result {
	result.Symbols = slices.DeleteFunc(slices.Clone(result.Symbols), func(s lang.Symbol) bool {
		return s.Kind == "JSModule" || s.Kind == "JSTest"
	})
	for i := range result.Symbols {
		s := &result.Symbols[i]
		s.BodyFingerprint, s.SignatureFingerprint, s.SignatureShapeFingerprint, s.ContextFingerprint = "", "", "", ""
		s.Node, s.FingerprintWithheld = nil, extractor.WithheldNoExactNode
	}
	e, err := deltaTokenReader()
	if err != nil || len(result.Symbols) == 0 {
		return result
	}
	nodes, out, _, err := e.ExtractDoor("", path, src, extractor.DoorWant{Fingerprints: true, Tokens: true})
	if err != nil || len(out.Fingerprints) != len(nodes) {
		return result
	}
	type at struct {
		kind, name string
		line, end  int
	}
	read := map[at][]extractor.NodeFingerprint{}
	for i, n := range nodes {
		key := at{string(n.Kind), n.Name, n.Line, n.EndLine}
		read[key] = append(read[key], out.Fingerprints[i])
	}
	for i := range result.Symbols {
		s := &result.Symbols[i]
		key := at{s.Kind, s.Name, s.Line, s.EndLine}
		rows := read[key]
		if len(rows) == 0 {
			continue
		}
		fp := rows[0]
		read[key] = rows[1:]
		s.BodyFingerprint, s.SignatureFingerprint, s.ContextFingerprint = fp.Body, fp.Signature, fp.Context
		s.Node, s.FingerprintWithheld = fp.Node, fp.Withheld
	}
	return result
}
