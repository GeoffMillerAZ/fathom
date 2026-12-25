package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeltaSchema(t *testing.T) {
	root := t.TempDir()
	for name, src := range map[string]string{
		"old.graphql": "type Query {\n  a(x: String = \"secret-old\"): Int\n  b: Int\n}\n",
		"new.graphql": "type Query {\n  a(x: String = \"secret-new\"): Int\n}\n",
		"bad.graphql": "type Query {\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	valid := validator(t, "delta-graphql")

	out, stderr, code := runCmd(t, "delta", "-schema", "-root", root, "old.graphql", "new.graphql")
	if code != 0 || valid([]byte(out)) != nil {
		t.Fatalf("delta -schema exit %d: %s %v\n%s", code, stderr, valid([]byte(out)), out)
	}
	for _, want := range []string{`"ARG_DEFAULT_VALUE_CHANGE"`, `"FIELD_REMOVED"`, `"old_line": 3`, `"state": "compared"`} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s in %s", want, out)
		}
	}
	if strings.Contains(out, "secret") {
		t.Errorf("output carries a default: %s", out)
	}
	if again, _, _ := runCmd(t, "delta", "-schema", "-root", root, "old.graphql", "new.graphql"); again != out {
		t.Errorf("rerun differs:\n%s", again)
	}

	var piped, errw bytes.Buffer
	if code := run(context.Background(), []string{"delta", "-schema", "-root", root, "-path", "new.graphql", "old.graphql", "-"},
		strings.NewReader("type Query {\n  a(x: String = \"secret-new\"): Int\n}\n"), &piped, &errw); code != 0 || piped.String() != out {
		t.Errorf("stdin exit %d: %s\n%s", code, errw.String(), piped.String())
	}

	for _, other := range []string{"bad.graphql", "absent.graphql"} {
		out, _, code := runCmd(t, "delta", "-schema", "-root", root, "old.graphql", other)
		if code != 1 || valid([]byte(out)) != nil || !strings.Contains(out, `"state": "unknown"`) || !strings.Contains(out, `"changes": null`) {
			t.Errorf("%s: exit %d %v\n%s", other, code, valid([]byte(out)), out)
		}
		if strings.Contains(out, root) {
			t.Errorf("%s: output carries the root: %s", other, out)
		}
	}

	for name, src := range map[string]string{
		"old.cue":    "#X: {a: \"secret-old\" | \"secret-two\", b?: int}\n",
		"new.cue":    "#X: {a: \"secret-old\", b?: int}\n",
		"import.cue": "import \"nosuch\"\n#X: nosuch.#Y\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	valid = validator(t, "delta-cue")
	out, stderr, code = runCmd(t, "delta", "-schema", "-root", root, "old.cue", "new.cue")
	if code != 0 || valid([]byte(out)) != nil || !strings.Contains(out, `"class": "breaking"`) || !strings.Contains(out, `"field": "a"`) {
		t.Fatalf("cue exit %d: %s %v\n%s", code, stderr, valid([]byte(out)), out)
	}
	if strings.Contains(out, "secret") {
		t.Errorf("output carries a value: %s", out)
	}
	if again, _, _ := runCmd(t, "delta", "-schema", "-root", root, "old.cue", "new.cue"); again != out {
		t.Errorf("rerun differs:\n%s", again)
	}
	for _, other := range []string{"import.cue", "absent.cue"} {
		out, _, code := runCmd(t, "delta", "-schema", "-root", root, "old.cue", other)
		if code != 1 || valid([]byte(out)) != nil || !strings.Contains(out, `"state": "unknown"`) || strings.Contains(out, root) {
			t.Errorf("%s: exit %d %v\n%s", other, code, valid([]byte(out)), out)
		}
	}
}

func TestDeltaSchemaFolders(t *testing.T) {
	root := t.TempDir()
	for name, src := range map[string]string{
		"old/a.cue": "package s\n#X: {a: int}\n",
		"new/a.cue": "package s\n#X: {a: int}\n",
		"new/b.cue": "package s\n#X: {b: \"secret\"}\n#Y: int\n",
	} {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	valid := validator(t, "delta-cue")
	out, stderr, code := runCmd(t, "delta", "-schema", "-root", root, "old", "new")
	if code != 0 || valid([]byte(out)) != nil || !strings.Contains(out, `"old_file": "old/a.cue"`) || !strings.Contains(out, `"new_file": "new/a.cue"`) {
		t.Fatalf("exit %d: %s %v\n%s", code, stderr, valid([]byte(out)), out)
	}
	if strings.Contains(out, "secret") || strings.Contains(out, root) {
		t.Errorf("output carries a value or the root: %s", out)
	}
	if again, _, _ := runCmd(t, "delta", "-schema", "-root", root, "old", "new"); again != out {
		t.Errorf("rerun differs:\n%s", again)
	}
	if _, _, code := runCmd(t, "delta", "-schema", "-root", root, "old", "new/a.cue"); code != 2 {
		t.Errorf("a folder and a file: exit %d", code)
	}
}
