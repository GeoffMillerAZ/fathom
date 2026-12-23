package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommandsVerb(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Makefile", "a:\n\t@echo SECRETTEXT\n")
	out, stderr, code := runCmd(t, "commands", "-root", root)
	if code != 0 || strings.Contains(out, "SECRETTEXT") {
		t.Fatalf("exit %d: %s\n%s", code, stderr, out)
	}
	if err := validator(t, "commands")([]byte(out)); err != nil {
		t.Fatal(err)
	}
	write("package.json", "{")
	if _, _, code := runCmd(t, "commands", "-root", root); code != 1 {
		t.Errorf("an unread command file exits %d, want 1", code)
	}
	if _, _, code := runCmd(t, "commands", "x"); code != 2 {
		t.Errorf("a PATH exits %d, want 2", code)
	}
}
