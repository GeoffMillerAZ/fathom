package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const packSource = "package a\n\nfunc F() int {\n\treturn g()\n}\n\nfunc g() int { return 1 }\n"

func TestPackRowsMatchSchemaAndRerun(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte(packSource), 0o600); err != nil {
		t.Fatal(err)
	}
	diff := filepath.Join(t.TempDir(), "d.patch")
	if err := os.WriteFile(diff, []byte("--- a/a.go\n+++ b/a.go\n@@ -4 +4 @@\n-\treturn 0\n+\treturn g()\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, stderr, code := runCmd(t, "pack", "-root", root, "-at", "a.go:4")
	if code != 0 {
		t.Fatalf("pack exit %d: %s", code, stderr)
	}
	if err := validateRows(validator(t, "pack"), out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "return") || !strings.Contains(out, `"step":"header"`) {
		t.Fatalf("pack rows: %s", out)
	}
	for _, args := range [][]string{{"-at", "a.go:4"}, {"-diff", diff}} {
		again, stderr, code := runCmd(t, append([]string{"pack", "-root", root}, args...)...)
		if code != 0 || again != out {
			t.Fatalf("pack %v exit %d: %s\n%s", args, code, stderr, again)
		}
	}
}

func TestPackMisuse(t *testing.T) {
	for _, args := range [][]string{{}, {"-at", "a.go"}, {"-at", "a.go:1", "-diff", "d"}, {"-at", "a.go:1", "-budget", "0"}} {
		if _, _, code := runCmd(t, append([]string{"pack"}, args...)...); code != 2 {
			t.Errorf("pack %v: exit %d, want 2", args, code)
		}
	}
}

// -at takes the same spellings of a path as at does.
func TestPackAtReadsADotSlashPath(t *testing.T) {
	var a packAnchors
	if err := a.Set("./x/../a.go:3"); err != nil || len(a) != 1 || a[0].Path != "a.go" {
		t.Fatalf("anchors %+v, %v", a, err)
	}
}
