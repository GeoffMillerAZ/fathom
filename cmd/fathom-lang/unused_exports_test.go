package main

import (
	"strings"
	"testing"
)

func TestUnusedExports(t *testing.T) {
	root := writeTree(t, map[string]string{
		"a.js": "export const used = 1, dead = 2;\n",
		"b.js": "import { used } from './a.js';\n",
	})
	out, stderr, code := runCmd(t, "unused-exports", "-root", root)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if err := validator(t, "unused-exports")([]byte(out)); err != nil {
		t.Fatal(err, out)
	}
	if !strings.Contains(out, `"dead"`) || strings.Contains(out, `"used"`) {
		t.Fatal(out)
	}
	if again, _, _ := runCmd(t, "unused-exports", "-root", root); again != out {
		t.Fatal("a second run differs")
	}
	broken := writeTree(t, map[string]string{"bad.js": "export const = ;\n"})
	out, _, code = runCmd(t, "unused-exports", "-root", broken)
	if code != 1 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if err := validator(t, "unused-exports")([]byte(out)); err != nil {
		t.Fatal(err, out)
	}
	if _, _, code := runCmd(t, "unused-exports", "extra"); code != 2 {
		t.Fatal(code)
	}
}

func TestUnusedExportsTypeScriptExit(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		code  int
	}{
		"TypeScript only": {map[string]string{"a.ts": "export const a = 1\n"}, 1},
		"mixed":           {map[string]string{"a.js": "export const a = 1;\n", "b.ts": "export const b = 1\n"}, 0},
	} {
		out, stderr, code := runCmd(t, "unused-exports", "-root", writeTree(t, c.files))
		if code != c.code || !strings.Contains(out, `"typescript"`) {
			t.Fatalf("%s: exit %d: %s%s", name, code, out, stderr)
		}
		if err := validator(t, "unused-exports")([]byte(out)); err != nil {
			t.Fatal(name, err, out)
		}
	}
}
