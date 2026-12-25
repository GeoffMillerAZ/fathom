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
const splicePyDigest = "3bb563529d53fd3587d89a30a528c10006577cb3d10a3b73137abd480cd39e1d"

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
	var pairs [][]string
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
		pairs = append(pairs, []string{have, want})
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

// The check sees a lost, a doubled and a foreign unit, and takes each change
// of one side.
func TestSplicePythonOracleSeesLoss(t *testing.T) {
	python := splicePython()
	if _, err := exec.LookPath(python); err != nil {
		t.Skipf("no %s", python)
	}
	const (
		base   = "import a\n\nX = 1\n\n\n# Part.\ndef f():\n    return 1\n\n\nclass C:\n    y = 2\n\n    def m(self):\n        pass\n"
		merged = "import a\nimport b\n\nX = 3\n\n\n# Part.\ndef f():\n    return 4\n\n\nclass C:\n    y = 2\n\n    def m(self):\n        pass\n"
	)
	ours := strings.Replace(base, "X = 1", "X = 3", 1)
	theirs := strings.Replace(strings.Replace(base, "import a\n", "import a\nimport b\n", 1), "return 1", "return 4", 1)
	cases := []struct{ name, old, new, want string }{
		{"each change", "", "", ""},
		{"a lost def change", "return 4", "return 1", "a change lost: def f"},
		{"a lost name change", "X = 3", "X = 1", "a change lost: name X"},
		{"a lost import", "import b\n", "", "lost: import b"},
		{"a removed method", "\n    def m(self):\n        pass\n", "", "lost: def C.m"},
		{"a doubled def", "return 4\n", "return 4\n\n\ndef f():\n    return 4\n", "doubled: def f"},
		{"a doubled comment", "# Part.\n", "# Part.\n\n# Part.\n", "doubled: a comment"},
		{"a doubled statement", "    y = 2\n", "    y = 2\n    print()\n", "held by neither side: a statement in C."},
		{"a foreign def", "return 4\n", "return 4\n\n\ndef h():\n    pass\n", "held by neither side: def h"},
	}
	dir := t.TempDir()
	write := func(name, src string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	b, o, th := write("base.py", base), write("ours.py", ours), write("theirs.py", theirs)
	var list [][]string
	for i, c := range cases {
		list = append(list, []string{b, o, th, write(strconv.Itoa(i)+".py", strings.Replace(merged, c.old, c.new, 1))})
	}
	for i, got := range pythonVerdicts(t, python, list) {
		if got != cases[i].want {
			t.Errorf("%s: %q, want %q", cases[i].name, got, cases[i].want)
		}
	}
}

// pythonVerdicts runs the oracle on pairs of merged and committed files, or on
// base, ours, theirs and merged for what is lost, doubled or foreign.
func pythonVerdicts(t *testing.T, python string, pairs [][]string) []string {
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
	listed := spliceDifferences(t, "lp2-64c")
	projects := map[string]bool{}
	reasons := map[string]map[string]int{"clean": {}, "conflict": {}}
	files, merged, differing := map[string]int{}, map[string]int{}, map[string]int{}
	var pairs, sides [][]string
	var names, keys []string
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
		blob := func(i int) string { return filepath.Join(dir, "blobs", c.Blobs[i]) }
		pairs = append(pairs, []string{file, blob(3)})
		sides = append(sides, []string{blob(0), blob(1), blob(2), file})
		names = append(names, where+", git "+c.Git)
		keys = append(keys, c.Project+" "+c.Merge+" "+c.Path)
	}
	for i, v := range pythonVerdicts(t, splicePython(), sides) {
		if v != "" {
			t.Errorf("%s: %s", names[i], v)
		}
	}
	for i, v := range pythonVerdicts(t, splicePython(), pairs) {
		entry, isListed := listed[keys[i]]
		delete(listed, keys[i])
		switch {
		case strings.HasPrefix(v, "the "):
			t.Errorf("%s: %s", names[i], v)
		case v != "" && !isListed:
			t.Errorf("%s: %s, and is not listed: %s", names[i], v, filepath.Base(pairs[i][0]))
		case v == "" && isListed:
			t.Errorf("%s: listed as differing and does not differ", names[i])
		case v != "":
			differing[entry.Cause]++
		}
	}
	// An entry left over names no merged file of the corpus.
	for key := range listed {
		t.Errorf("%s: listed and not merged", key)
	}
	t.Logf("differing by cause: %v", differing)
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
