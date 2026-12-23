package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRolesPrintsOneRuledRowPerFile(t *testing.T) {
	root := t.TempDir()
	for name, src := range map[string]string{"a.go": "package a\n", "a_test.go": "package a\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, stderr, code := runCmd(t, "roles", "-root", root)
	want := `{"schema_version":1,"row":"file","path":"a.go","role":"source","rule":"default-source"}
{"schema_version":1,"row":"file","path":"a_test.go","role":"test","rule":"E5"}
`
	if code != 0 || !strings.HasPrefix(out, want) {
		t.Fatalf("roles exit %d: %s\n%s", code, stderr, out)
	}
	if err := validateRows(validator(t, "roles"), out); err != nil {
		t.Fatal(err)
	}
	if _, _, code := runCmd(t, "roles", "extra"); code != 2 {
		t.Errorf("an argument exits %d, want 2", code)
	}
}
