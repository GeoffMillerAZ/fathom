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
	if strings.Contains(out, `"calls"`) {
		t.Error("calls without -calls")
	}
	write("package.json", `{"scripts":{"b":"make a && make gone # SECRETTEXT"}}`)
	out, stderr, code = runCmd(t, "commands", "-calls", "-root", root)
	if code != 0 || strings.Contains(out, "SECRETTEXT") || !strings.Contains(out, `"status": "missing"`) {
		t.Fatalf("exit %d: %s\n%s", code, stderr, out)
	}
	if err := validator(t, "commands")([]byte(out)); err != nil {
		t.Fatal(err)
	}
	write("Taskfile.yml", "tasks:\n  c: {cmds: [{task: d}, {task: gone}, 'echo SECRETTEXT {{.V}}']}\n  d: echo\n")
	out, stderr, code = runCmd(t, "commands", "-calls", "-root", root)
	if code != 0 || strings.Contains(out, "SECRETTEXT") || !strings.Contains(out, `"from": "c"`) || !strings.Contains(out, `"target_line": 3`) {
		t.Fatalf("exit %d: %s\n%s", code, stderr, out)
	}
	if err := validator(t, "commands")([]byte(out)); err != nil {
		t.Fatal(err)
	}
	write("Taskfile.yml", "tasks:\n  c: {sources: ['src/*.SECRETTEXT', 'src/*.go']}\n  d: echo SECRETTEXT\n")
	out, stderr, code = runCmd(t, "commands", "-changed", "src/gone.go", "-changed", "x", "-root", root)
	if code != 0 || strings.Contains(out, "SECRETTEXT") || !strings.Contains(out, `"status": "affected"`) ||
		!strings.Contains(out, `"path": "src/gone.go"`) || !strings.Contains(out, `"always_run"`) {
		t.Fatalf("exit %d: %s\n%s", code, stderr, out)
	}
	if err := validator(t, "commands")([]byte(out)); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", ".", "..", "a/../b", "/a"} {
		if _, _, code := runCmd(t, "commands", "-changed", path, "-root", root); code != 2 {
			t.Errorf("-changed %q exits %d, want 2", path, code)
		}
	}
	write("package.json", "{")
	if _, _, code := runCmd(t, "commands", "-root", root); code != 1 {
		t.Errorf("an unread command file exits %d, want 1", code)
	}
	if _, _, code := runCmd(t, "commands", "x"); code != 2 {
		t.Errorf("a PATH exits %d, want 2", code)
	}
	root = t.TempDir()
	write("a.sh", "f() { echo SECRETTEXT; }\ng() { f; gone 'SECRETTEXT'; }\n")
	out, stderr, code = runCmd(t, "commands", "-functions", "-root", root)
	if code != 0 || strings.Contains(out, "SECRETTEXT") || !strings.Contains(out, `"status": "defined"`) ||
		!strings.Contains(out, `"status": "outside"`) {
		t.Fatalf("exit %d: %s\n%s", code, stderr, out)
	}
	if err := validator(t, "commands")([]byte(out)); err != nil {
		t.Fatal(err)
	}
}
