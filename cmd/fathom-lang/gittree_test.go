package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const gitFixtures = "../../pkg/lang/gittree/testdata/"

func gitFixtureID(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(gitFixtures + name + ".tree-id")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}

func TestExtractReadsAGitTree(t *testing.T) {
	plain, full := gitFixtureID(t, "plain"), gitFixtureID(t, "full")
	repo := gitFixtures + "ofs.git"
	out, errw, code := runCmd(t, "extract", "-in-process", "-walk", "-git", repo, "-rev", plain, "pkg/a.go", "link")
	var got struct {
		Tree  treeDigest   `json:"tree"`
		Files []fileResult `json:"files"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("%v %s %s", err, out, errw)
	}
	if code != 1 || got.Tree.GitTree != plain || len(got.Tree.Digest) != 64 || got.Tree.Unknown != "" {
		t.Fatalf("code %d tree %+v", code, got.Tree)
	}
	if len(got.Files) != 2 || got.Files[0].Result == nil || len(got.Files[0].Result.Symbols) != 120 {
		t.Fatalf("pkg/a.go: %s", out)
	}
	if got.Files[1].Result != nil || got.Files[1].Error == "" {
		t.Errorf("a symlink was read as a file: %+v", got.Files[1])
	}
	// A submodule is not read, so the tree has no digest and keeps its id.
	out, _, _ = runCmd(t, "extract", "-in-process", "-git", repo, "-rev", full, "pkg/a.go", "sub")
	got.Tree = treeDigest{}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got.Tree.GitTree != full || got.Tree.Digest != "" || got.Tree.Unknown == "" || got.Files[1].Result != nil {
		t.Errorf("submodule tree: %s", out)
	}
	for _, args := range [][]string{
		{"-git", repo, "a"}, {"-rev", plain, "a"},
		{"-git", repo, "-rev", plain, "-rows", "a"}, {"-git", repo, "-rev", plain, "-root", ".", "a"},
	} {
		if _, _, code := runCmd(t, append([]string{"extract"}, args...)...); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
	}
	if out, _, code := runCmd(t, "extract", "-git", repo, "-rev", "nope", "a"); code != 1 || out != "" {
		t.Errorf("unknown revision: %d %s", code, out)
	}
	for _, flag := range []string{"-locks", "-graph"} {
		if out, _, code = runCmd(t, "treedelta", flag, "-git", repo, plain, full); code != 2 || out != "" {
			t.Errorf("%s with -git: %d %s", flag, code, out)
		}
	}
	if out, _, code = runCmd(t, "extract", "-archive", "a.zip", "-git", repo, "-rev", plain); code != 2 || out != "" {
		t.Errorf("-archive with -git: %d %s", code, out)
	}
}

func TestExtractGitTreeSupervisedEqualsInProcess(t *testing.T) {
	args := []string{"-walk", "-git", gitFixtures + "ref.git", "-rev", gitFixtureID(t, "plain"), "pkg/a.go", "bin/run", "none"}
	child, _, childCode := runCmd(t, append([]string{"extract"}, args...)...)
	local, _, localCode := runCmd(t, append([]string{"extract", "-in-process"}, args...)...)
	if child != local || childCode != localCode {
		t.Errorf("supervised %d:\n%s\nin process %d:\n%s", childCode, child, localCode, local)
	}
}

func TestTreeDeltaReadsGitTrees(t *testing.T) {
	plain, full := gitFixtureID(t, "plain"), gitFixtureID(t, "full")
	repo := gitFixtures + "ofs.git"
	out, errw, code := runCmd(t, "treedelta", "-symbols", "-facts", "-git", repo, plain, plain)
	var got treeDeltaReport
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("%v %s %s", err, out, errw)
	}
	old := got.TreeDigests.Old
	if code != 0 || !got.Complete || old.GitTree != plain || len(old.Digest) != 64 || old != got.TreeDigests.New {
		t.Fatalf("code %d: %s", code, out)
	}
	out, _, code = runCmd(t, "treedelta", "-git", repo, plain, full)
	got = treeDeltaReport{}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if code != 1 || got.Complete || got.TreeDigests.New.GitTree != full || got.TreeDigests.New.Digest != "" {
		t.Errorf("submodule: %d %s", code, out)
	}
	out, _, code = runCmd(t, "treedelta", "-git", repo, "nope", plain)
	got = treeDeltaReport{}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if code != 1 || got.TreeDigests.Old.Unknown != "git-not-found" || got.TreeDigests.New.Unknown != unreadRoot {
		t.Errorf("unknown revision: %d %s", code, out)
	}
	for _, flag := range []string{"-locks", "-graph"} {
		if out, _, code = runCmd(t, "treedelta", flag, "-git", repo, plain, full); code != 2 || out != "" {
			t.Errorf("%s with -git: %d %s", flag, code, out)
		}
	}
	if out, _, code = runCmd(t, "extract", "-archive", "a.zip", "-git", repo, "-rev", plain); code != 2 || out != "" {
		t.Errorf("-archive with -git: %d %s", code, out)
	}
}

func TestExtractGitTreeUnreadableObjectPrintsACode(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(gitFixtures+"loose.git")); err != nil {
		t.Fatal(err)
	}
	// pkg/a.go's blob, as a link to itself, which no user can open.
	object := filepath.Join(dir, "objects", "12", "16d3be5fbcac1f4cac51a87a1c57af5e97cb9a")
	if err := os.Remove(object); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Base(object), object); err != nil {
		t.Skip(err)
	}
	for _, mode := range []string{"-in-process=true", "-in-process=false"} {
		out, errw, code := runCmd(t, "extract", mode, "-git", dir, "-rev", gitFixtureID(t, "plain"), "pkg/a.go")
		if code != 1 || !strings.Contains(out, `"error": "unreadable"`) || strings.Contains(out+errw, dir) {
			t.Errorf("%s: exit %d\n%s%s", mode, code, out, errw)
		}
	}
}
