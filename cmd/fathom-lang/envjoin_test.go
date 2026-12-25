package main

import (
	"strings"
	"testing"
)

func TestEnvJoinVerb(t *testing.T) {
	root := writeTree(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    environment:\n      - PORT=8080\n",
		"Dockerfile":   "FROM alpine\nCOPY . .\n",
		"m.go":         "package m\n\nimport \"os\"\n\nfunc f() { os.Getenv(\"PORT\"); os.Getenv(\"HOME_DIR\") }\n",
	})
	out, stderr, code := runCmd(t, "envjoin", "-root", root)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if err := validator(t, "envjoin")([]byte(out)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"status-withdrawn"`, `"read-unmatched"`, `"candidates"`, `"program": "same"`} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s in %s", want, out)
		}
	}
	if strings.Contains(out, "8080") {
		t.Error("a value is printed")
	}
	if again, _, _ := runCmd(t, "envjoin", "-root", root); again != out {
		t.Fatal("output differs on rerun")
	}
	broken := writeTree(t, map[string]string{"bad.go": "package m\nfunc {", "run.sh": "echo\n"})
	out, _, code = runCmd(t, "envjoin", "-root", broken)
	if code != 1 {
		t.Fatalf("unread file exit %d", code)
	}
	if err := validator(t, "envjoin")([]byte(out)); err != nil {
		t.Fatal(err)
	}
	if _, _, code := runCmd(t, "envjoin", "extra"); code != 2 {
		t.Errorf("argument: exit %d", code)
	}
}
