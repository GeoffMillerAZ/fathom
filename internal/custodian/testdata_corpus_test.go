package custodian

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

// A fixture named AGENTS.md is test input. Both corpus paths, git's file list
// and the plain walk, must leave it out.
func TestAgentConfigFilesLeavesTestdataOut(t *testing.T) {
	for _, inGit := range []bool{false, true} {
		root := t.TempDir()
		if inGit {
			if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
				t.Fatalf("git init: %v\n%s", err, out)
			}
		}
		for _, rel := range []string{"AGENTS.md", "docs/AGENTS.md", "pkg/view/testdata/instructions/AGENTS.md", "testdata/CLAUDE.md"} {
			p := filepath.Join(root, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte("# x\n\n[gone](docs/gone.md)\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		got, err := AgentConfigFiles(root)
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"AGENTS.md", "docs/AGENTS.md"}; !reflect.DeepEqual(got, want) {
			t.Errorf("inGit=%v: got %v, want %v", inGit, got, want)
		}
	}
}
