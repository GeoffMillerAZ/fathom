package extractor

import (
	"bytes"
	"path"
	"unicode/utf8"

	goldast "github.com/yuin/goldmark/ast"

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

// markdownFingerprints gives each node its exact span and fingerprints, or
// the reason it has none. A nil lines withholds the whole file; withheld,
// from markdownContainerWithheld, withholds single sections of a file that
// holds a heading in a list.
func markdownFingerprints(src []byte, lines []markdownFingerprintLine, nodes []core.SymbolNode, withheld []string) []NodeFingerprint {
	out := make([]NodeFingerprint, len(nodes))
	if lines == nil {
		for i := range out {
			out[i].Withheld = WithheldNoExactNode
		}
		return out
	}
	index := core.NewSourceIndex(src)
	for i, node := range nodes {
		if withheld != nil && withheld[i] != "" {
			out[i].Withheld = withheld[i]
			continue
		}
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

// markdownHeadingContainers reports the 1-based marker lines of the lists that
// hold h, and false when h sits in a block quote or in a list whose position
// goldmark did not record: either withholds the whole file (LX-74f, M7).
func markdownHeadingContainers(h goldast.Node, src []byte) ([]int, bool) {
	var lists []int
	for p := h.Parent(); p != nil && p.Kind() != goldast.KindDocument; p = p.Parent() {
		switch p.Kind() {
		case goldast.KindBlockquote:
			return nil, false
		case goldast.KindList:
			pos := p.Pos()
			if pos < 0 || pos > len(src) {
				return nil, false
			}
			lists = append(lists, 1+bytes.Count(src[:pos], []byte{'\n'}))
		}
	}
	return lists, true
}

// markdownContainerATXLine is markdownATXLine for a heading held in a
// container, whose line begins with the container's marker: the line holds no
// VT or FF byte, and the bytes before the heading's text, less trailing spaces
// and tabs, end in the opening run of one to six '#' that goldmark's ATX parser
// consumed, preceded by a space, a tab or the start of the line. A setext
// heading's text follows its marker or indentation, never a '#' run.
func markdownContainerATXLine(line []byte, text int) bool {
	line = bytes.TrimSuffix(line, []byte("\r"))
	if bytes.IndexAny(line, "\v\f") >= 0 || text < 1 || text > len(line) {
		return false
	}
	before := bytes.TrimRight(line[:text], " \t")
	run := len(before) - len(bytes.TrimRight(before, "#"))
	if run < 1 || run > 6 {
		return false
	}
	rest := before[:len(before)-run]
	return len(rest) == 0 || rest[len(rest)-1] == ' ' || rest[len(rest)-1] == '\t'
}

// markdownContainerWithheld computes the LX-74f cut on the reader's nodes, in
// line order with their extents set: a container heading reads
// "container-heading", a document section whose extent holds the marker line
// of a list that holds a heading reads "no-exact-node", and every other
// section is admitted (""). It returns nil when the file holds no container
// heading, so such a file is read exactly as before.
func markdownContainerWithheld(nodes []core.SymbolNode, containers map[int]bool, lists []int) []string {
	if len(containers) == 0 {
		return nil
	}
	out := make([]string, len(nodes))
	for i, node := range nodes {
		if containers[node.Line] {
			out[i] = WithheldContainerHeading
			continue
		}
		for _, line := range lists {
			if line >= node.Line && line <= node.EndLine {
				out[i] = WithheldNoExactNode
				break
			}
		}
	}
	return out
}
