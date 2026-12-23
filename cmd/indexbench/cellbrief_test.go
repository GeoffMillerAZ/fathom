package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const cellBriefRoot = "../.."

func hugeDiff(string, []string) ([]byte, int, error) {
	one := "diff --git a/pkg/x.go b/pkg/x.go\n" + strings.Repeat("+\tline of the exemplar\n", 400)
	secret := "diff --git a/pkg/x_holdout.go b/pkg/x_holdout.go\n+secretsubject\n"
	// Recorded holdout subjects, named without the word.
	named := "diff --git a/pkg/libevent/y.go b/pkg/libevent/y.go\n+secretsubject\n" +
		"diff --git a/pkg/z.go b/pkg/z.go\n+// graded on gin-gonic/gin\n+dir := \"testdata/Crossbeam/src\"\n"
	return []byte(secret + named + one + "+read the Holdout subject\n" + one), 0, nil
}

func TestComposeCellBriefRecipes(t *testing.T) {
	m, err := LoadCapabilityMatrix(filepath.Join(cellBriefRoot, "pkg", "lang", "capabilities.json"))
	if err != nil {
		t.Fatal(err)
	}
	commit := regexp.MustCompile(`(?m)^Exemplar commit: [0-9a-f]{12}$`)
	cite := regexp.MustCompile("(?m)^- `([^` ]+_test\\.go)` `(Test\\w+)`")
	for _, fact := range m.Facts {
		raw, err := os.ReadFile(filepath.Join(cellBriefRoot, cellRecipeDir, fact+".md"))
		if err != nil {
			t.Errorf("%s has no recipe", fact)
			continue
		}
		if n := strings.Count(string(raw), "\n"); n > 40 {
			t.Errorf("%s: %d lines", fact, n)
		}
		if !commit.Match(raw) {
			t.Errorf("%s: no exemplar commit", fact)
		}
		cites := cite.FindAllStringSubmatch(string(raw), -1)
		if len(cites) != 2 {
			t.Errorf("%s: %d exemplar tests, want 2", fact, len(cites))
		}
		for _, c := range cites {
			src, err := os.ReadFile(filepath.Join(cellBriefRoot, c[1]))
			if err != nil || !strings.Contains(string(src), "func "+c[2]+"(") {
				t.Errorf("%s: %s is not in %s", fact, c[2], c[1])
			}
		}
	}
}

func TestComposeCellBriefOpenCells(t *testing.T) {
	m, err := LoadCapabilityMatrix(filepath.Join(cellBriefRoot, "pkg", "lang", "capabilities.json"))
	if err != nil {
		t.Fatal(err)
	}
	bands, err := LoadBands(filepath.Join(cellBriefRoot, "docs", "plans", "language-bringup.bands.json"))
	if err != nil {
		t.Fatal(err)
	}
	recorded := recordedHoldouts(t)
	n := 0
	for _, b := range bands.Bands {
		if b.ID != "A" && b.ID != "B" {
			continue
		}
		for _, d := range b.Dialects {
			for _, c := range m.Dialects[d] {
				if c.State != "partial" && c.State != "unmeasured" {
					continue
				}
				n++
				got, err := ComposeCellBrief(cellBriefRoot, d, c.Name, hugeDiff)
				if err != nil {
					t.Fatalf("%s/%s: %v", d, c.Name, err)
				}
				low := strings.ToLower(got)
				if len(got) > cellBriefCap || strings.Contains(low, "holdout") || strings.Contains(got, "secretsubject") {
					t.Fatalf("%s/%s: %d bytes or names a holdout", d, c.Name, len(got))
				}
				for _, name := range recorded {
					if name.MatchString(got) {
						t.Fatalf("%s/%s: names the holdout %s", d, c.Name, name)
					}
				}
				for _, want := range []string{"# cell " + d + "/" + c.Name, "state: " + c.State, "## Recipe", "+\tline of the exemplar", "truncated"} {
					if !strings.Contains(got, want) {
						t.Fatalf("%s/%s: no %q", d, c.Name, want)
					}
				}
				again, _ := ComposeCellBrief(cellBriefRoot, d, c.Name, hugeDiff)
				if again != got {
					t.Fatalf("%s/%s: not byte-equal", d, c.Name)
				}
			}
		}
	}
	if n == 0 {
		t.Fatal("no open cell")
	}
}

// recordedHoldouts reads the subject names and repository names of the
// committed holdout readings, apart from the code under test.
func recordedHoldouts(t *testing.T) []*regexp.Regexp {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(cellBriefRoot, "docs", "bench", "readings", "lang", "holdout", "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatal("no holdout reading")
	}
	var out []*regexp.Regexp
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Subjects []struct {
				Name string `json:"name"`
			} `json:"subjects"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		for _, s := range doc.Subjects {
			for _, n := range []string{s.Name, path.Base(s.Name)} {
				out = append(out, regexp.MustCompile(`(?i)(^|[^a-z0-9])`+regexp.QuoteMeta(n)+`($|[^a-z0-9])`))
			}
		}
	}
	return out
}

func TestComposeCellBriefNoHoldoutList(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"pkg/lang/capabilities.json": `{"dialects":{"go":[{"name":"unit","state":"unmeasured"}]}}`,
		cellRecipeDir + "/unit.md":   "Exemplar commit: 0123456789ab\n",
	} {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, list := range []string{"", "{", "{}"} {
		if list != "" {
			p := filepath.Join(root, "docs/bench/readings/lang/holdout/go.json")
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(list), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := ComposeCellBrief(root, "go", "unit", hugeDiff); err == nil || !strings.Contains(err.Error(), "holdout list") {
			t.Errorf("list %q: %v", list, err)
		}
	}
}

func TestComposeCellBriefGaps(t *testing.T) {
	failed := func(string, []string) ([]byte, int, error) { return nil, 0, errors.New("x") }
	got, err := ComposeCellBrief(cellBriefRoot, "go", "unit", failed)
	if err != nil || !strings.Contains(got, "exemplar diff unknown: ") {
		t.Fatalf("%v\n%s", err, got)
	}
	for _, c := range [][2]string{{"go", "nofact"}, {"nodialect", "unit"}, {"go", "read"}} {
		if _, err := ComposeCellBrief(cellBriefRoot, c[0], c[1], failed); err == nil {
			t.Errorf("%v composed a brief", c)
		}
	}
	var out, errOut bytes.Buffer
	if code := mainRun([]string{"cell-brief", "-dialect", "go"}, &out, &errOut); code != 2 {
		t.Fatalf("usage exit %d", code)
	}
}
