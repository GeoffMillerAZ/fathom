package view_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func patchBase() fstest.MapFS {
	return fstest.MapFS{
		"a.txt":    {Data: []byte("one\ntwo\nthree\n"), Mode: 0o644},
		"d/only":   {Data: []byte("x\n"), Mode: 0o644},
		"noeol":    {Data: []byte("end"), Mode: 0o644},
		"sp ace é": {Data: []byte("q\r\n"), Mode: 0o644},
		"bin":      {Data: []byte("\x00\x01"), Mode: 0o644},
		"ln":       {Data: []byte("a.txt"), Mode: fs.ModeSymlink},
	}
}

func section(a, b, body string) string { return "diff --git a/" + a + " b/" + b + "\n" + body }

const editA = "--- a/a.txt\n+++ b/a.txt\n@@ -1,3 +1,3 @@\n one\n-two\n+TWO\n three\n"

func TestPatchTreeRefusals(t *testing.T) {
	create := func(name string) string {
		return section(name, name, "new file mode 100644\n--- /dev/null\n+++ b/"+name+"\n@@ -0,0 +1 @@\n+secret\n")
	}
	for name, tc := range map[string]struct{ diff, reason string }{
		"context":      {section("a.txt", "a.txt", strings.Replace(editA, " one", " uno", 1)), view.PatchContext},
		"offset":       {section("a.txt", "a.txt", strings.Replace(editA, "-1,3 +1,3", "-2,3 +2,3", 1)), view.PatchContext},
		"new position": {section("a.txt", "a.txt", strings.Replace(editA, "+1,3", "+2,3", 1)), view.PatchContext},
		"short hunk":   {section("a.txt", "a.txt", strings.Replace(editA, " three\n", "", 1)), view.PatchMalformed},
		"extra line":   {section("a.txt", "a.txt", editA+"+secret\n"), view.PatchMalformed},
		"binary":       {section("bin", "bin", "index 1..2 100644\nBinary files a/bin and b/bin differ\n"), view.PatchBinary},
		"git binary":   {section("bin", "bin", "index 1..2 100644\nGIT binary patch\nliteral 1\n"), view.PatchBinary},
		"outside":      {create("../secret"), view.PatchOutsideRoot},
		"absolute":     {"--- /dev/null\n+++ b//secret\n@@ -0,0 +1 @@\n+secret\n", view.PatchOutsideRoot},
		"dot git":      {create(".git/config"), view.PatchOutsideRoot},
		"via symlink":  {create("ln/secret"), view.PatchBeyondSymlink},
		"twice":        {section("a.txt", "a.txt", editA) + section("a.txt", "a.txt", editA), view.PatchNamedTwice},
		"exists":       {create("a.txt"), view.PatchExists},
		"under a file": {create("a.txt/secret"), view.PatchExists},
		"missing":      {section("gone", "gone", strings.ReplaceAll(editA, "a.txt", "gone")), view.PatchMissing},
		"delete part":  {section("a.txt", "a.txt", "deleted file mode 100644\n--- a/a.txt\n+++ /dev/null\n@@ -1 +0,0 @@\n-one\n"), view.PatchContext},
		"wrong mode":   {section("a.txt", "a.txt", "old mode 100755\nnew mode 100644\n"), view.PatchModeMismatch},
		"gitlink":      {section("sub", "sub", "new file mode 160000\n"), view.PatchUnsupported},
		"copy":         {section("a.txt", "c", "copy from a.txt\ncopy to c\n"), view.PatchUnsupported},
		"empty":        {"just words\n", view.PatchMalformed},
		"one bad file": {section("noeol", "noeol", "old mode 100644\nnew mode 100755\n") + create("a.txt"), view.PatchExists},
	} {
		got, err := view.PatchTree(patchBase(), []byte(tc.diff))
		var refusal *view.PatchRefusal
		if !errors.As(err, &refusal) || refusal.Reason != tc.reason || got != nil {
			t.Errorf("%s: got %v, want reason %s", name, err, tc.reason)
			continue
		}
		if strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: refusal echoes diff text: %v", name, err)
		}
	}
}

func TestPatchTreeApplies(t *testing.T) {
	diff := "From: someone\nSubject: x\n\n" +
		section("a.txt", "b.txt", "similarity index 80%\nrename from a.txt\nrename to b.txt\n"+
			strings.Replace(editA, "+++ b/a.txt", "+++ b/b.txt", 1)) +
		section("d/only", "d/only", "deleted file mode 100644\n--- a/d/only\n+++ /dev/null\n@@ -1 +0,0 @@\n-x\n") +
		section("empty file", "empty file", "new file mode 100755\nindex 0000000..e69de29\n") +
		section("noeol", "noeol", "--- a/noeol\n+++ b/noeol\n@@ -1 +1 @@\n-end\n\\ No newline at end of file\n+fin\n\\ No newline at end of file\n") +
		"diff --git \"a/sp ace \\303\\251\" \"b/sp ace \\303\\251\"\n--- \"a/sp ace \\303\\251\"\n+++ \"b/sp ace \\303\\251\"\n@@ -1 +1 @@\n-q\r\n+r\r\n" +
		section("ln", "ln", "deleted file mode 120000\n--- a/ln\n+++ /dev/null\n@@ -1 +0,0 @@\n-a.txt\n\\ No newline at end of file\n") +
		section("ln", "ln", "new file mode 100644\n--- /dev/null\n+++ b/ln\n@@ -0,0 +1 @@\n+plain\n") +
		section("to", "to", "new file mode 120000\n--- /dev/null\n+++ b/to\n@@ -0,0 +1 @@\n+b.txt\n\\ No newline at end of file\n") +
		"-- \n2.54.0\n"
	got, err := view.PatchTree(patchBase(), []byte(diff))
	if err != nil {
		t.Fatal(err)
	}
	want := fstest.MapFS{
		"b.txt":      {Data: []byte("one\nTWO\nthree\n"), Mode: 0o644},
		"empty file": {Data: []byte{}, Mode: 0o755},
		"noeol":      {Data: []byte("fin"), Mode: 0o644},
		"sp ace é":   {Data: []byte("r\r\n"), Mode: 0o644},
		"bin":        {Data: []byte("\x00\x01"), Mode: 0o644},
		"ln":         {Data: []byte("plain\n"), Mode: 0o644},
		"to":         {Data: []byte("b.txt"), Mode: fs.ModeSymlink},
	}
	if g, w := digest(t, got), digest(t, want); g != w {
		t.Errorf("digest %s, want %s", g, w)
	}
	if _, err := fs.Stat(got, "d"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("emptied directory is still listed: %v", err)
	}
	if data, err := fs.ReadFile(got, "to"); err != nil || string(data) != "one\nTWO\nthree\n" {
		t.Errorf("read through a patched symlink: %q %v", data, err)
	}
	if err := fstest.TestFS(got, "b.txt", "empty file", "noeol", "bin", "ln", "to"); err != nil {
		t.Error(err)
	}
}

func digest(t *testing.T, fsys fs.FS) string {
	t.Helper()
	sum, err := lang.DigestTree(fsys)
	if err != nil {
		t.Fatal(err)
	}
	return sum
}

// patchRecord is what calibration/oracles/lang-library/lp2-53a/record.py
// writes: counts over recorded commits, no path or content.
type patchRecord struct {
	Subjects []struct {
		Subject  string `json:"subject"`
		Revision string `json:"revision"`
		Patches  int    `json:"patches"`
	} `json:"subjects"`
	Patches     int            `json:"patches"`
	Agree       int            `json:"agree"`
	Refused     map[string]int `json:"refused"`
	Added       int            `json:"added"`
	Deleted     int            `json:"deleted"`
	Renamed     int            `json:"renamed"`
	NoNewline   int            `json:"no_final_newline"`
	Changed     int            `json:"changed_context"`
	BothRefused int            `json:"changed_context_both_refused"`
}

// The recorded half holds the bar. The live half runs git apply on authored
// commits, so the reference is exercised wherever git is present.
func TestPatchTreeAgreesWithGitApply(t *testing.T) {
	data, err := os.ReadFile("../../../calibration/oracles/lang-library/lp2-53a/record.json")
	if err != nil {
		t.Fatal(err)
	}
	var r patchRecord
	if err := json.Unmarshal(data, &r); err != nil {
		t.Fatal(err)
	}
	refused := 0
	for reason, n := range r.Refused {
		if reason != view.PatchBinary {
			t.Errorf("git applied %d patches that were refused as %s", n, reason)
		}
		refused += n
	}
	if len(r.Subjects) < 3 || r.Patches < 300 || r.Agree+refused != r.Patches || r.Added < 30 || r.Deleted < 30 ||
		r.Renamed < 30 || r.NoNewline < 30 || r.Changed < 100 || r.BothRefused != r.Changed {
		t.Errorf("record misses the bar: %+v", r)
	}
	t.Run("live", patchAgainstGit)
}

func patchAgainstGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	repo := t.TempDir()
	git := func(args ...string) []byte {
		t.Helper()
		// Without these two a commit may start maintenance in the background, which
		// adds and removes files while the test copies the folder.
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "maintenance.auto=false", "-c", "gc.auto=0", "-c", "user.name=t", "-c", "user.email=t@example.com",
			"-c", "core.autocrlf=false", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return out
	}
	write := func(name, data string, mode os.FileMode) {
		t.Helper()
		full := filepath.Join(repo, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(data), mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(full, mode); err != nil {
			t.Fatal(err)
		}
	}
	long := strings.Repeat("line\n", 20)
	git("init", "-q")
	write("keep/a", "head\n"+long+"tail", 0o644)
	write("gone/b", "b\n", 0o644)
	write("move", long, 0o644)
	write("run", "#!/bin/sh\n", 0o644)
	write("turn", "t\n", 0o644)
	git("add", "-A")
	git("commit", "-q", "-m", "one")
	base := t.TempDir()
	if err := os.CopyFS(base, os.DirFS(repo)); err != nil {
		t.Fatal(err)
	}
	write("keep/a", "HEAD\n"+long+"TAIL", 0o644)
	write("new \"q\"\té", "n", 0o644)
	write("none", "", 0o644)
	write("run", "#!/bin/sh\n", 0o755)
	for _, name := range []string{"gone/b", "move", "turn"} {
		if err := os.Remove(filepath.Join(repo, name)); err != nil {
			t.Fatal(err)
		}
	}
	write("moved", long+"more\n", 0o644)
	if err := os.Symlink("keep/a", filepath.Join(repo, "turn")); err != nil {
		t.Skip("no symlinks")
	}
	git("add", "-A")
	git("commit", "-q", "-m", "two")
	got, err := view.PatchTree(os.DirFS(base), git("diff", "-M", "--binary", "HEAD~1", "HEAD"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(repo, ".git")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(base, ".git")); err != nil {
		t.Fatal(err)
	}
	if digest(t, got) != digest(t, os.DirFS(repo)) {
		t.Error("patched tree differs from the tree git committed")
	}
}
