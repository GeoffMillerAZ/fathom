package tsengine

import (
	"context"
	"testing"
)

const generatedGrammarCLIVersion = "0.26.10"

func TestGeneratedGrammarUnicodeControls(t *testing.T) {
	lock, err := LoadGrammarLock()
	if err != nil {
		t.Fatal(err)
	}
	if got := lock.Toolchain.TreeSitterCLI; got != generatedGrammarCLIVersion {
		t.Errorf("generator pin = %q, want %q; run the generated-source comparison in grammars/README.md before changing it", got, generatedGrammarCLIVersion)
	}
	controls := map[string]struct {
		oracle  string
		sources []string
	}{
		"elisp":  {"GNU Emacs Lisp Reference Manual, String Type", []string{"\"K\"", "\"ſ\""}},
		"glsl":   {"GLSL 4.60 §§3.1 and 3.3", []string{"// K\nvoid main() {}\n", "// ſ\nvoid main() {}\n"}},
		"jinja2": {"Jinja2 3.1.6", []string{`{{ "K" }}`, `{{ "ſ" }}`}},
		"python": {"CPython 3.13.17", []string{"K = 1\n", "ſ = 1\n"}},
		"sql":    {"SQLite 3.53.1", []string{`SELECT 1 AS "K";`, "SELECT 1 AS ſ;"}},
		"swift":  {"Apple Swift 6.4", []string{"let K = 1\n", "let ſ = 1\n"}},
	}
	for _, row := range lock.Grammars {
		control, found := controls[row.Blob]
		if !row.Generate {
			if found {
				t.Errorf("%s has a generated-grammar control but generation is disabled", row.Blob)
			}
			continue
		}
		if !found {
			t.Errorf("%s generates a parser without a Unicode control", row.Blob)
			continue
		}
		t.Run(row.Blob, func(t *testing.T) {
			parser, err := NewParser(context.Background(), row.Blob, row.EntryPoints[0])
			if err != nil {
				t.Fatal(err)
			}
			defer parser.Close()
			query, err := parser.CompileQuery("[(ERROR) (MISSING)] @error")
			if err != nil {
				t.Fatal(err)
			}
			defer query.Close()
			for _, source := range control.sources {
				tree, err := parser.Parse([]byte(source))
				if err != nil {
					t.Fatalf("%s accepts %q, but parser failed: %v", control.oracle, source, err)
				}
				matches, err := query.Run(tree)
				tree.Close()
				if err != nil {
					t.Fatalf("%s accepts %q, but diagnostics could not be read: %v", control.oracle, source, err)
				}
				if len(matches) != 0 {
					t.Errorf("%s accepts %q, but parser reported %d errors or missing nodes", control.oracle, source, len(matches))
				}
			}
		})
		delete(controls, row.Blob)
	}
	if len(controls) != 0 {
		t.Errorf("registered Unicode controls without generated lock rows: %v", controls)
	}
}
