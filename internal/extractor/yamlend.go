package extractor

import (
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// yamlValueEnd returns the last line of the text of a scalar or a flow collection, which yaml.v3 does not give. It
// returns 0 when the node says nothing more than its start line: a block collection ends with its last child. column
// is that of the key or the dash that holds the node, and a line indented past it continues a block or plain scalar.
// Inside a flow collection a plain scalar ends at the next indicator instead.
func yamlValueEnd(r *yamlRanger, n *yaml.Node, column int, inFlow bool) int {
	flow := n.Style&yaml.FlowStyle != 0 && (n.Kind == yaml.MappingNode || n.Kind == yaml.SequenceNode)
	if !flow && (n.Kind != yaml.ScalarNode || n.Value == "" && n.Style&^yaml.TaggedStyle == 0) {
		return 0
	}
	at, ok := r.offset(n.Line, n.Column)
	if !ok {
		return 0
	}
	switch {
	case flow || n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0:
		return r.closingLine(yamlSkipProperties(r.src, at))
	case n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0:
		return r.blockEnd(yamlSkipProperties(r.src, at), column)
	case inFlow:
		return r.flowPlainEnd(yamlSkipProperties(r.src, at))
	}
	end := n.Line
	for i := n.Line; i < len(r.starts); i++ {
		indent, text := r.lineAt(i)
		if text == "" {
			continue
		}
		if indent < column || strings.HasPrefix(text, "#") {
			break
		}
		end = i + 1
	}
	return end
}

// yamlSkipProperties steps over the anchor, the tag, the comments and the breaks before a node's own text.
func yamlSkipProperties(src []byte, i int) int {
	for i < len(src) {
		switch c := src[i]; {
		case c == '&' || c == '!':
			for i < len(src) && src[i] != ' ' && src[i] != '\t' && yamlBreak(src, i) == 0 {
				i++
			}
		case c == '#':
			for i < len(src) && yamlBreak(src, i) == 0 {
				i++
			}
		case c == ' ' || c == '\t':
			i++
		case yamlBreak(src, i) > 0:
			i += yamlBreak(src, i)
		default:
			return i
		}
	}
	return i
}

// lineAt returns the indentation and the trimmed text of the line at index i.
func (r *yamlRanger) lineAt(i int) (int, string) {
	end := r.starts[i]
	for end < len(r.src) && yamlBreak(r.src, end) == 0 {
		end++
	}
	line := string(r.src[r.starts[i]:end])
	return len(line) - len(strings.TrimLeft(line, " ")), strings.TrimSpace(line)
}

// closingLine returns the line on which the quoted scalar or flow collection opening at i closes, or 0. A quote or
// a comment mark opens one only where a token can start: inside a plain scalar it is text.
func (r *yamlRanger) closingLine(i int) int {
	depth, quote, previous, spaced := 0, byte(0), byte('['), true
	for line := r.lineOf(i); i < len(r.src); {
		if size := yamlBreak(r.src, i); size > 0 {
			i, line, spaced = i+size, line+1, true
			continue
		}
		c := r.src[i]
		switch {
		case quote != 0:
			switch {
			case quote == '"' && c == '\\' && yamlBreak(r.src, i+1) == 0:
				i++
			case c == quote && quote == '\'' && i+1 < len(r.src) && r.src[i+1] == '\'':
				i++
			case c == quote:
				quote, previous, spaced = 0, c, false
				if depth == 0 {
					return line
				}
			}
		case c == ' ' || c == '\t':
			spaced = true
		case c == '#' && spaced:
			for i < len(r.src) && yamlBreak(r.src, i) == 0 {
				i++
			}
			continue
		default:
			switch {
			case (c == '"' || c == '\'') && strings.IndexByte("[{,:", previous) >= 0:
				quote = c
			case c == '[' || c == '{':
				depth++
			case c == ']' || c == '}':
				if depth--; depth == 0 {
					return line
				}
			}
			previous, spaced = c, false
		}
		i++
	}
	return 0
}

// flowPlainEnd returns the last line of text of the plain scalar that starts at i inside a flow collection.
func (r *yamlRanger) flowPlainEnd(i int) int {
	line := r.lineOf(i)
	end, spaced := line, false
	for i < len(r.src) {
		if size := yamlBreak(r.src, i); size > 0 {
			i, line, spaced = i+size, line+1, true
			continue
		}
		switch c := r.src[i]; {
		case c == ' ' || c == '\t':
			spaced = true
		case strings.IndexByte(",[]{}", c) >= 0 || c == '#' && spaced:
			return end
		case c == ':' && (i+1 == len(r.src) || yamlBreak(r.src, i+1) > 0 || strings.IndexByte(" \t,[]{}", r.src[i+1]) >= 0):
			return end
		default:
			end, spaced = line, false
		}
		i++
	}
	return end
}

// lineOf returns the one-based line that holds byte offset i.
func (r *yamlRanger) lineOf(i int) int {
	return sort.Search(len(r.starts), func(n int) bool { return r.starts[n] > i })
}

// blockEnd returns the last line of text of the literal or folded scalar whose header is at i.
func (r *yamlRanger) blockEnd(i, column int) int {
	header := r.lineOf(i)
	content := column // the least indentation of the text
	detect := true    // no indicator: the first line of text sets the indentation
	for i++; i < len(r.src) && strings.IndexByte("+-123456789", r.src[i]) >= 0; i++ {
		if d := r.src[i]; d >= '1' && d <= '9' {
			content, detect = max(column-1, 0)+int(d-'0'), false
		}
	}
	end := header
	for n := header; n < len(r.starts); n++ {
		indent, text := r.lineAt(n)
		if text == "" {
			continue
		}
		if indent < content {
			break
		}
		if detect {
			content, detect = indent, false
		}
		end = n + 1
	}
	return end
}
