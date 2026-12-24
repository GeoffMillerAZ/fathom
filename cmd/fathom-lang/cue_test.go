package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// cueMutants drops one bracket or quote from src: the first, the middle and
// the last one.
func cueMutants(src []byte) [][]byte {
	var at []int
	for i, c := range src {
		if strings.IndexByte("()[]{}\"'", c) >= 0 {
			at = append(at, i)
		}
	}
	var out [][]byte
	last := -1
	for _, k := range []int{0, len(at) / 2, len(at) - 1} {
		if k >= 0 && k < len(at) && at[k] != last {
			last = at[k]
			out = append(out, append(append([]byte{}, src[:last]...), src[last+1:]...))
		}
	}
	return out
}

// LP2-102: check's verdict on a CUE file is the CUE parser's.
func TestCheckCUEAgreesWithParser(t *testing.T) {
	repo := filepath.Join("..", "..")
	list, err := exec.Command("git", "-C", repo, "ls-files", "-z", "*.cue").Output()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	var names []string
	originals, broken := 0, 0
	write := func(src []byte, base string) {
		t.Helper()
		name := strconv.Itoa(len(names)) + "/" + base
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, src, 0o600); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	for _, rel := range bytes.Split(bytes.TrimRight(list, "\x00"), []byte{0}) {
		src, err := os.ReadFile(filepath.Join(repo, string(rel)))
		if err != nil {
			t.Fatal(err)
		}
		base := filepath.Base(string(rel))
		write(src, base)
		originals++
		for _, m := range cueMutants(src) {
			write(m, base)
			broken++
		}
	}
	if originals < 200 || broken < 500 {
		t.Fatalf("%d files and %d broken copies, want at least 200 and 500", originals, broken)
	}
	oracle := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), "test", "-count=1", "-run", "^TestCUEParserOracle$", "../../internal/extractor/cuelang")
	oracle.Env = append(os.Environ(), "FATHOM_CUE_ORACLE_DIR="+dir)
	if out, err := oracle.CombinedOutput(); err != nil {
		t.Fatalf("oracle: %v\n%s", err, out)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "verdicts"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		verdict, name, _ := strings.Cut(line, " ")
		want[name] = verdict == "clean"
	}
	if len(want) != len(names) {
		t.Fatalf("oracle gave %d verdicts for %d files", len(want), len(names))
	}
	out, stderr, code := runCmd(t, append([]string{"check", "-root", dir}, names...)...)
	var report struct{ Files []checkFile }
	if err := json.Unmarshal([]byte(out), &report); err != nil || code != 0 || len(report.Files) != len(names) {
		t.Fatalf("check exited %d with %d rows: %s (%v)", code, len(report.Files), stderr, err)
	}
	disagree, refused := 0, 0
	for _, row := range report.Files {
		clean, known := want[row.Path]
		if !known {
			t.Fatalf("no oracle verdict for %s", row.Path)
		}
		if !clean {
			refused++
		}
		if !row.Checked || row.Clean != clean || (row.SyntaxErrorCount == 0) != clean {
			disagree++
			t.Errorf("%s: parser clean %v, check %+v", row.Path, clean, row.checkObservation)
		}
	}
	t.Logf("%d files, %d broken copies, %d refused by the parser, %d disagreements", originals, broken, refused, disagree)
}

// LP2-102: the built binary reads a CUE module in every view.
func TestBinaryReadsCUE(t *testing.T) {
	exe := filepath.Join(buildLangBinary(t), "fathom-lang")
	root := t.TempDir()
	for name, src := range map[string]string{
		"cue.mod/module.cue":  "module: \"example.com/app\"\nlanguage: version: \"v0.9.0\"\n",
		"app.cue":             "package app\n\n#Port: int\n\nweb: {\n\tport: #Port & 8080\n}\n",
		"mod/timoni.cue":      "package main\n\nvalues: {}\n",
		"mod/templates/a.cue": "package templates\n\n#Config: {name: string}\n",
	} {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{
		{"outline", "app.cue", "mod/timoni.cue", "mod/templates/a.cue"},
		{"at", "app.cue:6"},
		{"find", "web*"},
		{"extract", "app.cue", "mod/timoni.cue", "mod/templates/a.cue"},
	} {
		out, stderr, code := runIn(root, exe, args...)
		if code != 0 || strings.Contains(out+stderr, "not-linked") || !strings.Contains(out, "web") {
			t.Errorf("%s exited %d: %s %s", args[0], code, out, stderr)
		}
	}
}
