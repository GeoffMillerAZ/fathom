package extractor

import (
	"bytes"
	"encoding/json"
	"errors"
	"go/parser"
	"go/scanner"
	"go/token"
	"io"
	"path"
	"regexp"
	"strconv"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	toml "github.com/pelletier/go-toml/v2"
	"gopkg.in/yaml.v3"
)

const maxSyntaxPositions = 50

// SyntaxPosition is a grammar or parser position stripped of diagnostic text.
type SyntaxPosition struct {
	Line, Column, EndLine int
	Kind, Expected        string
}

// SyntaxReport holds positions from a parser. A nil slice means no syntax
// check completed. The count includes positions omitted from the sample.
type SyntaxReport struct {
	Positions []SyntaxPosition
	Count     int
}

func cleanSyntax() SyntaxReport { return SyntaxReport{Positions: []SyntaxPosition{}} }

func (r *SyntaxReport) add(p SyntaxPosition) {
	r.Count++
	if len(r.Positions) < maxSyntaxPositions {
		r.Positions = append(r.Positions, p)
	}
}

func (r *SyntaxReport) addError(line, column, endLine int) {
	r.add(SyntaxPosition{Line: line, Column: column, EndLine: endLine, Kind: "error"})
}

// CleanSyntax is the report of a completed syntax check that found nothing.
func CleanSyntax() SyntaxReport { return cleanSyntax() }

// AddError counts one parser error at a position and keeps it while the
// sample has room.
func (r *SyntaxReport) AddError(line, column int) { r.addError(line, column, line) }

// ReadNativeSyntax projects the syntax diagnostics for a native or document
// reader. The original extraction and its diagnostics retain their contract.
func ReadNativeSyntax(e Extractor, dialect, relPath string, src []byte, readErr error) SyntaxReport {
	switch dialect {
	case "openapi", "ansible", "gitlab-ci":
		return gradedYAMLSyntax(dialect, relPath, src)
	}
	switch x := e.(type) {
	case *GoExtractor:
		return goSyntax(src, readErr)
	case *HCLExtractor, *HCLToolsExtractor:
		return hclSyntax(src)
	case *JSONExtractor:
		return jsonSyntax(src)
	case *TOMLExtractor:
		return tomlSyntax(src)
	case *HelmTemplateExtractor, *HelmTemplateYAMLExtractor:
		return SyntaxReport{}
	case *TagsDocExtractor:
		if x.IsDocFile(relPath) {
			return x.doc.documentSyntax(relPath, src)
		}
	default:
		if doc, ok := e.(interface {
			documentSyntax(string, []byte) SyntaxReport
		}); ok {
			return doc.documentSyntax(relPath, src)
		}
	}
	// These native routes read a YAML document even when dispatch or a
	// manifest-specific decoder controls which symbols are returned.
	switch dialect {
	case "kubernetes":
		return yamlSyntaxWith(src, collectionKeyLine)
	case "docker-compose", "github-actions", "helm":
		return yamlSyntax(src)
	default:
		return SyntaxReport{}
	}
}

func goSyntax(src []byte, readErr error) SyntaxReport {
	r := cleanSyntax()
	if readErr == nil {
		return r
	}
	var list scanner.ErrorList
	if !errors.As(readErr, &list) {
		return SyntaxReport{}
	}
	// The incumbent parser limits its diagnostics. Collect the parser's
	// complete list on the failure path without changing the incumbent read.
	fset := token.NewFileSet()
	_, err := parser.ParseFile(fset, "", src, parser.AllErrors)
	if !errors.As(err, &list) {
		return SyntaxReport{}
	}
	file := fset.File(token.Pos(1))
	for _, diagnostic := range list {
		p := file.PositionFor(file.Pos(diagnostic.Pos.Offset), false)
		r.addError(p.Line, p.Column, p.Line)
	}
	return r
}

func hclSyntax(src []byte) SyntaxReport {
	if hclRefusal(src) != "" {
		return SyntaxReport{}
	}
	r := cleanSyntax()
	_, diags := hclsyntax.ParseConfig(src, "", hcl.Pos{Line: 1, Column: 1})
	for _, diagnostic := range diags {
		if diagnostic.Severity != hcl.DiagError {
			continue
		}
		if diagnostic.Subject == nil {
			r.addError(0, 0, 0)
			continue
		}
		p := diagnostic.Subject
		r.addError(p.Start.Line, p.Start.Column, p.End.Line)
	}
	return r
}

func jsonSyntax(src []byte) SyntaxReport {
	if jsonTooDeep(src) {
		return SyntaxReport{}
	}
	r := cleanSyntax()
	if json.Valid(src) {
		return r
	}
	var raw json.RawMessage
	var err *json.SyntaxError
	if !errors.As(json.Unmarshal(src, &raw), &err) {
		return SyntaxReport{}
	}
	offset := max(0, min(int(err.Offset)-1, len(src)))
	line, col := syntaxPoint(src, offset)
	r.addError(line, col, line)
	return r
}

func syntaxPoint(src []byte, offset int) (line, column int) {
	prefix := src[:offset]
	return bytes.Count(prefix, []byte{'\n'}) + 1, offset - bytes.LastIndexByte(prefix, '\n')
}

// YAML's decoder reports a line in its fixed prefix. The rest of the text
// can refer to an authored key and is never carried into the syntax report.
var yamlErrorLine = regexp.MustCompile(`^yaml: line ([0-9]+):`)

func yamlSyntax(src []byte) SyntaxReport { return yamlSyntaxWith(src, nil) }

// yamlSyntaxWith also reports the line refused names in a parsed document, or
// 0 for none.
func yamlSyntaxWith(src []byte, refused func(*yaml.Node) int) SyntaxReport {
	r := cleanSyntax()
	dec := yaml.NewDecoder(bytes.NewReader(src))
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return r
		}
		if err != nil {
			line := 0
			if match := yamlErrorLine.FindStringSubmatch(err.Error()); len(match) > 0 {
				line, _ = strconv.Atoi(match[1])
			}
			r.addError(line, 0, line)
			return r
		}
		if refused == nil {
			continue
		}
		if line := refused(&doc); line != 0 {
			r.addError(line, 0, line)
		}
	}
}

// collectionKeyLine is the first line that uses a mapping or a sequence as a
// key. YAML allows it and the Kubernetes decoder refuses the document. The
// walk does not follow aliases, so each node is seen once.
func collectionKeyLine(node *yaml.Node) int {
	first := 0
	stack := []*yaml.Node{node}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for i, child := range n.Content {
			stack = append(stack, child)
			if n.Kind != yaml.MappingNode || i%2 != 0 {
				continue
			}
			key := child
			if key.Kind == yaml.AliasNode && key.Alias != nil {
				key = key.Alias
			}
			if (key.Kind == yaml.MappingNode || key.Kind == yaml.SequenceNode) && (first == 0 || child.Line < first) {
				first = child.Line
			}
		}
	}
	return first
}

func tomlSyntax(src []byte) SyntaxReport {
	if tomlRefusal(src) != "" {
		return SyntaxReport{}
	}
	r := cleanSyntax()
	var data map[string]any
	if err := toml.Unmarshal(src, &data); err != nil {
		var diagnostic *toml.DecodeError
		if !errors.As(err, &diagnostic) {
			return SyntaxReport{}
		}
		line, column := diagnostic.Position()
		r.addError(line, column, line)
	}
	return r
}

func (x *DocExtractor) documentSyntax(relPath string, src []byte) SyntaxReport {
	format := x.spec.Decode
	if f, ok := x.spec.DecodeFiles[path.Base(relPath)]; ok {
		format = f
	}
	switch format {
	case "yaml":
		if looksTOML(src) {
			if report := tomlSyntax(src); report.Positions != nil && report.Count == 0 {
				return report
			}
		}
		return yamlSyntax(src)
	case "json":
		return jsonSyntax(src)
	case "jsonc":
		stripped, offset := scanJSONC(src)
		if offset < 0 {
			return jsonSyntax(stripped)
		}
		report := cleanSyntax()
		line, column := syntaxPoint(src, offset)
		report.addError(line, column, line)
		return report
	case "toml":
		return tomlSyntax(src)
	default:
		return SyntaxReport{}
	}
}
