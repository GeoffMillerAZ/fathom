package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestGitLabCICheck(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"ok.gitlab-ci.yml":  ".base: &base\n  script: [make]\nbuild:\n  <<: *base\n  rules:\n    - !reference [.base, rules]\n",
		"bad.gitlab-ci.yml": "build:\n  script: [make\n",
	}
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, stderr, code := runCmd(t, "check", "-strict", "-root", root, "bad.gitlab-ci.yml", "ok.gitlab-ci.yml")
	if code != 0 || stderr != "" {
		t.Fatalf("a partial state must not fail -strict: exit %d: %s", code, stderr)
	}
	var report struct{ Files []checkFile }
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	bad, ok := report.Files[0], report.Files[1]
	if bad.Dialect != "gitlab-ci" || bad.Clean || bad.SyntaxErrorCount == 0 || bad.CheckState != "partial" || !bad.Advisory {
		t.Fatalf("broken file: %+v", bad)
	}
	if ok.Dialect != "gitlab-ci" || !ok.Clean || ok.SyntaxErrorCount != 0 || ok.CheckState != "partial" {
		t.Fatalf("clean file: %+v", ok)
	}
}
