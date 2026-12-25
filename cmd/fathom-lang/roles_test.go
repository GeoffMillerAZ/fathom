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
	want := `{"schema_version":1,"row":"file","path":"a.go","role":"source","rule":"default-source","fan_in":1,"fan_in_rank":1}
{"schema_version":1,"row":"file","path":"a_test.go","role":"test","rule":"E5","fan_in":0}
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

func TestRolesNamesTestUnits(t *testing.T) {
	root := t.TempDir()
	for name, src := range map[string]string{
		"pytest.ini":       "[pytest]\n",
		"test_a.py":        "def test_a():\n    pass\n",
		"test_b.py":        "x = 1\n",
		"jest.config.json": "{}",
		"c.test.ts":        "",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, stderr, code := runCmd(t, "roles", "-root", root)
	if code != 0 {
		t.Fatalf("roles exit %d: %s", code, stderr)
	}
	for name, want := range map[string]string{
		"test_a.py": `"test_unit":{"runner":"pytest","dir":".","config":"pytest.ini"}`,
		"test_b.py": `"test_unit_unknown":"no test that is certainly collected"`,
		"c.test.ts": `"test_unit":{"runner":"jest","dir":".","config":"jest.config.json"}`,
	} {
		_, row, found := strings.Cut(out, `"path":"`+name+`"`)
		row, _, _ = strings.Cut(row, "\n")
		if !found || !strings.Contains(row, want) {
			t.Errorf("%s: %s, want %s", name, row, want)
		}
	}
	if err := validateRows(validator(t, "roles"), out); err != nil {
		t.Fatal(err)
	}
}
