package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBoundariesReachable(t *testing.T) {
	t.Setenv("PATH", "")
	root := t.TempDir()
	write(t, root, "ui/page.js", "import '../lib/a.js'\n")
	write(t, root, "ui/clean.js", "import '../lib/leaf.js'\n")
	write(t, root, "ui/gap.js", "import '../lib/dyn.js'\n")
	write(t, root, "lib/a.js", "\nimport '../db/conn.js'\n")
	write(t, root, "lib/leaf.js", "export const leaf = 1\n")
	write(t, root, "lib/dyn.js", "export const load = (name) => import(name)\n")
	write(t, root, "db/conn.js", "export const conn = 1\n")
	write(t, root, "go.mod", "module example.com/example\n")
	write(t, root, "app/app.go", "package app\n\nimport _ \"example.com/example/mid\"\n")
	write(t, root, "mid/mid.go", "package mid\n\nimport _ \"net/http\"\n")
	rules := filepath.Join(t.TempDir(), "rules.json")
	if err := os.WriteFile(rules, []byte(`{"schema_version":2,"rules":[`+
		`{"id":"no-db","from":["ui/**"],"deny_reachable":["db/**"],"reason":"Layers."},`+
		`{"id":"no-net","from":["app/**"],"deny_reachable":["go:net/http"],"reason":"Offline."}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"boundaries", "--root", root, "--rules", rules}
	out, errw, code := runBoundariesTest(t, args)
	if again, _, _ := runBoundariesTest(t, args); again != out {
		t.Fatalf("rerun differs:\n%s\n%s", out, again)
	}
	for _, want := range []string{
		"no-db: violated ui/page.js:1 -> lib/a.js, lib/a.js:2 -> db/conn.js\n",
		"no-db: undecided ui/gap.js\n",
		"no-db: unverified lib/dyn.js\n",
		"no-net: violated app/app.go:3 -> mid/mid.go, mid/mid.go:3 -> go:net/http\n",
	} {
		if !strings.Contains(errw, want) {
			t.Errorf("stderr misses %q:\n%s", want, errw)
		}
	}
	if code != 1 || strings.Contains(errw, "clean.js") || !strings.Contains(out, `"chains"`) {
		t.Fatalf("exit %d; stdout=%s stderr=%s", code, out, errw)
	}
	out, errw, code = runBoundariesTest(t, append(args, "--strict", "ui/clean.js"))
	if code != 1 || !strings.Contains(out, `"clean"`) || !strings.Contains(errw, "no-net: unverified (no governed files") {
		t.Fatalf("paths: exit %d; stdout=%s stderr=%s", code, out, errw)
	}
	out, errw, _ = runBoundariesTest(t, append(args, "--sarif"))
	if !strings.Contains(out, "lib/a.js:2 -") || errw == "" {
		t.Fatalf("sarif: %s", out)
	}
}
