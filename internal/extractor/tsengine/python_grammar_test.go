package tsengine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestFrozenPythonGrammarControls(t *testing.T) {
	raw, err := os.ReadFile("../dialects/python/testdata/python-grammar-syntax-controls.json")
	if err != nil {
		t.Fatal(err)
	}
	var controls struct {
		Oracle string
		Cases  []struct {
			ID, Group, Source, SHA256, Divergence string
			CPythonValid                          bool   `json:"cpython_valid"`
			GrammarValid                          *bool  `json:"grammar_valid"`
			StockValid                            *bool  `json:"stock_valid"`
			StockTree                             string `json:"stock_tree_sha256"`
		}
	}
	if err := json.Unmarshal(raw, &controls); err != nil {
		t.Fatal(err)
	}
	if controls.Oracle != "CPython 3.13.17" {
		t.Fatalf("control oracle = %q", controls.Oracle)
	}
	p, err := NewParser(context.Background(), "python", "tree_sitter_python")
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	query, err := p.CompileQuery("[(ERROR) (MISSING)] @error")
	if err != nil {
		t.Fatal(err)
	}
	defer query.Close()

	seen, groups := map[string]bool{}, map[string]int{}
	trees, divergences := 0, 0
	for _, c := range controls.Cases {
		t.Run(c.ID, func(t *testing.T) {
			if seen[c.ID] || c.ID == "" {
				t.Fatalf("invalid duplicate control ID %q", c.ID)
			}
			seen[c.ID] = true
			groups[c.Group]++
			src := []byte(c.Source)
			sum := sha256.Sum256(src)
			if hex.EncodeToString(sum[:]) != c.SHA256 {
				t.Fatal("source digest differs")
			}
			want := c.CPythonValid
			switch c.ID {
			case "R-a-star", "X-default-order", "X-plain-star":
				wantLabel := "known over-acceptance"
				stockValid := c.ID == "X-plain-star"
				if stockValid {
					wantLabel = "stock divergence"
				}
				if c.CPythonValid || c.GrammarValid == nil || !*c.GrammarValid ||
					c.StockValid == nil || *c.StockValid != stockValid || c.Divergence != wantLabel {
					t.Fatal("recorded oracle divergence differs")
				}
				divergences++
				want = *c.GrammarValid
			default:
				if c.GrammarValid != nil || c.StockValid != nil || c.Divergence != "" {
					t.Fatal("unregistered oracle divergence")
				}
			}
			tree, err := p.Parse(src)
			if err != nil {
				t.Fatal(err)
			}
			defer tree.Close()
			matches, err := query.Run(tree)
			if err != nil {
				t.Fatal(err)
			}
			if got := len(matches) == 0; got != want {
				t.Errorf("grammar valid = %v, want %v (CPython valid = %v)", got, want, c.CPythonValid)
			}
			if strings.HasPrefix(c.ID, "S-") {
				trees++
				if got := pythonControlTreeSHA256(t, tree); got != c.StockTree {
					t.Errorf("all-node tree digest = %s, want stock %s", got, c.StockTree)
				}
			} else if c.StockTree != "" {
				t.Fatal("stock tree digest outside the S- controls")
			}
		})
	}
	if len(seen) != 219 || groups["F231"] != 36 || groups["F233"] != 183 || trees != 8 || divergences != 3 {
		t.Fatalf("control inventory differs: %v, %d trees, %d divergences", groups, trees, divergences)
	}
	t.Run("identifier-control", func(t *testing.T) {
		source, err := os.ReadFile("../dialects/python/testdata/python-grammar-identifiers.py")
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(source)
		if hex.EncodeToString(sum[:]) != "59d4ca150d5506cb9eafd6bb167463de4ecb3dc610ce18fcb8cd5930d1a00d91" {
			t.Fatal("identifier control digest differs")
		}
		tree, err := p.Parse(source)
		if err != nil {
			t.Fatal(err)
		}
		defer tree.Close()
		matches, err := query.Run(tree)
		if err != nil {
			t.Fatal(err)
		}
		if len(matches) != 0 {
			t.Errorf("identifier control reported %d errors or missing nodes", len(matches))
		}
	})
}

// pythonControlTreeSHA256 uses the F231 all-node preorder encoding. A node
// records its kind, incoming field (null when absent), byte range and child
// count, including anonymous children and extras.
func pythonControlTreeSHA256(t *testing.T, tree *Tree) string {
	t.Helper()
	p := tree.p
	root, _, err := tree.rootPtr()
	if err != nil {
		t.Fatal(err)
	}
	defer p.free(root)
	hash := sha256.New()
	encoder := json.NewEncoder(hash)
	encoder.SetEscapeHTML(false)
	var visit func(uint32, any)
	visit = func(ptr uint32, field any) {
		kind, err := p.cString("ts_node_type", uint64(ptr))
		if err != nil {
			t.Fatal(err)
		}
		node, err := p.readNode(ptr)
		if err != nil {
			t.Fatal(err)
		}
		count, err := p.call("ts_node_child_count", uint64(ptr))
		if err != nil {
			t.Fatal(err)
		}
		if err := encoder.Encode([]any{kind, field, node.StartByte, node.EndByte, count[0]}); err != nil {
			t.Fatal(err)
		}
		if count[0] == 0 {
			return
		}
		child, err := p.malloc(nodeSize)
		if err != nil {
			t.Fatal(err)
		}
		defer p.free(child)
		for i := uint64(0); i < count[0]; i++ {
			if _, err := p.call("ts_node_child", uint64(child), uint64(ptr), i); err != nil {
				t.Fatal(err)
			}
			fieldName, err := p.cString("ts_node_field_name_for_child", uint64(ptr), i)
			if err != nil {
				t.Fatal(err)
			}
			var incoming any
			if fieldName != "" {
				incoming = fieldName
			}
			visit(child, incoming)
		}
	}
	visit(root, nil)
	return hex.EncodeToString(hash.Sum(nil))
}

func TestFrozenPythonGrammarEmbeddedQueries(t *testing.T) {
	p, err := NewParser(context.Background(), "python", "tree_sitter_python")
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	compile := func(name, query string) {
		t.Run(name, func(t *testing.T) {
			q, err := p.CompileQuery(query)
			if err != nil {
				t.Fatal(err)
			}
			q.Close()
		})
	}
	for _, name := range []string{"tags", "imports", "references"} {
		path := filepath.Join("../dialects/python", name+".scm")
		query, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		compile(name, string(query))
	}
	for _, query := range []struct{ path, name string }{
		{"../tsextract.go", "tsErrorQuery"},
		{"../pyfingerprint.go", "pythonFingerprintQuery"},
		{"../tsextract_docspans.go", "tsDocPythonQuery"},
		{"../../../pkg/lang/deps/python.go", "pythonDependencyQuery"},
		{"../../../pkg/lang/deps/python.go", "pythonAttributionQuery"},
		{"../../../pkg/lang/deps/python_declarations.go", "pythonDeclarationQuery"},
	} {
		compile(query.name, pythonQueryLiteral(t, query.path, query.name))
	}
}

func pythonQueryLiteral(t *testing.T, path, name string) string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range f.Decls {
		group, ok := decl.(*ast.GenDecl)
		if !ok || group.Tok != token.CONST {
			continue
		}
		for _, spec := range group.Specs {
			value := spec.(*ast.ValueSpec)
			for i, ident := range value.Names {
				if ident.Name != name {
					continue
				}
				if i < len(value.Values) {
					if literal, ok := value.Values[i].(*ast.BasicLit); ok && literal.Kind == token.STRING {
						query, err := strconv.Unquote(literal.Value)
						if err != nil {
							t.Fatal(err)
						}
						return query
					}
				}
				t.Fatalf("%s in %s is no longer a query literal", name, path)
			}
		}
	}
	t.Fatalf("missing query %s in %s", name, path)
	return ""
}
