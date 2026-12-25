package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// driverBlock returns the body of the cookbook block opened by ```sh driver=NAME.
func driverBlock(t *testing.T, name string) string {
	t.Helper()
	doc, err := os.ReadFile(cookbookDoc)
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile("(?ms)^```sh driver=" + name + "\n(.*?)^```$").FindSubmatch(doc)
	if m == nil {
		t.Fatalf("the cookbook has no block driver=%s", name)
	}
	return string(m[1])
}

// The script and the two setup lines of the cookbook, run with real git and the built command.
func TestMergeDriverRecipeWithGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	bin := t.TempDir()
	if out, err := exec.Command("go", "build", "-o", filepath.Join(bin, "fathom-lang"), ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	if err := os.WriteFile(filepath.Join(bin, "splice-driver"), []byte(driverBlock(t, "script")), 0o755); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join("testdata", "merge_driver", name+".go"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	env := append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull,
		"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.com", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.com")

	// merge commits base, then each side on its own branch, merges them and returns shop.go and the exit code.
	merge := func(driver bool, base, ours, theirs string) (string, int) {
		t.Helper()
		repo := t.TempDir()
		run := func(name string, args ...string) (string, int) {
			cmd := exec.Command(name, args...)
			cmd.Dir, cmd.Env = repo, env
			out, err := cmd.CombinedOutput()
			if err != nil && cmd.ProcessState == nil {
				t.Fatal(err)
			}
			return string(out), cmd.ProcessState.ExitCode()
		}
		git := func(args ...string) {
			t.Helper()
			if out, code := run("git", args...); code != 0 {
				t.Fatalf("git %v: %s", args, out)
			}
		}
		commit := func(src string) {
			t.Helper()
			if err := os.WriteFile(filepath.Join(repo, "shop.go"), []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			git("add", "shop.go")
			git("commit", "-qm", "c")
		}
		git("init", "-q", "-b", "main")
		if driver {
			if out, code := run("sh", "-ec", driverBlock(t, "setup")); code != 0 {
				t.Fatalf("setup: %s", out)
			}
		}
		commit(base)
		git("checkout", "-qb", "side")
		commit(theirs)
		git("checkout", "-q", "main")
		commit(ours)
		_, code := run("git", "merge", "--no-commit", "--no-ff", "side")
		got, err := os.ReadFile(filepath.Join(repo, "shop.go"))
		if err != nil {
			t.Fatal(err)
		}
		return string(got), code
	}

	if _, code := merge(false, read("base"), read("ours"), read("theirs")); code != 1 {
		t.Fatalf("git alone: exit %d, want a conflict", code)
	}
	if got, code := merge(true, read("base"), read("ours"), read("theirs")); code != 0 || got != read("merged") {
		t.Errorf("driver: exit %d\n%s", code, got)
	}
	// A refusal leaves what git merge-file leaves: the conflict markers.
	got, code := merge(true, read("base"), read("ours_twice"), read("theirs_twice"))
	if code != 1 || !strings.Contains(got, "<<<<<<< ours\n") || !strings.Contains(got, ">>>>>>> theirs\n") {
		t.Errorf("refusal: exit %d\n%s", code, got)
	}
	// splice refuses a changed package name. merge-file merges it, so the driver adds no conflict.
	renamed := strings.Replace(read("base"), "package shop", "package store", 1)
	added := read("ours")
	got, code = merge(true, read("base"), renamed, added)
	if code != 0 || !strings.Contains(got, "package store") || !strings.Contains(got, "func Ours") {
		t.Errorf("fallback: exit %d\n%s", code, got)
	}
}
