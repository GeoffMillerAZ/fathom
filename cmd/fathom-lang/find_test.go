package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func treeViewCommand(input string, args ...string) (string, string, int) {
	var out, errw bytes.Buffer
	code := run(context.Background(), args, strings.NewReader(input), &out, &errw)
	return out.String(), errw.String(), code
}

func TestLX4FindJSONLinesGoldenAndLimits(t *testing.T) {
	root := t.TempDir()
	write(t, root, "z.go", "package fixture\nfunc Alpine() {}\n")
	write(t, root, "a.go", "package fixture\nfunc Alpha() {}\nfunc AlphaTwo() {}\n")
	write(t, root, ".git/ignored", "metadata\n")
	args := []string{"find", "-root", root, "-dialect", "go", "-kind", "function", "-max", "2", "Alpha"}
	out, errw, code := treeViewCommand("", args...)
	if code != 0 {
		t.Fatalf("find exit %d: %s", code, errw)
	}
	checkGolden(t, "find.jsonl", []byte(out))
	if err := validateRows(validator(t, "find"), out); err != nil {
		t.Fatal(err)
	}
	other, _, _ := treeViewCommand("", args...)
	if other != out {
		t.Fatal("equal tree and query gave different bytes")
	}
	out, errw, code = treeViewCommand("", "find", "-root", root, "-max", "1", "Al*")
	if code != 0 || !strings.Contains(out, `"name":"Alpha"`) || !strings.Contains(out, `"match":"glob"`) ||
		!strings.Contains(out, `"truncated":true`) || strings.Contains(out, `"name":"Alpine"`) {
		t.Fatalf("glob cap exit %d: %s\n%s", code, errw, out)
	}
	if _, _, exit := treeViewCommand("", "find", "["); exit != 2 {
		t.Fatalf("invalid glob exit = %d", exit)
	}
}

func TestLX4FindSummaryKeepsInvalidPathIdentities(t *testing.T) {
	const first = "name-\xfe"
	const second = "name-\xff"
	tree := fstest.MapFS{
		first:  {Mode: os.ModeSymlink},
		second: {Mode: os.ModeSymlink},
	}
	got := view.ReadTree(t.Context(), tree, view.TreeOptions{})
	if len(got.Skipped) != 2 || got.Skipped[0].Path != first || got.Skipped[1].Path != second {
		t.Fatalf("tree lost written skip paths: %+v", got.Skipped)
	}
	raw, err := json.Marshal(findSummary{SchemaVersion: 1, Row: "summary", Skipped: got.Skipped, FilesSkipped: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err := validateRows(validator(t, "find"), string(raw)+"\n"); err != nil {
		t.Fatal(err)
	}
	var report struct {
		Skipped []struct {
			Path      string `json:"path"`
			PathBytes []byte `json:"path_bytes"`
		} `json:"skipped"`
	}
	if err := json.Unmarshal(raw, &report); err != nil || len(report.Skipped) != 2 ||
		report.Skipped[0].Path == report.Skipped[1].Path ||
		string(report.Skipped[0].PathBytes) != first || string(report.Skipped[1].PathBytes) != second {
		t.Fatalf("skip paths lost their byte identities: %s", raw)
	}
}

func TestLX4RootUsesWrittenTraversal(t *testing.T) {
	base := t.TempDir()
	write(t, base, "marker", "regular file")
	write(t, base, "src/a.go", "package example\nfunc Original() {}\n")
	root := base + "/marker/../src"
	if info, err := os.Stat(root); err == nil && info.IsDir() {
		t.Skip("the platform resolves this traversal before opening the file")
	}
	out, errw, code := treeViewCommand("", "find", "-root", root, "Original")
	if code != 1 || out != "" || !strings.Contains(errw, "opening tree root") {
		t.Errorf("invalid root admitted: exit %d, stderr %q, output %s", code, errw, out)
	}
}

func TestLX4ExactViewsWithholdRecoveredSymbols(t *testing.T) {
	root := t.TempDir()
	write(t, root, "broken.tf", "variable \"candidate_marker\" {\n  default = \"one\"\n  default = \"two\"\n}\n")
	out, errw, code := treeViewCommand("", "find", "-root", root, "-dialect", "terraform", "var.candidate_marker")
	if code != 1 {
		t.Fatalf("partial find exit %d: %s", code, errw)
	}
	if strings.Count(out, "\n") != 1 || strings.Contains(out, "candidate_marker") {
		t.Errorf("find should emit only the partial summary: %s", out)
	}
	var summary findSummary
	if err := json.Unmarshal([]byte(out), &summary); err != nil {
		t.Fatal(err)
	}
	if summary.Row != "summary" || !reflect.DeepEqual(summary.Skipped, []linkSkip{{Path: "broken.tf", Reason: "unreadable"}}) {
		t.Fatalf("find should disclose the incomplete file: %+v", summary)
	}
}
