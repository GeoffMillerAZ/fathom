package view

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"gopkg.in/yaml.v3"
)

// ReviewWritten is one attribute as the resource reader returned it, with its
// span: 1-based lines and character columns, the end exclusive.
type ReviewWritten struct {
	Path  string
	Value any
	Refs  []string
	// Withheld is a value that comes from elsewhere, such as the default of a
	// sensitive variable, and was not returned. The written text cannot tell
	// whether it changed.
	Withheld                             bool
	StartLine, StartCol, EndLine, EndCol int
}

// Mark sets the marks of the resource from the attributes of one file, so
// review can tell that a written value changed without carrying the value.
func (r *ReviewResource) Mark(file string, src []byte, written []ReviewWritten) {
	r.Marks = reviewValueMarks(file, src, written)
}

// reviewValueMarks digests each attribute's value and references, or its
// written text where the reader gives no value. A path that repeats holds the
// marks of all its attributes in order. An empty mark is a path that could not
// be compared.
func reviewValueMarks(file string, src []byte, written []ReviewWritten) map[string]string {
	lines := strings.SplitAfter(string(src), "\n")
	hcl := slices.Contains([]string{".tf", ".tofu"}, path.Ext(file))
	marks := map[string]string{}
	for _, w := range written {
		var content []byte
		var err error
		if w.Withheld {
			// Left uncompared.
		} else if w.Value != nil {
			content, err = json.Marshal([]any{w.Value, w.Refs})
		} else if text, ok := reviewSpanText(lines, w); ok {
			if hcl {
				text = reviewHCLText(text)
			} else {
				text = reviewYAMLText(text, w.StartCol)
			}
			content, err = json.Marshal([]any{text, w.Refs})
		}
		before, seen := marks[w.Path]
		switch {
		case content == nil || err != nil || seen && before == "":
			marks[w.Path] = ""
		default:
			sum := sha256.Sum256(content)
			marks[w.Path] = before + hex.EncodeToString(sum[:])
		}
	}
	return marks
}

func reviewSpanText(lines []string, w ReviewWritten) (string, bool) {
	if w.StartLine < 1 || w.EndLine < w.StartLine || w.EndLine > len(lines) || w.StartCol < 1 || w.EndCol < 1 {
		return "", false
	}
	// column is the byte offset of a character column in a line.
	column := func(line string, col int) int {
		n := 1
		for i := range line {
			if n == col {
				return i
			}
			n++
		}
		return len(line)
	}
	var b strings.Builder
	for n := w.StartLine; n <= w.EndLine; n++ {
		line := lines[n-1]
		from, to := 0, len(line)
		if n == w.StartLine {
			from = column(line, w.StartCol)
		}
		if n == w.EndLine {
			to = column(line, w.EndCol)
		}
		if from > to {
			return "", false
		}
		b.WriteString(line[from:to])
	}
	return b.String(), true
}

// reviewHCLText is the tokens of a Terraform span without comments, newlines
// and spacing.
func reviewHCLText(text string) string {
	tokens, _ := hclsyntax.LexConfig([]byte(text), "", hcl.InitialPos)
	var b strings.Builder
	for _, t := range tokens {
		if t.Type == hclsyntax.TokenComment {
			// A line comment token holds its newline.
			continue
		}
		if t.Type != hclsyntax.TokenNewline && t.Type != hclsyntax.TokenEOF {
			b.Write(t.Bytes)
			b.WriteByte(0)
		}
	}
	return b.String()
}

// reviewYAMLText is a YAML or JSON span without quoting, comments, layout and
// key order. A span that does not parse alone, such as one with an alias, keeps
// its text with whitespace runs collapsed.
func reviewYAMLText(text string, col int) string {
	var doc yaml.Node
	if yaml.Unmarshal([]byte(strings.Repeat(" ", col-1)+text), &doc) != nil || len(doc.Content) == 0 {
		return strings.Join(strings.Fields(text), " ")
	}
	return reviewYAMLNode(doc.Content[0])
}

func reviewYAMLNode(n *yaml.Node) string {
	parts := make([]string, 0, len(n.Content))
	for _, child := range n.Content {
		parts = append(parts, reviewYAMLNode(child))
	}
	if n.Kind == yaml.MappingNode {
		pairs := make([]string, 0, len(parts)/2)
		for i := 0; i+1 < len(parts); i += 2 {
			pairs = append(pairs, parts[i]+":"+parts[i+1])
		}
		slices.Sort(pairs)
		parts = pairs
	}
	encoded, _ := json.Marshal([]any{n.Kind, n.ShortTag(), n.Value, parts})
	return string(encoded)
}
