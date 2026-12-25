package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// A file only libyaml reads has no syntax error and no facts, so the check
// says incomplete and never clean.
func TestYAMLSyntaxRepairedFileStaysIncomplete(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		".gitlab-ci.yml": "job:\n  script: [make?x]\n",
		"api.yaml":       "openapi: 3.0.0\ninfo: {title: \"\\/\"}\npaths: {}\n",
		"site.yml":       "- hosts: all\n  tasks:\n    - debug: {msg: \"\\/\"}\n",
	}
	names := []string{".gitlab-ci.yml", "api.yaml", "site.yml"}
	for name, src := range files {
		full := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, stderr, code := runCmd(t, append([]string{"check", "-root", root}, names...)...)
	var report struct{ Files []checkFile }
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("exit %d: %v: %s", code, err, stderr)
	}
	for _, f := range report.Files {
		if !f.Checked || f.Clean || !f.Incomplete || f.SyntaxErrorCount != 0 {
			t.Errorf("%+v", f)
		}
	}
}
