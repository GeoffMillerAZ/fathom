package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

type span struct {
	Type  string `json:"type"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}
type row struct {
	Path         string   `json:"path"`
	Dialect      string   `json:"dialect"`
	Issues       []span   `json:"issues"`
	Bodies       []span   `json:"bodies"`
	OwnedMethods []method `json:"ownedMethods"`
	Error        string   `json:"error,omitempty"`
}
type method struct {
	Name      string `json:"name"`
	Line      int    `json:"line"`
	Container string `json:"container"`
}

func main() {
	ctx := context.Background()
	parsers := map[string]*tsengine.Parser{}
	issueQueries := map[string]*tsengine.Query{}
	bodyQueries := map[string][]*tsengine.Query{}
	methodQueries := map[string][]struct {
		owner string
		query *tsengine.Query
	}{}
	defer func() {
		for _, p := range parsers {
			p.Close()
		}
		for _, q := range issueQueries {
			q.Close()
		}
		for _, qs := range bodyQueries {
			for _, q := range qs {
				q.Close()
			}
		}
		for _, qs := range methodQueries {
			for _, x := range qs {
				x.query.Close()
			}
		}
	}()
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 4096), 2<<20)
	enc := json.NewEncoder(os.Stdout)
	for scanner.Scan() {
		parts := strings.SplitN(scanner.Text(), "\t", 2)
		if len(parts) != 2 {
			fmt.Fprintln(os.Stderr, "expected dialect<TAB>absolute-path")
			os.Exit(2)
		}
		dialect, path := parts[0], parts[1]
		grammar, entry := "typescript", "tree_sitter_typescript"
		if dialect == "tsx" {
			entry = "tree_sitter_tsx"
		}
		if dialect == "javascript" {
			grammar, entry = "javascript", "tree_sitter_javascript"
		}
		if parsers[dialect] == nil {
			p, err := tsengine.NewParser(ctx, grammar, entry)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			parsers[dialect] = p
			q, err := p.CompileQuery("[(ERROR) (MISSING)] @issue")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			q.CaptureNodeTypes()
			issueQueries[dialect] = q
			bodyNodes := []string{"function_declaration", "generator_function_declaration", "function_expression", "generator_function", "arrow_function", "method_definition", "method_declaration", "abstract_method_signature", "function_signature"}
			for _, typ := range bodyNodes {
				q, err := p.CompileQuery("(" + typ + " body: (_) @body)")
				if err == nil {
					bodyQueries[dialect] = append(bodyQueries[dialect], q)
					q.CaptureNodeTypes()
				}
			}
			owners := []struct{ owner, query string }{
				{"class", "(class_body (method_definition name: (_) @name) @method)"},
				{"object", "(object (method_definition name: (_) @name) @method)"},
			}
			if dialect != "javascript" {
				owners = append(owners,
					struct{ owner, query string }{"class", "(class_body (abstract_method_signature name: (_) @name) @method)"},
					struct{ owner, query string }{"interface", "(interface_body (method_signature name: (_) @name) @method)"},
					struct{ owner, query string }{"object-type", "(object_type (method_signature name: (_) @name) @method)"},
				)
			}
			for _, spec := range owners {
				q, err := p.CompileQuery(spec.query)
				if err != nil {
					fmt.Fprintf(os.Stderr, "compile ownership query %s for %s: %v\\n", spec.owner, dialect, err)
					os.Exit(1)
				}
				q.CaptureNodeTypes()
				methodQueries[dialect] = append(methodQueries[dialect], struct {
					owner string
					query *tsengine.Query
				}{spec.owner, q})
			}
		}
		r := row{Path: path, Dialect: dialect, Issues: []span{}, Bodies: []span{}, OwnedMethods: []method{}}
		src, err := os.ReadFile(path)
		if err == nil {
			var tree *tsengine.Tree
			tree, err = parsers[dialect].Parse(src)
			if err == nil {
				matches, e := issueQueries[dialect].Run(tree)
				err = e
				if err == nil {
					for _, m := range matches {
						for _, c := range m.Captures {
							r.Issues = append(r.Issues, span{c.Type, int(c.Node.StartByte), int(c.Node.EndByte)})
						}
					}
				}
				if err == nil {
					for _, q := range bodyQueries[dialect] {
						ms, e := q.Run(tree)
						if e != nil {
							err = e
							break
						}
						for _, m := range ms {
							for _, c := range m.Captures {
								r.Bodies = append(r.Bodies, span{c.Type, int(c.Node.StartByte), int(c.Node.EndByte)})
							}
						}
					}
				}
				if err == nil {
					for _, spec := range methodQueries[dialect] {
						ms, e := spec.query.Run(tree)
						if e != nil {
							err = e
							break
						}
						for _, m := range ms {
							for _, c := range m.Captures {
								if c.Name == "name" {
									r.OwnedMethods = append(r.OwnedMethods, method{Name: c.Node.Text(src), Line: c.Node.Line(), Container: spec.owner})
								}
							}
						}
					}
				}
				tree.Close()
			}
		}
		if err != nil {
			r.Error = err.Error()
		}
		if err := enc.Encode(r); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
