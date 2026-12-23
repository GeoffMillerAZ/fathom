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

func TestInterfaceBaseVerb(t *testing.T) {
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
	write("old/main.tf", "variable \"a\" {\n  type    = string\n  default = \"SEEDDEFAULT\"\n}\n")
	write("modules/new/main.tf", "variable \"a\" {\n  type = object({ SEEDATTR = string })\n  # SEEDCOMMENT\n  validation {\n    condition     = var.a != \"SEEDVALUE\"\n    error_message = \"SEEDMESSAGE\"\n  }\n}\nterraform {\n  required_version = \"SEEDTFVERSION\"\n  required_providers {\n    aws = { source = \"SEEDSOURCE\", version = \"SEEDCONSTRAINT\", configuration_aliases = [aws.replica] }\n  }\n}\nprovider \"aws\" { region = \"SEEDREGION\" }\n")
	write("p/main.tf", "")
	write("p/override.tf", "")

	out, stderr, code := runCmd(t, "interface", "-root", root, "-base", "old", "modules/new")
	if code != 0 || strings.Contains(out, "SEED") || !strings.Contains(out, `"class": "breaking"`) {
		t.Fatalf("exit %d: %s%s", code, stderr, out)
	}
	if err := validator(t, "interface-diff")([]byte(out)); err != nil {
		t.Fatal(err)
	}
	if again, _, _ := runCmd(t, "interface", "-root", root, "-base", "old/", "modules/new/"); again != out {
		t.Errorf("rerun differs:\n%s\n%s", out, again)
	}
	out, _, code = runCmd(t, "interface", "-root", root, "-base", "old", "p")
	if code != 1 || !strings.Contains(out, `"class": "unknown"`) || !strings.Contains(out, `"override-file"`) {
		t.Errorf("partial: exit %d: %s", code, out)
	}
	if err := validator(t, "interface-diff")([]byte(out)); err != nil {
		t.Error(err)
	}
	if out, _, code = runCmd(t, "interface", "-root", root, "-base", "gone", "old"); code == 0 || out != "" {
		t.Errorf("missing base: exit %d: %s", code, out)
	}
	if _, _, code = runCmd(t, "interface", "-root", root, "-base", "../x", "old"); code != 2 {
		t.Errorf("misuse exit %d", code)
	}
}
