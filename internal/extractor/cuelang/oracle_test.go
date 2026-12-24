package cuelang

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cuelang.org/go/cue/parser"
)

// TestCUEParserOracle is the helper of cmd/fathom-lang's
// TestCheckCUEAgreesWithParser, which may not import the CUE parser. It writes
// one line for each .cue file under FATHOM_CUE_ORACLE_DIR: the parser's
// verdict and the path.
func TestCUEParserOracle(t *testing.T) {
	dir := os.Getenv("FATHOM_CUE_ORACLE_DIR")
	if dir == "" {
		t.Skip("run by cmd/fathom-lang")
	}
	paths, err := filepath.Glob(filepath.Join(dir, "*", "*.cue"))
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for _, p := range paths {
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		verdict := "clean"
		if _, err := parser.ParseFile(p, src); err != nil {
			verdict = "error"
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			t.Fatal(err)
		}
		out.WriteString(verdict + " " + filepath.ToSlash(rel) + "\n")
	}
	if err := os.WriteFile(filepath.Join(dir, "verdicts"), []byte(out.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}
