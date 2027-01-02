package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestWalkRootAlias(t *testing.T) {
	root := writeTree(t, map[string]string{
		"chart/Chart.yaml":         "apiVersion: v2\nname: demo\nversion: 1.0.0\n",
		"chart/templates/job.yaml": "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: {{ include \"missing\" . }}\n",
		".git/config":              "excluded",
	})
	outside := writeTree(t, map[string]string{"hidden": "excluded"})
	alias := filepath.Join(t.TempDir(), "checkout")
	if err := os.Symlink(root, alias); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
	for target, name := range map[string]string{outside: "nested", filepath.Join(outside, "hidden"): "leaf"} {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"chart/Chart.yaml", "chart/templates/job.yaml"}
	for _, dir := range []string{root, alias} {
		if got, err := walkRoot(dir); err != nil || !slices.Equal(got, want) {
			t.Errorf("walkRoot(%q) = %v, %v, want %v", dir, got, err, want)
		}
	}
	for _, mode := range [][]string{nil, {"-in-process"}} {
		args := append([]string{"extract", "-root", alias, "-walk"}, mode...)
		output, stderr, code := runCmd(t, append(args, want[1])...)
		var doc struct {
			Files []struct {
				Path   string
				Result struct{ Dialect string }
			}
		}
		if code != 0 || json.Unmarshal([]byte(output), &doc) != nil || len(doc.Files) != 1 || doc.Files[0].Result.Dialect != "helm" || doc.Files[0].Path != want[1] || strings.Contains(output, root) {
			t.Errorf("extract %v: code %d, files %+v, stderr %s", mode, code, doc.Files, stderr)
		}
	}
}

func TestWalkRootBrokenAlias(t *testing.T) {
	dir := t.TempDir()
	alias := filepath.Join(dir, "checkout")
	if err := os.Symlink(filepath.Join(dir, "private-target"), alias); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
	if paths, err := walkRoot(alias); err == nil {
		t.Fatalf("broken root returned %v without an error", paths)
	}
	_, stderr, code := runCmd(t, "extract", "-root", alias, "-walk", "job.yaml")
	if code == 0 || strings.Contains(stderr, "private-target") {
		t.Fatalf("missing root code %d, stderr %q", code, stderr)
	}
}

func TestWalkRootGitAlias(t *testing.T) {
	root := writeTree(t, map[string]string{".git/config": "excluded"})
	dotgit := filepath.Join(root, ".git")
	alias := filepath.Join(t.TempDir(), "metadata")
	if err := os.Symlink(dotgit, alias); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
	for _, dir := range []string{dotgit, alias} {
		if got, err := walkRoot(dir); err != nil || len(got) != 0 {
			t.Errorf("walkRoot(%q) = %v, %v, want no git metadata", dir, got, err)
		}
	}
}
