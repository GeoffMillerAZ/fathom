package change_test

import (
	"cmp"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
)

// splicePyDigest pins the cases.json that lp2-64c/record.py writes.
const splicePyDigest = "3b77c28c2c4073e4eb7c363a6445976b9a5ee20d4471e9ff6c0f94a261f95a17"

// The bar of LP2-64c beyond that of LP2-64b.
const splicePyResolved = 10

const splicePyOracle = "../../../calibration/oracles/lang-library/lp2-64c/oracle.py"

// The oracle ignores the order of functions and classes and no other order.
func TestSplicePythonOracleSeesOrder(t *testing.T) {
	python := splicePython()
	if _, err := exec.LookPath(python); err != nil {
		t.Skipf("no %s", python)
	}
	const src = "a = 1\nb = 2\n\n\ndef f():\n    pass\n\n\nclass C:\n    x = 1\n\n    def m(self):\n        pass\n\n    y = 2\n"
	cases := []struct {
		old, new string
		same     bool
	}{
		{"def f():\n    pass\n\n\nclass C:\n    x = 1\n\n    def m(self):\n        pass\n\n    y = 2\n", "class C:\n    x = 1\n\n    def m(self):\n        pass\n\n    y = 2\n\n\ndef f():\n    pass\n", true},
		{"a = 1\nb = 2\n", "b = 2\na = 1\n", false},
		{"b = 2\n\n\ndef f():\n    pass\n", "\n\ndef f():\n    pass\n\n\nb = 2\n", false},
		{"a = 1\nb = 2\n\n\ndef f():\n    pass\n", "def f():\n    pass\n\n\na = 1\nb = 2\n", false},
		{"    x = 1\n\n    def m(self):\n        pass\n", "    def m(self):\n        pass\n\n    x = 1\n", false},
	}
	var pairs [][2]string
	dir := t.TempDir()
	want := filepath.Join(dir, "want.py")
	if err := os.WriteFile(want, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		have := filepath.Join(dir, strconv.Itoa(i)+".py")
		if err := os.WriteFile(have, []byte(strings.Replace(src, c.old, c.new, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		pairs = append(pairs, [2]string{have, want})
	}
	for i, verdict := range pythonVerdicts(t, python, pairs) {
		if (verdict == "") != cases[i].same {
			t.Errorf("case %d: %q, want same %v", i, verdict, cases[i].same)
		}
	}
}

func splicePython() string {
	return cmp.Or(os.Getenv("FATHOM_LP2_64C_PYTHON"), "python3.13")
}

// pythonVerdicts runs the oracle on pairs of merged and committed files.
func pythonVerdicts(t *testing.T, python string, pairs [][2]string) []string {
	t.Helper()
	list, err := json.Marshal(pairs)
	if err != nil {
		t.Fatal(err)
	}
	listed := filepath.Join(t.TempDir(), "pairs.json")
	if err := os.WriteFile(listed, list, 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := exec.Command(python, "-I", splicePyOracle, listed).Output()
	if err != nil {
		t.Fatal(err)
	}
	var verdicts []string
	if err := json.Unmarshal(raw, &verdicts); err != nil || len(verdicts) != len(pairs) {
		t.Fatalf("%d verdicts for %d pairs: %v", len(verdicts), len(pairs), err)
	}
	return verdicts
}

// FATHOM_LP2_64C_ORACLE names the folder record.py filled, and
// FATHOM_LP2_64C_PYTHON the pinned Python. FATHOM_LP2_64C_MISSES names a
// folder for the merged files that differ. Without the first, one hand written
// merge runs.
func TestSpliceEqualsRecordedPythonMerges(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	dir := os.Getenv("FATHOM_LP2_64C_ORACLE")
	if dir == "" {
		base := "def f():\n    return 1\n\n\ndef g():\n    return 2\n"
		got, err := change.SpliceFile(t.Context(), reader, "p.py", []byte(base),
			[]byte(strings.Replace(base, "return 1", "return 3", 1)), []byte(strings.Replace(base, "return 2", "return 4", 1)))
		if want := "def f():\n    return 3\n\n\ndef g():\n    return 4\n"; err != nil || string(got.Merged) != want {
			t.Errorf("%v %+v", err, got)
		}
		t.Log("set FATHOM_LP2_64C_ORACLE to the folder record.py writes to replay the recorded merges")
		return
	}
	out := t.TempDir()
	if keep := os.Getenv("FATHOM_LP2_64C_MISSES"); keep != "" {
		out = keep
	}
	projects := map[string]bool{}
	reasons := map[string]map[string]int{"clean": {}, "conflict": {}}
	files, merged := map[string]int{}, map[string]int{}
	var pairs [][2]string
	var names []string
	for _, c := range spliceCorpus(t, dir, splicePyDigest) {
		where := c.Project + " " + c.Merge[:12] + " " + c.Path
		projects[c.Project] = true
		files[c.Git]++
		got, err := change.SpliceFile(t.Context(), reader, c.Path, c.src[0], c.src[1], c.src[2])
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != change.SpliceMerged {
			reasons[c.Git][got.Reason]++
			if c.Git == "clean" {
				t.Logf("git merges and splice refuses: %s: %s %s", where, got.Reason, got.At)
			}
			continue
		}
		merged[c.Git]++
		file := filepath.Join(out, c.Blobs[3]+".py")
		if err := os.WriteFile(file, got.Merged, 0o644); err != nil {
			t.Fatal(err)
		}
		pairs = append(pairs, [2]string{file, filepath.Join(dir, "blobs", c.Blobs[3])})
		names = append(names, where+", git "+c.Git)
	}
	verdicts := pythonVerdicts(t, splicePython(), pairs)
	for i, v := range verdicts {
		if v != "" {
			t.Errorf("%s: %s: %s", names[i], v, filepath.Base(pairs[i][0]))
		}
	}
	t.Logf("%d projects, files %v, merged %v", len(projects), files, merged)
	for _, kind := range slices.Sorted(maps.Keys(reasons)) {
		t.Logf("%s refused: %v", kind, reasons[kind])
	}
	if len(projects) < spliceProjects || files["clean"]+files["conflict"] < spliceFiles || files["conflict"] < spliceConflicts {
		t.Error("the corpus is under the bar")
	}
	if merged["conflict"] < splicePyResolved {
		t.Errorf("%d git conflicts resolved, want %d", merged["conflict"], splicePyResolved)
	}
}
