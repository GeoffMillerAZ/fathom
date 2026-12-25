package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLinksBroken seeds two trees with 8 missing references in the new one, 3
// of them old, one of which moved a line.
func TestLinksBroken(t *testing.T) {
	old, root := t.TempDir(), t.TempDir()
	write(t, old, "a.md", "[1](gone1.md)\n[2](gone2.md)\n[3](gone3.md)\n")
	write(t, old, "b.md", "[4](kept.md)\n")
	write(t, old, "kept.md", "kept\n")
	write(t, root, "a.md", "moved\n\n[1](gone1.md)\n[2](gone2.md)\n[3](gone3.md)\n[5](gone5.md)\n[6](gone6.md)\n")
	write(t, root, "b.md", "[4](kept.md)\n")
	write(t, root, "c.md", "[7](gone7.md)\n[8](gone8.md)\n[9](../outside.md)\n")
	if err := os.Symlink("b.md", filepath.Join(root, "alias.md")); err != nil {
		t.Fatal(err)
	}

	read := func(code int, args ...string) linksReport {
		t.Helper()
		args = append([]string{"links"}, args...)
		out, stderr, got := runCmd(t, args...)
		if got != code {
			t.Fatalf("%v exit %d, want %d: %s", args, got, code, stderr)
		}
		if again, _, _ := runCmd(t, args...); again != out {
			t.Errorf("%v is not byte-equal on rerun", args)
		}
		schema, _, _ := runCmd(t, "schema", "links")
		if err := schemaChecker(t, "links", []byte(schema))([]byte(out)); err != nil {
			t.Fatal(err)
		}
		var report linksReport
		if err := json.Unmarshal([]byte(out), &report); err != nil {
			t.Fatal(err)
		}
		return report
	}
	targets := func(r linksReport) string {
		var out []string
		for _, l := range r.Links {
			out = append(out, l.Target.Path)
		}
		return strings.Join(out, " ")
	}

	all := read(1, "-broken", "-root", root)
	if got := targets(all); got != "gone1.md gone2.md gone3.md gone5.md gone6.md kept.md gone7.md gone8.md" {
		t.Errorf("-broken lists %q", got)
	}
	if len(all.Undecided) != 1 || all.Undecided[0] != (linksUndecided{Family: "markdown", Reason: "outside-tree", Count: 1}) {
		t.Errorf("undecided %+v", all.Undecided)
	}
	if got := targets(read(1, "-broken", "-root", root, "-base", old)); got != "gone5.md gone6.md kept.md gone7.md gone8.md" {
		t.Errorf("-base lists %q", got)
	}

	sarif, stderr, code := runCmd(t, "links", "-broken", "-sarif", "-root", root, "-base", old)
	if code != 1 {
		t.Fatalf("sarif exit %d: %s", code, stderr)
	}
	if n := strings.Count(sarif, `"ruleId": "broken-link/markdown"`); n != 5 || strings.Contains(sarif, `"open"`) {
		t.Errorf("%d SARIF errors, want 5:\n%s", n, sarif)
	}
	for _, dir := range []string{root, old} {
		if strings.Contains(sarif, filepath.Base(filepath.Dir(dir))) {
			t.Errorf("SARIF names a local directory:\n%s", sarif)
		}
	}

	clean := t.TempDir()
	write(t, clean, "b.md", "[4](kept.md)\n")
	write(t, clean, "kept.md", "kept\n")
	if r := read(0, "-broken", "-root", clean); len(r.Links) != 0 || r.Undecided == nil {
		t.Errorf("clean tree %+v", r)
	}

	// An unread file exits 3 only when nothing is listed.
	write(t, clean, "locked.md", "x\n")
	if err := os.Chmod(filepath.Join(clean, "locked.md"), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(filepath.Join(clean, "locked.md")); err == nil {
		t.Skip("permissions do not bind this user")
	}
	bounded := []string{"-broken", "-root", clean}
	if r := read(3, bounded...); len(r.Skipped) != 1 || r.Skipped[0].Side != "" {
		t.Errorf("skipped %+v", r.Skipped)
	}
	if r := read(3, append(bounded, "-base", clean)...); len(r.Skipped) != 2 || r.Skipped[0].Side != "new" || r.Skipped[1].Side != "old" {
		t.Errorf("skipped %+v", r.Skipped)
	}
	sarif, _, _ = runCmd(t, append([]string{"links", "-sarif"}, bounded...)...)
	if strings.Count(sarif, `"kind": "open"`) != 1 {
		t.Errorf("want one open result:\n%s", sarif)
	}
	write(t, clean, "c.md", "[x](gone.md)\n")
	read(1, bounded...)

	for _, args := range [][]string{{"-sarif"}, {"-base", old}} {
		if out, _, code := runCmd(t, append([]string{"links"}, args...)...); code != 2 || out != "" {
			t.Errorf("links %v exit %d, want 2", args, code)
		}
	}
}
