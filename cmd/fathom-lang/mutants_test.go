package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMutantsGoSchema(t *testing.T) {
	root := t.TempDir()
	src := "package p\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tt.Errorf(\"x\")\n}\n"
	if err := os.WriteFile(filepath.Join(root, "a_test.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errw bytes.Buffer
	if code := run(context.Background(), []string{"mutants", "-root", root, "a_test.go"}, strings.NewReader(""), &out, &errw); code != 0 {
		t.Fatalf("exit %d: %s", code, errw.String())
	}
	schema, err := os.ReadFile(filepath.Join("schemas", "mutants.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	check := schemaChecker(t, "mutants", schema)
	if err := check(out.Bytes()); err != nil {
		t.Errorf("%v\n%s", err, out.String())
	}
	for _, want := range []string{`"add-skip"`, `"drop-assertion"`, `"t.Skip();"`, `"skipped"`, `"weakened"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %s in %s", want, out.String())
		}
	}
	bad := bytes.Replace(out.Bytes(), []byte("t.Skip();"), []byte("os.Exit(0);"), 1)
	if check(bad) == nil {
		t.Error("the schema accepts another replacement")
	}
}
