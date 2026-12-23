package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReceiptVerb(t *testing.T) {
	const before, after = "package p\n\nfunc A() {}\n", "package p\n\nfunc A() { _ = 1 }\n"
	old, edited := t.TempDir(), t.TempDir()
	for dir, src := range map[string]string{old: before, edited: after} {
		if err := os.WriteFile(filepath.Join(dir, "p.go"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	patch := filepath.Join(t.TempDir(), "p.diff")
	diff := "diff --git a/p.go b/p.go\n--- a/p.go\n+++ b/p.go\n@@ -3 +3 @@\n-func A() {}\n+func A() { _ = 1 }\n"
	if err := os.WriteFile(patch, []byte(diff), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		declare []string
		code    int
		answer  string
	}{
		{[]string{"-declare", "p.go#p.A"}, 0, "inside"},
		{nil, 1, "outside"},
	} {
		trees, stderr, code := runCmd(t, append(append([]string{"receipt"}, c.declare...), old, edited)...)
		if code != c.code || !strings.Contains(trees, `"answer": "`+c.answer+`"`) || strings.Contains(trees, "_ = 1") {
			t.Fatalf("exit %d: %s\n%s", code, stderr, trees)
		}
		if err := validator(t, "receipt")([]byte(trees)); err != nil {
			t.Fatal(err)
		}
		patched, _, code := runCmd(t, append(append([]string{"receipt"}, c.declare...), "-base", old, "-diff", patch)...)
		if code != c.code || patched != trees {
			t.Errorf("-base -diff exit %d differs:\n%s\n%s", code, patched, trees)
		}
	}
	bad := filepath.Join(t.TempDir(), "bad.diff")
	if err := os.WriteFile(bad, []byte(strings.Replace(diff, "-func A() {}", "-func B() {}", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, _, code := runCmd(t, "receipt", "-base", old, "-diff", bad); code != 1 || !strings.Contains(out, "patch-context-mismatch") {
		t.Errorf("a refused patch: exit %d\n%s", code, out)
	}
	if _, _, code := runCmd(t, "receipt", "-declare", "../p", old, edited); code != 2 {
		t.Errorf("a malformed address: exit %d", code)
	}
}
