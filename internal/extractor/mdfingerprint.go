package extractor

import (
	"bytes"
	"path"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/core"
)

type markdownFingerprintLine struct {
	start int
	end   int // the LF offset, or EOF
}

func (line markdownFingerprintLine) text(src []byte) []byte {
	return bytes.TrimSuffix(src[line.start:line.end], []byte("\r"))
}

func markdownFingerprintLines(relPath string, src []byte) []markdownFingerprintLine {
	if path.Ext(relPath) != ".md" || !utf8.Valid(src) || bytes.HasPrefix(src, []byte("\xef\xbb\xbf")) {
		return nil
	}
	var lines []markdownFingerprintLine
	start := 0
	for i, b := range src {
		switch b {
		case '\r':
			if i+1 == len(src) || src[i+1] != '\n' {
				return nil
			}
		case '\n':
			lines = append(lines, markdownFingerprintLine{start, i})
			start = i + 1
		}
	}
	if start < len(src) {
		lines = append(lines, markdownFingerprintLine{start, len(src)})
	}
	return lines
}

// markdownATXLine distinguishes a document-level ATX heading already found
// by Goldmark from a setext heading, which has no opening hash run.
func markdownATXLine(line []byte) bool {
	if bytes.IndexAny(line, "\v\f") >= 0 {
		return false
	}
	text := bytes.TrimLeft(line, " ")
	if len(line)-len(text) > 3 {
		return false
	}
	rest := bytes.TrimLeft(text, "#")
	level := len(text) - len(rest)
	return level >= 1 && level <= 6 && (len(rest) == 0 || rest[0] == ' ' || rest[0] == '\t')
}

func markdownFingerprints(src []byte, lines []markdownFingerprintLine, nodes []core.SymbolNode) []NodeFingerprint {
	out := make([]NodeFingerprint, len(nodes))
	if lines == nil {
		for i := range out {
			out[i].Withheld = WithheldNoExactNode
		}
		return out
	}
	index := core.NewSourceIndex(src)
	for i, node := range nodes {
		if node.Line < 1 || node.EndLine < node.Line || node.EndLine > len(lines) {
			out[i].Withheld = WithheldNoExactNode
			continue
		}
		span, _ := index.Range(lines[node.Line-1].start, lines[node.EndLine-1].end)
		out[i] = NodeFingerprint{
			Node: &span,
			Signature: encodeTokens([]goToken{
				{kind: "level", text: node.Signature},
				{kind: "text", text: node.Name},
			}),
			Body: markdownBodyFingerprint(src, lines[node.Line:node.EndLine]),
		}
	}
	return out
}

func markdownBodyFingerprint(src []byte, body []markdownFingerprintLine) string {
	blank := func(line markdownFingerprintLine) bool {
		return len(bytes.Trim(line.text(src), " \t")) == 0
	}
	for len(body) > 0 && blank(body[0]) {
		body = body[1:]
	}
	for len(body) > 0 && blank(body[len(body)-1]) {
		body = body[:len(body)-1]
	}
	if len(body) == 0 {
		return ""
	}
	tokens := make([]goToken, len(body))
	for i, line := range body {
		tokens[i] = goToken{kind: "line", text: string(line.text(src))}
	}
	return encodeTokens(tokens)
}
