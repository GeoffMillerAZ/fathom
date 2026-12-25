package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// LP2-69f: one golden command for each of eight dialects that need a grammar, so the WASI reading covers them.
func TestGrammarOutlineGolden(t *testing.T) {
	for _, file := range []string{"Point.cs", "Point.java", "Point.kt", "point.lua", "point.php", "point.rb", "point.rs", "shift.sh"} {
		out, errw, code := runCmd(t, "outline", "-root", filepath.Join("testdata", "grammars"), file)
		if code != 0 {
			t.Fatalf("%s: exit %d: %s", file, code, errw)
		}
		name := "outline-grammar-" + strings.ToLower(strings.TrimPrefix(filepath.Ext(file), ".")) + ".txt"
		checkGolden(t, name, levelText.ReplaceAll([]byte(out), []byte("level=<level>")))
	}
}
