package main

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

// LX-53b fixtures: files whose grammar could not fit one statement.
const (
	lx53bFlaggedTS = "export function kept(a: number) {\n  return a\n}\nexport const broken: = ;\n"
	lx53bFlaggedJS = "function kept(a) {\n  return a\n}\nconst broken = ;\n"
	lx53bCleanTS   = "export function clean(a: number) {\n  return a\n}\n"
	lx53bFlaggedDF = "FROM alpine\nRUN [\"unterminated\n"
)

type lx53bFindSummary struct {
	Row       string `json:"row"`
	Truncated bool   `json:"truncated"`
	Skipped   []struct {
		Path   string `json:"path"`
		Reason string `json:"reason"`
	} `json:"skipped"`
	Unfit []struct {
		Path   string `json:"path"`
		Reason string `json:"reason"`
	} `json:"unfit"`
}

func lx53bFind(t *testing.T, args ...string) (rows []map[string]any, summary lx53bFindSummary, raw, errw string, code int) {
	t.Helper()
	raw, errw, code = treeViewCommand("", append([]string{"find"}, args...)...)
	if err := validateRows(validator(t, "find"), raw); err != nil {
		t.Fatalf("find output does not validate: %v\n%s", err, raw)
	}
	lines := strings.Split(strings.TrimSuffix(raw, "\n"), "\n")
	for _, l := range lines[:len(lines)-1] {
		var row map[string]any
		if err := json.Unmarshal([]byte(l), &row); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row)
	}
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &summary); err != nil || summary.Row != "summary" {
		t.Fatalf("last row %q: %v", lines[len(lines)-1], err)
	}
	return rows, summary, raw, errw, code
}

func lx53bPaths(rows []map[string]any) map[string]bool {
	out := map[string]bool{}
	for _, r := range rows {
		out[r["path"].(string)] = true
	}
	return out
}

// N-D5, N-B3: find keeps printing the matches of a flagged file, lists each
// flagged file it read and its -dialect filter admits under unfit with reason
// unfit-syntax, even when -max cut the matches short, and exits as an
// incomplete tree read with a message that names the list. A filter that
// leaves the file out lists nothing and keeps the exit. A tree with no
// flagged file prints no unfit list.
func TestFindListsUnfitSyntaxFiles(t *testing.T) {
	root := t.TempDir()
	write(t, root, "web/a.ts", lx53bFlaggedTS)
	write(t, root, "web/b.js", lx53bFlaggedJS)
	write(t, root, "web/c.ts", lx53bCleanTS)
	write(t, root, "Dockerfile", lx53bFlaggedDF)
	write(t, root, "z.go", "package z\nfunc kept() {}\n")

	rows, sum, raw, errw, code := lx53bFind(t, "-root", root, "kept")
	if code != 1 || !strings.Contains(errw, "unfit") {
		t.Fatalf("exit %d, stderr %q; want the incomplete exit naming unfit", code, errw)
	}
	if got := lx53bPaths(rows); !got["web/a.ts"] || !got["web/b.js"] || !got["z.go"] {
		t.Errorf("matches of flagged files dropped: %v", got)
	}
	want := []string{"web/a.ts", "web/b.js"}
	if len(sum.Unfit) != len(want) {
		t.Fatalf("unfit %+v, want %v\n%s", sum.Unfit, want, raw)
	}
	for i, u := range sum.Unfit {
		if u.Path != want[i] || u.Reason != "unfit-syntax" {
			t.Errorf("unfit[%d] = %+v, want %s unfit-syntax", i, u, want[i])
		}
	}
	if len(sum.Skipped) != 0 {
		t.Errorf("a flagged file is not skipped: %+v", sum.Skipped)
	}
	if !strings.Contains(raw, `"skipped":[],"unfit":[`) {
		t.Errorf("unfit is not beside skipped: %s", raw)
	}

	// -max cuts the matches short: the list still holds every flagged file.
	_, sum, _, _, code = lx53bFind(t, "-root", root, "-max", "1", "kept")
	if code != 1 || !sum.Truncated || len(sum.Unfit) != 2 {
		t.Errorf("-max 1: exit %d truncated %v unfit %+v", code, sum.Truncated, sum.Unfit)
	}

	// The filter admits one flagged file: only it is listed.
	_, sum, _, _, code = lx53bFind(t, "-root", root, "-dialect", "javascript", "kept")
	if code != 1 || len(sum.Unfit) != 1 || sum.Unfit[0].Path != "web/b.js" {
		t.Errorf("-dialect javascript: exit %d unfit %+v", code, sum.Unfit)
	}

	// The filter leaves every flagged file out: no list, the baseline's exit.
	_, sum, raw, errw, code = lx53bFind(t, "-root", root, "-dialect", "go", "kept")
	if code != 0 || len(sum.Unfit) != 0 || strings.Contains(raw, `"unfit"`) {
		t.Errorf("-dialect go: exit %d (%s) unfit %+v\n%s", code, errw, sum.Unfit, raw)
	}

	// No match in a flagged file still lists it: the search read it.
	_, sum, _, _, code = lx53bFind(t, "-root", root, "nothing")
	if code != 1 || len(sum.Unfit) != 2 {
		t.Errorf("no match: exit %d unfit %+v", code, sum.Unfit)
	}

	clean := t.TempDir()
	write(t, clean, "web/c.ts", lx53bCleanTS)
	write(t, clean, "Dockerfile", lx53bFlaggedDF)
	_, _, raw, errw, code = lx53bFind(t, "-root", clean, "clean")
	if code != 0 || strings.Contains(raw, `"unfit"`) {
		t.Errorf("clean tree: exit %d (%s)\n%s", code, errw, raw)
	}
}

// N-D4, N-B2: at answers unknown on every line of a flagged file, with the
// candidate as a hint and touched not complete.
func TestAtFlaggedFileAnswersUnknown(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.ts", lx53bFlaggedTS)
	write(t, root, "c.ts", lx53bCleanTS)
	args := []string{"at", "-in-process", "-root", root}
	for line := 1; line <= 4; line++ {
		args = append(args, "a.ts:"+strconv.Itoa(line))
	}
	args = append(args, "c.ts:2")
	out, errw, code := runAt(t, args[1:]...)
	if code != 0 {
		t.Fatalf("at exit %d: %s", code, errw)
	}
	var doc struct {
		Queries []struct {
			Path      string          `json:"path"`
			Status    string          `json:"status"`
			Enclosing json.RawMessage `json:"enclosing"`
			Complete  bool            `json:"complete"`
		} `json:"queries"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	for _, q := range doc.Queries {
		switch q.Path {
		case "a.ts":
			if q.Status != "unknown" || q.Complete || string(q.Enclosing) == "null" {
				t.Errorf("flagged line: %+v", q)
			}
		case "c.ts":
			if q.Status != "found" || !q.Complete {
				t.Errorf("clean line: %+v", q)
			}
		}
	}
}

// N-D4: annotate follows the Index. Its reason for an unknown stays
// span-unavailable ("Known and not fixed here").
func TestAnnotateFlaggedFileAnswersUnknown(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.ts", lx53bFlaggedTS)
	write(t, root, "c.ts", lx53bCleanTS)
	out, _, code := treeViewCommand("a.ts:2\nc.ts:2\n", "annotate", "-root", root)
	if code != 1 {
		t.Errorf("annotate exit %d, want 1 for the unresolved flagged line", code)
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"status":"unknown"`) || !strings.Contains(lines[0], `"error":"span-unavailable"`) ||
		!strings.Contains(lines[1], `"status":"found"`) {
		t.Errorf("annotate rows:\n%s", out)
	}
}

// N-D6, N-B3a: the outline verb prints the count of a flagged honoured file in
// its text header and its JSON, and none for a Dockerfile.
func TestOutlinePrintsUnfitCount(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.ts", lx53bFlaggedTS)
	write(t, root, "c.ts", lx53bCleanTS)
	write(t, root, "Dockerfile", lx53bFlaggedDF)
	out, errw, code := treeViewCommand("", "outline", "-in-process", "-root", root, "a.ts", "c.ts", "Dockerfile")
	if code != 0 {
		t.Fatalf("outline exit %d: %s", code, errw)
	}
	var heads []string
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "# ") && strings.Contains(l, " dialect=") {
			heads = append(heads, l)
		}
	}
	if len(heads) != 3 || !strings.Contains(heads[0], " syntax_error_count=") || strings.Contains(heads[1], "syntax_error_count") ||
		strings.Contains(heads[2], "syntax_error_count") {
		t.Errorf("headers %q", heads)
	}
	out, errw, code = treeViewCommand("", "outline", "-in-process", "-format", "json", "-root", root, "a.ts", "c.ts", "Dockerfile")
	if code != 0 {
		t.Fatalf("outline json exit %d: %s", code, errw)
	}
	if err := validator(t, "outline")([]byte(out)); err != nil {
		t.Fatal(err)
	}
	if strings.Count(out, `"syntax_error_count":`) != 1 {
		t.Errorf("want the count on a.ts only:\n%s", out)
	}
}
