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

func TestPackTraceRows(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte(packSource), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	trace, empty := filepath.Join(dir, "t.txt"), filepath.Join(dir, "e.txt")
	for name, text := range map[string]string{
		trace: "panic: hunter2\n\ngoroutine 1 [running]:\nmain.g(...)\n\t/w/r/a.go:7\nmain.F()\n\t/w/r/a.go:4 +0x1\n",
		empty: "FAIL hunter2\n",
	} {
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, stderr, code := runCmd(t, "pack", "-root", root, "-trace", trace)
	if code != 0 {
		t.Fatalf("pack -trace exit %d: %s", code, stderr)
	}
	if err := validateRows(validator(t, "pack"), out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "hunter2") || !strings.Contains(out, `"row":"frame","path":"a.go","line":7`) ||
		!strings.Contains(out, `"row":"trace","read":2,"frames":2`) {
		t.Fatalf("pack -trace rows: %s", out)
	}
	if out, stderr, code := runCmd(t, "pack", "-root", root, "-trace", empty); code != 1 || out != "" || !strings.Contains(stderr, "no-frame") {
		t.Fatalf("pack -trace with no frame: exit %d %q %q", code, out, stderr)
	}
}

func TestPackMisuse(t *testing.T) {
	for _, args := range [][]string{{}, {"-at", "a.go"}, {"-at", "a.go:1", "-diff", "d"}, {"-at", "a.go:1", "-budget", "0"}, {"-at", "a.go:1", "-trace", "t"}} {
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
