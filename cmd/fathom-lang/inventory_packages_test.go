package main

import (
	"strings"
	"testing"
)

func TestInventoryCommandListsDeclaredPackages(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module example.test/m\n\ngo 1.24\n\nrequire example.test/a v1.2.3\n")
	write(t, root, "pyproject.toml", "[project]\nname = \"x\"\ndependencies = [\"alpha>=7.7\"]\n")
	write(t, root, "package.json", `{"dependencies": {"left": "^7.7.0", "git": "git+https://user:secret@example.test/g"}}`+"\n")
	write(t, root, "node_modules/left/package.json", `{"dependencies": {"installed": "1.0.0"}}`+"\n")
	write(t, root, "broken/package.json", "{\n")
	stdout, _, _ := runCmd(t, "inventory", "-root", root)
	for _, want := range []string{`"example.test/a"`, `"alpha"`, `"left"`, `"git"`, `"parse-error"`} {
		if !strings.Contains(stdout, want) {
			t.Errorf("no %s in %s", want, stdout)
		}
	}
	for _, absent := range []string{"secret", "7.7", "1.2.3", `"installed"`} {
		if strings.Contains(stdout, absent) {
			t.Errorf("%s in %s", absent, stdout)
		}
	}
	if again, _, _ := runCmd(t, "inventory", "-root", root); again != stdout {
		t.Error("output differs on rerun")
	}
	schema, _, _ := runCmd(t, "schema", "inventory")
	if err := schemaChecker(t, "inventory", []byte(schema))([]byte(stdout)); err != nil {
		t.Error(err)
	}
}
