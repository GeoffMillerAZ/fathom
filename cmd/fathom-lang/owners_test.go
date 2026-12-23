package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOwners(t *testing.T) {
	root := t.TempDir()
	run := func(body string, paths ...string) (string, int) {
		if err := os.WriteFile(filepath.Join(root, "CODEOWNERS"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		args := append([]string{"owners", "-root", root}, paths...)
		out, _, code := runCmd(t, args...)
		if err := validateRows(validator(t, "owners"), out); err != nil {
			t.Error(err)
		}
		if again, _, _ := runCmd(t, args...); again != out {
			t.Error("a rerun differs")
		}
		return out, code
	}
	out, code := run("* @a someone@example.com # note\n/x\n", "y", "x")
	if code != 0 || !strings.Contains(out, `"owners":[{"kind":"handle","handle":"@a"},{"kind":"email"}]`) ||
		!strings.Contains(out, `"status":"rule-without-owner","line":2`) ||
		strings.Contains(out, "someone") || strings.Contains(out, "note") {
		t.Errorf("exit %d: %s", code, out)
	}
	if out, code := run("!secret @a\n", "y"); code != 1 || !strings.Contains(out, `"status":"unknown","line":1,"reason":"unsupported-line"`) || strings.Contains(out, "secret") {
		t.Errorf("an unsupported line, exit %d: %s", code, out)
	}
	if _, _, code := runCmd(t, "owners"); code != 2 {
		t.Errorf("no path: exit %d", code)
	}
}
