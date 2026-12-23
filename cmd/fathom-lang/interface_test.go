package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInterfaceVerb(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("m/variables.tf", "variable \"token\" {\n  type        = string\n  default     = \"SEEDDEFAULT\"\n  description = \"SEEDDESCRIPTION\"\n  sensitive   = true\n}\n")
	write("m/outputs.tf", "output \"id\" {\n  value = \"SEEDVALUE\"\n}\n")
	write("p/main.tf", "variable \"a\" {}\n")
	write("p/override.tf", "")
	write("empty/README.md", "")

	out, stderr, code := runCmd(t, "interface", "-root", root, "m")
	if code != 0 || strings.Contains(out, "SEED") {
		t.Fatalf("exit %d: %s%s", code, stderr, out)
	}
	if err := validator(t, "interface")([]byte(out)); err != nil {
		t.Fatal(err)
	}
	if again, _, _ := runCmd(t, "interface", "-root", root, "m/"); again != out {
		t.Errorf("rerun differs:\n%s\n%s", out, again)
	}
	out, _, code = runCmd(t, "interface", "-root", root, "p")
	if code != 1 || !strings.Contains(out, `"override-file"`) {
		t.Errorf("partial: exit %d: %s", code, out)
	}
	if err := validator(t, "interface")([]byte(out)); err != nil {
		t.Error(err)
	}
	if out, _, code = runCmd(t, "interface", "-root", root, "empty"); code == 0 || out != "" {
		t.Errorf("no .tf file: exit %d: %s", code, out)
	}
	if _, _, code = runCmd(t, "interface", "-root", root); code != 2 {
		t.Errorf("misuse exit %d", code)
	}
}
