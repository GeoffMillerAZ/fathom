package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestRolesPrintsOneRuledRowPerFile(t *testing.T) {
	root := t.TempDir()
	for name, src := range map[string]string{"a.go": "package a\n", "a_test.go": "package a\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, stderr, code := runCmd(t, "roles", "-root", root)
	want := `{"schema_version":1,"row":"file","path":"a.go","role":"source","rule":"default-source","fan_in":1,"fan_in_rank":1}
{"schema_version":1,"row":"file","path":"a_test.go","role":"test","rule":"E5","fan_in":0}
`
	if code != 0 || !strings.HasPrefix(out, want) {
		t.Fatalf("roles exit %d: %s\n%s", code, stderr, out)
	}
	if err := validateRows(validator(t, "roles"), out); err != nil {
		t.Fatal(err)
	}
	if _, _, code := runCmd(t, "roles", "extra"); code != 2 {
		t.Errorf("an argument exits %d, want 2", code)
	}
}

func TestRolesNamesTestUnits(t *testing.T) {
	root := t.TempDir()
	for name, src := range map[string]string{
		"pytest.ini":       "[pytest]\n",
		"test_a.py":        "def test_a():\n    pass\n",
		"test_b.py":        "x = 1\n",
		"jest.config.json": "{}",
		"c.test.ts":        "",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, stderr, code := runCmd(t, "roles", "-root", root)
	if code != 0 {
		t.Fatalf("roles exit %d: %s", code, stderr)
	}
	for name, want := range map[string]string{
		"test_a.py": `"test_unit":{"runner":"pytest","dir":".","config":"pytest.ini"}`,
		"test_b.py": `"test_unit_unknown":"no test that is certainly collected"`,
		"c.test.ts": `"test_unit":{"runner":"jest","dir":".","config":"jest.config.json"}`,
	} {
		_, row, found := strings.Cut(out, `"path":"`+name+`"`)
		row, _, _ = strings.Cut(row, "\n")
		if !found || !strings.Contains(row, want) {
			t.Errorf("%s: %s, want %s", name, row, want)
		}
	}
	if err := validateRows(validator(t, "roles"), out); err != nil {
		t.Fatal(err)
	}
}

func decodeRoleRows(t *testing.T, out string) (map[string]roleFileRow, rolesSummaryRow) {
	t.Helper()
	if err := validateRows(validator(t, "roles"), out); err != nil {
		t.Fatal(err)
	}
	files := map[string]roleFileRow{}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for _, line := range lines[:len(lines)-1] {
		var file roleFileRow
		if err := json.Unmarshal([]byte(line), &file); err != nil || file.Row != "file" {
			t.Fatalf("file: %s (%v)", line, err)
		}
		files[file.Path] = file
	}
	var summary rolesSummaryRow
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &summary); err != nil || summary.Row != "summary" {
		t.Fatalf("summary: %s (%v)", out, err)
	}
	return files, summary
}

func rolesTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, src := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestRolesEntryPointsAndPartialGraph(t *testing.T) {
	const ci = ".github/workflows/ci.yml"
	root := rolesTree(t, map[string]string{
		ci:          "on: push\njobs:\n  build:\n    runs-on: linux\n    steps: [{run: build}]\n  ship:\n    needs: build\n    runs-on: linux\n    steps: [{run: ship}]\n",
		"broken.go": "package main\nfunc broken( {\n",
		"main.go":   "package main\nfunc main() {}\n",
	})
	out, stderr, code := runCmd(t, "roles", "-root", root)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	files, summary := decodeRoleRows(t, out)
	if got := files[ci].EntryPoints; len(got) != 1 || got[0].Kind != "workflow-entry-job" || got[0].Name != "build" || got[0].Line != 3 {
		t.Errorf("workflow: %+v", got)
	}
	if got := files["main.go"].EntryPoints; len(got) != 1 || got[0].Kind != "go-main" {
		t.Errorf("main: %+v", got)
	}
	if !slices.Contains(files["broken.go"].EntryUnknown, "parse error") || summary.FanIn != "partial" || !slices.Contains(summary.FanInUnknown, "parse-error") {
		t.Errorf("missing uncertainty: %s", out)
	}
}

func TestRolesSkipsDoNotBecomeFreshReads(t *testing.T) {
	root := rolesTree(t, map[string]string{"a.go": "package a\n", "main.go": "package main\nfunc main() {}\n", "pytest.ini": "[pytest]\n", "test_a.py": "def test_a(): pass\n"})
	// The ten-byte first file needs one more byte of budget to observe EOF.
	for _, tc := range []struct {
		flag, value, reason string
		read                int
	}{
		{"-max-files", "1", "file-limit", 1},
		{"-max-bytes", "10B", "byte-limit", 0},
		{"-max-bytes", "11B", "byte-limit", 1},
	} {
		t.Run(tc.reason+"-"+tc.value, func(t *testing.T) {
			out, stderr, code := runCmd(t, "roles", "-root", root, tc.flag, tc.value)
			if code != 1 || !strings.Contains(stderr, tc.reason) {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			files, summary := decodeRoleRows(t, out)
			if f := files["main.go"]; len(f.EntryPoints) != 0 || len(f.EntryUnknown) == 0 {
				t.Errorf("entry read past limit: %+v", f)
			}
			if f := files["test_a.py"]; f.TestUnit != nil || f.TestUnitUnknown == "" {
				t.Errorf("configuration read past limit: %+v", f)
			}
			if summary.FilesRead != tc.read || summary.FanIn != "partial" || !slices.Contains(summary.FanInUnknown, "not-read") {
				t.Errorf("summary %+v", summary)
			}
		})
	}
}

func TestRolesGraphFailureKeepsClassifications(t *testing.T) {
	root := rolesTree(t, map[string]string{"main.go": "package main\nfunc main() {}\n", "main_test.go": "package main\n"})
	repo := os.DirFS(root)
	report := view.ClassifyFiles(t.Context(), repo, view.TreeOptions{})
	cause := errors.New("unavailable graph with internal diagnostics")
	var out strings.Builder
	err := writeRoles(t.Context(), &out, repo, report, graphLoaded{}, cause)
	if !errors.Is(err, cause) || strings.Contains(out.String(), "internal diagnostics") {
		t.Fatalf("graph failure: %v, %q", err, out.String())
	}
	files, summary := decodeRoleRows(t, out.String())
	if len(files) != 2 || files["main.go"].Role != "source" || files["main_test.go"].Role != "test" || summary.FanIn != "partial" || !slices.Equal(summary.FanInUnknown, []string{"not-read"}) {
		t.Fatalf("lost classifications or reported a complete graph: %s", out.String())
	}
	for _, f := range files {
		if f.FanIn != nil || f.FanInRank != 0 || len(f.EntryPoints) != 0 || !slices.Equal(f.EntryUnknown, []string{"not read by the graph"}) {
			t.Errorf("graph result on failure: %+v", f)
		}
	}
}
