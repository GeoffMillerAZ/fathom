// Command lp2-169 prints the literal script calls that mvdan.cc/sh reads in the
// run scripts of the workflows and action files of one tree: a JSON list of
// {path, line, word}. It prints no other script text.
package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
	"mvdan.cc/sh/v3/syntax"
)

type call struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Word string `json:"word"`
}

var expression = regexp.MustCompile(`\$\{\{[^\n]*?\}\}`)

// literal returns a word with no expansion, or "".
func literal(w *syntax.Word) string {
	var out strings.Builder
	for _, part := range w.Parts {
		switch p := part.(type) {
		case *syntax.Lit:
			if strings.ContainsAny(p.Value, "*?[~") {
				return ""
			}
			out.WriteString(p.Value)
		case *syntax.SglQuoted:
			out.WriteString(p.Value)
		case *syntax.DblQuoted:
			for _, q := range p.Parts {
				lit, ok := q.(*syntax.Lit)
				if !ok {
					return ""
				}
				out.WriteString(lit.Value)
			}
		default:
			return ""
		}
	}
	return out.String()
}

func suffixed(word string) bool {
	return slices.Contains([]string{".sh", ".bash", ".py"}, path.Ext(word))
}

// script is the script a simple command runs, or "".
func script(args []*syntax.Word) string {
	for len(args) > 0 && slices.Contains([]string{"exec", "time", "nohup", "command", "env"}, literal(args[0])) {
		args = args[1:]
		for len(args) > 0 && strings.Contains(literal(args[0]), "=") {
			args = args[1:]
		}
	}
	if len(args) == 0 {
		return ""
	}
	name := literal(args[0])
	switch name {
	case "source", ".":
		if len(args) > 1 {
			return literal(args[1])
		}
	case "bash", "sh", "python", "python3":
		for i := 1; i < len(args); i++ {
			arg := literal(args[i])
			switch {
			case strings.HasPrefix(name, "python") && arg == "-m":
				return ""
			case strings.HasPrefix(arg, "-"):
				if strings.Contains(arg, "c") && !strings.HasPrefix(arg, "--") {
					return ""
				}
				if arg == "-o" || arg == "-W" || arg == "-X" || arg == "-euo" || arg == "-eo" {
					i++
				}
			default:
				return arg
			}
		}
	default:
		if strings.HasPrefix(name, "./") || strings.HasPrefix(name, "../") || strings.Contains(name, "/") && suffixed(name) {
			return name
		}
	}
	return ""
}

// runs visits the value of each run key.
func runs(n *yaml.Node, visit func(*yaml.Node)) {
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			if k, v := n.Content[i], n.Content[i+1]; k.Value == "steps" && v.Kind == yaml.SequenceNode {
				for _, step := range v.Content {
					for j := 0; j+1 < len(step.Content); j += 2 {
						if step.Content[j].Value == "run" && step.Content[j+1].Kind == yaml.ScalarNode {
							visit(step.Content[j+1])
						}
					}
				}
			}
		}
	}
	for _, c := range n.Content {
		runs(c, visit)
	}
}

func main() {
	out, unparsed := []call{}, 0
	tree := os.DirFS(os.Args[1])
	err := fs.WalkDir(tree, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		base := path.Base(name)
		action := base == "action.yml" || base == "action.yaml"
		workflow := (path.Ext(base) == ".yml" || path.Ext(base) == ".yaml") && strings.HasSuffix("/"+path.Dir(name), "/.github/workflows")
		if !action && !workflow {
			return nil
		}
		src, err := fs.ReadFile(tree, name)
		if err != nil {
			return err
		}
		var doc yaml.Node
		if yaml.Unmarshal(src, &doc) != nil {
			return nil
		}
		runs(&doc, func(run *yaml.Node) {
			text := expression.ReplaceAllString(run.Value, "$$GHA")
			file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(text), "")
			if err != nil {
				unparsed++
				return
			}
			lines := strings.Split(text, "\n")
			syntax.Walk(file, func(node syntax.Node) bool {
				c, ok := node.(*syntax.CallExpr)
				if !ok {
					return true
				}
				if word := script(c.Args); word != "" {
					at := run.Line
					if run.Style == yaml.LiteralStyle {
						// The line that starts the joined line.
						j := int(c.Pos().Line()) - 1
						for j > 0 && strings.HasSuffix(lines[j-1], `\`) {
							j--
						}
						at += 1 + j
					}
					out = append(out, call{name, at, word})
				}
				return true
			})
		})
		return nil
	})
	if err != nil {
		panic(err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(map[string]any{"calls": out, "unparsed": unparsed}); err != nil {
		panic(err)
	}
}
