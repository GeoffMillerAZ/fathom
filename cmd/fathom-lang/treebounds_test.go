package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// A tree read a limit stopped names the reason and the flag, and every verb
// that reads a tree takes each limit flag.
func TestTreeVerbsNameTheLimit(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{
		"go.mod":    "module example.com/m\n\ngo 1.22\n",
		"a/a.go":    "package a\n\nfunc A() {}\n",
		"b/b.go":    "package b\n\nimport \"example.com/m/a\"\n\nfunc B() { a.A() }\n",
		"README.md": "[a](a/a.go)\n",
		// Two command files, so commands stops at a file or byte limit too.
		"Makefile":     "all:\n\tgo build ./...\n",
		"package.json": `{"scripts":{"t":"true"}}`,
		// Two Python files, so callfit stops at a file or byte limit too.
		"py/a.py": "def f():\n    pass\n",
		"py/b.py": "def g():\n    pass\n",
	} {
		writeFile(t, filepath.Join(root, name), text)
	}
	limits := []struct{ flag, value, reason string }{
		{"-max-entries", "1", "inventory-limit"},
		{"-max-files", "1", "file-limit"},
		{"-max-bytes", "1", "byte-limit"},
		{"-deadline", "1ns", "time-limit"},
	}
	for _, limit := range limits {
		stdout, stderr, code := runGraph(t, "links", "-root", root, limit.flag, limit.value)
		want := limit.reason + " at " + limit.flag + " "
		if code != 1 || !strings.Contains(stdout, `"`+limit.reason+`"`) || !strings.Contains(stderr, want) {
			t.Errorf("links %s: exit %d, stderr %q, stdout %s", limit.flag, code, stderr, stdout)
		}
	}

	verbs := map[string][]string{
		"affected":       {"-root", root, "a/a.go"},
		"callkeys":       {"-root", root, "-table", "env"},
		"closure":        {"-root", root, "a/a.go"},
		"commands":       {"-root", root},
		"cycles":         {"-root", root},
		"deps":           {"-root", root, "-tree", "-companion", filepath.Join(t.TempDir(), "c.json")},
		"dossier":        {"-root", root},
		"envjoin":        {"-root", root},
		"callfit":        {root, root},
		"unused-exports": {"-root", root},
		"facts":          {"-root", root},
		"find":           {"-root", root, "A"},
		"inventory":      {"-root", root},
		"licences":       {"-root", root},
		"links":          {"-root", root},
		"mentions":       {"-root", root},
		"occurrences":    {"-root", root, "A"},
		"pack":           {"-root", root, "-at", "a/a.go:3"},
		"paths":          {"-root", root, "b/b.go", "a/a.go"},
		"receipt":        {root, root},
		"review":         {root, root},
		"roles":          {"-root", root},
		"sbom":           {"-root", root},
		"stoppers":       {"-root", root, "a/a.go"},
		"tasks":          {"-root", root},
		"treedelta":      {root, root},
	}
	for verb, args := range verbs {
		for _, limit := range limits {
			call := append([]string{verb, limit.flag, limit.value}, args...)
			stdout, stderr, code := runGraph(t, call...)
			if code != 1 || !strings.Contains(stderr, limit.reason+" at "+limit.flag+" ") {
				t.Errorf("%s %s: exit %d, stderr %q does not name the limit; stdout %.300s", verb, limit.flag, code, stderr, stdout)
			}
		}
		if _, _, code := runGraph(t, append([]string{verb, "-max-files", "0"}, args...)...); code != 2 {
			t.Errorf("%s takes -max-files 0: exit %d", verb, code)
		}
	}
}
