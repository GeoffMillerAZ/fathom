package extractor

import (
	"bytes"
	"errors"
	"io"
	"path"
	"strings"

	"gopkg.in/yaml.v3"
)

// gradedYAMLSyntax is the syntax check of the dialects graded against libyaml.
// An OpenAPI .json file is read as JSON.
func gradedYAMLSyntax(dialect, relPath string, src []byte) SyntaxReport {
	if dialect == "openapi" && strings.EqualFold(path.Ext(relPath), ".json") {
		return jsonSyntax(src)
	}
	report := yamlSyntax(src)
	if report.Count != 0 && yamlDecoderFalseAlarm(src) {
		return cleanSyntax()
	}
	return report
}

// yamlDecoderFalseAlarm reports that the decoder refused src only for shapes
// libyaml accepts: an escaped slash in a double quoted scalar and a question
// mark inside a plain scalar of a flow collection. It decodes a rewritten copy
// of the same length. Nothing is extracted from the copy.
func yamlDecoderFalseAlarm(src []byte) bool {
	rewritten := rewriteYAMLShapes(src)
	if bytes.Equal(rewritten, src) {
		return false
	}
	dec := yaml.NewDecoder(bytes.NewReader(rewritten))
	for {
		var doc yaml.Node
		if err := dec.Decode(&doc); err != nil {
			return errors.Is(err, io.EOF)
		}
	}
}

// rewriteYAMLShapes is a copy of src with the two shapes rewritten. It follows
// only enough of YAML to know quotes, comments, block scalars and flow depth.
func rewriteYAMLShapes(src []byte) []byte {
	out := bytes.Clone(src)
	at := func(i int) byte {
		if i < 0 || i >= len(src) {
			return '\n'
		}
		return src[i]
	}
	blank := func(i int) bool { return strings.IndexByte(" \t\r\n", at(i)) >= 0 }
	flowMark := func(i int) bool { return strings.IndexByte(",[]{}", at(i)) >= 0 }
	lineEnd := func(i int) int {
		if n := bytes.IndexByte(src[i:], '\n'); n >= 0 {
			return i + n
		}
		return len(src)
	}
	flow, lineStart, plain := 0, 0, false
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '\n':
			lineStart = i + 1
			plain = plain && flow > 0
			continue
		case blank(i):
			continue
		case c == '#' && blank(i-1):
			i, plain = lineEnd(i)-1, false
			continue
		}
		if plain {
			switch {
			case c == ':' && (blank(i+1) || flow > 0 && flowMark(i+1)):
				plain = false
				continue
			case flow == 0:
				continue
			case c == '?':
				out[i] = 'q'
				continue
			case !flowMark(i):
				continue
			}
			plain = false
		}
		switch c {
		case '"', '\'':
			for i++; i < len(src) && src[i] != c; i++ {
				if c == '"' && src[i] == '\\' {
					if at(i+1) == '/' {
						out[i] = '/'
					}
					i++
				}
				if i < len(src) && src[i] == '\n' {
					lineStart = i + 1
				}
			}
		case '[', '{':
			flow++
		case ']', '}':
			flow = max(0, flow-1)
		case ',':
		case '&', '*', '!':
			for !blank(i+1) && (flow == 0 || !flowMark(i+1)) {
				i++
			}
		case '|', '>':
			if flow > 0 {
				continue
			}
			// The block scalar holds every following line indented deeper than
			// the key or dash that opens it.
			indent := 0
			for at(lineStart+indent) == ' ' || at(lineStart+indent) == '-' && at(lineStart+indent+1) == ' ' {
				indent++
			}
			if lineStart+indent == i {
				indent = max(0, indent-2)
			}
			end := lineEnd(i)
			for end < len(src) {
				next, depth := end+1, 0
				for at(next+depth) == ' ' {
					depth++
				}
				if depth <= indent && !blank(next+depth) {
					break
				}
				end = lineEnd(min(next, len(src)))
			}
			i = end - 1
		case '-', '?', ':':
			plain = !blank(i+1) && (c != ':' || flow == 0)
		default:
			plain = true
		}
	}
	return out
}
