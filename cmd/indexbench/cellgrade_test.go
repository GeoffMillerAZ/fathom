package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The three proven cells are graded by their real evidence tests. The faulted
// run builds the same tests with one extractor line replaced through
// go test -overlay, so no source file changes.
func TestGradeCellProvenCellsAndSeededFaults(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	status := func() string {
		out, err := exec.Command("git", "-C", root, "status", "--porcelain").Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	before := status()
	for _, fact := range []string{"fingerprint", "docspan", "refline"} {
		t.Run(fact, func(t *testing.T) {
			res := GradeCell(root, "go", fact, CellGradeOptions{}, execRunner)
			if res.Exit != 0 {
				t.Fatalf("proven cell: exit %d\n%s", res.Exit, res.Report)
			}
			overlay := seedFault(t, root, fact)
			res = GradeCell(root, "go", fact, CellGradeOptions{}, func(dir string, argv []string) ([]byte, int, error) {
				argv = slices.Insert(slices.Clone(argv), 2, "-overlay="+overlay)
				return execRunner(dir, argv)
			})
			if res.Exit != 1 || !strings.Contains(res.Report, "miss") {
				t.Fatalf("faulted cell: exit %d\n%s", res.Exit, res.Report)
			}
		})
	}
	if after := status(); after != before {
		t.Fatalf("the tree changed:\n%s", after)
	}
}

// seedFault writes an overlay that breaks the extractor of one fact.
func seedFault(t *testing.T, root, fact string) string {
	t.Helper()
	faults := map[string]struct{ file, old, new string }{
		"fingerprint": {"internal/extractor/gofingerprint.go", "return g.withheld(WithheldSharedSpec)", "return g.withheld(WithheldImplicitRepeat)"},
		"docspan":     {"pkg/lang/docspan_go.go", "= sp.start, sp.end", "= sp.start, sp.start"},
		"refline":     {"internal/extractor/goextract.go", "fset.PositionFor(pos, false).Line)", "fset.PositionFor(pos, false).Line+1)"},
	}
	f := faults[fact]
	src := filepath.Join(root, f.file)
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if f.old == "" || strings.Count(string(b), f.old) != 1 {
		t.Fatalf("fault site for %s is not unique in %s", fact, f.file)
	}
	dir := t.TempDir()
	mutant := filepath.Join(dir, filepath.Base(src))
	overlay := filepath.Join(dir, "overlay.json")
	doc, err := json.Marshal(map[string]map[string]string{"Replace": {src: mutant}})
	if err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string][]byte{mutant: []byte(strings.Replace(string(b), f.old, f.new, 1)), overlay: doc} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return overlay
}

// A temporary tree and a fake runner hold the verdict rules.
func TestGradeCellVerdicts(t *testing.T) {
	root := t.TempDir()
	write := func(path, body string) {
		t.Helper()
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(cellEvidencePath, `{"evidence":[
		{"dialects":["x"],"name":"a","state":"proven","evidence":[{"path":"p/a_test.go","test":"TestA"}]},
		{"dialects":["x"],"name":"span","evidence":[{"path":"docs/bench/readings/lang/x.json"},{"path":"p/a_test.go","test":"TestA"}]},
		{"dialects":["x"],"name":"only","evidence":[{"path":"docs/bench/readings/lang/x.json"}]},
		{"dialects":["x"],"name":"short","evidence":[{"path":"docs/bench/readings/lang/x.json"}]},
		{"dialects":["x"],"name":"open","state":"unmeasured","evidence":[{"path":"p/a_test.go","test":"TestA"}]},
		{"dialects":["x"],"name":"untyped","evidence":[{"path":"p/a_test.go","test":"TestA"}]},
		{"dialects":["x"],"name":"none","state":"proven","evidence":[{"path":"docs/n.md"}]}]}`)
	write("pkg/lang/capabilities.json", `{"dialects":{"x":[{"name":"span","state":"proven"},{"name":"only","state":"proven"},{"name":"short","state":"partial"}]}}`)
	const passed = "=== RUN   TestA\n--- PASS: TestA (0.00s)\nok\n"
	const failed = "=== RUN   TestA\n=== RUN   TestA/one\n    a_test.go:7: SECRET\n--- FAIL: TestA (0.00s)\n    --- FAIL: TestA/one (0.00s)\nFAIL\n"
	const loopOK = "  delta level_met L1 -> L1; metrics: \n"
	for _, c := range []struct {
		name, fact, test, loop string
		testExit, loopExit     int
		exit                   int
		want                   []string
	}{
		{"pass", "a", passed, "", 0, 0, 0, []string{"pass x/a"}},
		{"fail", "a", failed, "", 1, 0, 1, []string{"miss x/a", "TestA: 1", "TestA/one", "p/a_test.go:7"}},
		{"skipped", "a", "--- SKIP: TestA (0.00s)\n", "", 0, 0, 2, []string{"unknown"}},
		{"not run", "a", "testing: warning: no tests to run\nok\n", "", 0, 0, 2, []string{"unknown"}},
		{"build", "a", "# p\np/a.go:3:4: SECRET\nFAIL p [build failed]\n", "", 1, 0, 1, []string{"build: 1", "a.go:3:4"}},
		{"setup", "a", "FAIL p [setup failed]\n", "", 1, 0, 2, []string{"unknown"}},
		{"no entry", "gone", "", "", 0, 0, 2, []string{"no evidence entry"}},
		{"no test", "none", "", "", 0, 0, 2, []string{"no test"}},
		{"reading only", "only", "", loopOK, 0, 0, 0, []string{"pass x/only"}},
		{"unproven", "open", passed, "", 0, 0, 2, []string{"state is unmeasured"}},
		{"derived partial", "short", "", loopOK, 0, 0, 2, []string{"state is partial"}},
		{"untyped", "untyped", passed, "", 0, 0, 2, []string{"state is not known"}},
		{"level pass", "span", passed, loopOK, 0, 0, 0, []string{"pass x/span"}},
		{"level miss", "span", passed, loopOK + "  top mismatch classes:\n    missing kind: 2\nregression: L1 good -> unmet\n", 0, 1, 1, []string{"missing kind: 2", "L1 good -> unmet"}},
		{"oracle skipped", "span", passed, loopOK + "  skip s / tool: tool t not installed\nregression: L1 good -> unmet\n", 0, 1, 2, []string{"oracle"}},
		{"no committed reading", "span", passed, "  delta: no committed reading\n", 0, 0, 2, []string{"unknown"}},
		{"loop error", "span", passed, "lang-loop: SECRET\n", 0, 1, 2, []string{"unknown"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			res := GradeCell(root, "x", c.fact, CellGradeOptions{}, func(_ string, argv []string) ([]byte, int, error) {
				if slices.Contains(argv, "lang-loop") {
					if slices.Contains(argv, "-write") || slices.Contains(argv, "WRITE=1") {
						t.Fatal("the comparison must not write")
					}
					return []byte(c.loop), c.loopExit, nil
				}
				return []byte(c.test), c.testExit, nil
			})
			if res.Exit != c.exit {
				t.Fatalf("exit %d, want %d\n%s", res.Exit, c.exit, res.Report)
			}
			for _, w := range c.want {
				if !strings.Contains(res.Report, w) {
					t.Errorf("report lacks %q:\n%s", w, res.Report)
				}
			}
			if strings.Contains(res.Report, "SECRET") {
				t.Errorf("report carries a message:\n%s", res.Report)
			}
		})
	}
	var long strings.Builder
	for i := range 3 {
		long.WriteString("=== RUN   TestA\n--- FAIL: TestA/" + strings.Repeat("n", 2000) + strconv.Itoa(i) + " (0.00s)\n")
	}
	res := GradeCell(root, "x", "a", CellGradeOptions{}, func(string, []string) ([]byte, int, error) { return []byte(long.String()), 1, nil })
	if res.Exit != 1 || len(res.Report) > cellReportCap {
		t.Fatalf("exit %d, %d bytes", res.Exit, len(res.Report))
	}
}
