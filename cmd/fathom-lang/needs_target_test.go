package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNeedsTargetCommand(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"package.json": `{"name":"x"}`, "a.js": "import './b.js';\n", "b.js": "export {};\n", "c.js": "import './gone.js';\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	schema, _, _ := runCmd(t, "schema", "needs-target")
	check := schemaChecker(t, "needs-target", []byte(schema))
	for target, want := range map[string]int{"a.js": 0, "c.js": 1} {
		out, errw, code := runCmd(t, "needs", "-root", root, "-target", target)
		if code != want {
			t.Fatalf("%s: exit %d, want %d: %s", target, code, want, errw)
		}
		if err := check([]byte(out)); err != nil {
			t.Errorf("%s: %v", target, err)
		}
		if again, _, _ := runCmd(t, "needs", "-root", root, "-target", target); again != out {
			t.Errorf("%s: a rerun differs", target)
		}
	}
	for _, args := range [][]string{
		{"-target", "a.js", "-provider", "lib"}, {"-target", "a.js", "-check"}, {"-target", "package.json"},
	} {
		if _, _, code := runCmd(t, append([]string{"needs", "-root", root}, args...)...); code != 2 {
			t.Errorf("%q: exit %d, want 2", args, code)
		}
	}
}
