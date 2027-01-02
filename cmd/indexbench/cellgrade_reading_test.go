package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/langcapgen"
)

// A table alone is not a test. An outdated table must not enable the
// cited tests, even if those tests would all pass.
func TestGradeCellMeasuredState(t *testing.T) {
	root := t.TempDir()
	write := func(rel, src string) {
		t.Helper()
		file := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const registry = `{
        "defaults":{"read":"not read","span":"not measured"},
        "builtin_read":{"name":"read","state":"proven","scope":"sample","reason":"read",
            "evidence":[{"path":"p/a_test.go","test":"TestRead"}]},
        "graded_dialects":["x"],
        "evidence":[{"dialects":["x"],"name":"span","reading":"range_counts",
            "scope":"sample","reason":"native spans","evidence":[
                {"path":"docs/bench/readings/sample.json"},{"path":"p/a_test.go","test":"TestSpan"}]}]}`
	const reading = "docs/bench/readings/sample.json"
	const full = `{"dialect":"x","counts":{"range_eligible":2,"range_ok":2}}`
	const matrix = "pkg/lang/capabilities.json"
	write(cellEvidencePath, registry)
	write("p/a_test.go", "package p\nfunc TestRead() {}\nfunc TestSpan() {}\n")
	write(reading, full)
	generate := func() {
		t.Helper()
		b, err := langcapgen.Generate(os.DirFS(root))
		if err != nil {
			t.Fatal(err)
		}
		write(matrix, string(b))
	}
	grade := func(exit int, reason string, run bool) {
		t.Helper()
		n := 0
		res := GradeCell(root, "x", "span", CellGradeOptions{}, func(dir string, args []string) ([]byte, int, error) {
			n++
			if dir != root || !slices.Equal(args, []string{"go", "test", "-count=1", "-v", "-run", "^(TestSpan)$", "./p"}) {
				t.Fatalf("unexpected test %v", args)
			}
			return []byte("=== RUN   TestSpan\n--- PASS: TestSpan (0.00s)\nok\n"), 0, nil
		})
		if res.Exit != exit || !strings.Contains(res.Report, reason) || run != (n == 1) || n > 1 {
			t.Errorf("want exit %d, %q, run %t. Got exit %d, %d commands, %s", exit, reason, run, res.Exit, n, res.Report)
		}
	}
	generate()
	grade(0, "pass x/span", true)
	write(reading, `{"dialect":"x","counts":{"range_eligible":2,"range_ok":1}}`)
	grade(2, "stale", false)
	generate()
	grade(2, "state is partial", false)
	write(reading, `{"dialect":"other","counts":{"range_eligible":2,"range_ok":2}}`)
	grade(2, "evidence", false)
	write(reading, full)
	write(cellEvidencePath, strings.Replace(registry, `,{"path":"p/a_test.go","test":"TestSpan"}`, "", 1))
	generate()
	grade(2, "names no test", false)
	write(matrix, "")
	grade(2, "stale", false)

	// A path that resembles a level receipt cannot supply its own state.
	// A real level measurement still requires the live lang-loop comparison.
	const level = "docs/bench/readings/lang/x.json"
	withLevel := strings.Replace(registry, reading, level, 1)
	write(cellEvidencePath, withLevel)
	write(level, full)
	generate()
	ranLoop := false
	result := GradeCell(root, "x", "span", CellGradeOptions{}, func(_ string, args []string) ([]byte, int, error) {
		if slices.Contains(args, "lang-loop") {
			ranLoop = true
			return []byte("  delta level_met L1 -> L1; metrics: \nconfirmed x/span against docs/bench/readings/lang/x.json\n"), 0, nil
		}
		return []byte("=== RUN   TestSpan\n--- PASS: TestSpan (0.00s)\nok\n"), 0, nil
	})
	if result.Exit != 0 || !ranLoop {
		t.Fatalf("level comparison not run: %v", result)
	}
	write(cellEvidencePath, strings.Replace(withLevel, `"reading":"range_counts",`, "", 1))
	grade(2, "state is not known", false)
}
