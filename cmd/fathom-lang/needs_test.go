package main

import (
	"time"

	"encoding/json"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var needsFixture = filepath.Join("..", "..", "pkg", "lang", "deps", "testdata", "needs", "fixture")

// LX-67: the needs verb reads in the supervised child, prints the versioned
// report its schema describes, and exits 0 only when the set is complete.
// The fixture is read with -consumer and has a native file in a needed
// directory, so since round 4 it reads not complete on exactly those two
// reasons (exit 1); TestNeedsCommandCompleteExitsZero reads one complete.
// Regenerate deliberately: go test ./cmd/fathom-lang -run TestNeedsCommand -args -update-golden
func TestNeedsCommand(t *testing.T) {
	schemaOut, _, _ := runCmd(t, "schema", "needs")
	check := schemaChecker(t, "needs", []byte(schemaOut))
	out, errw, code := runCmd(t, "needs", "-root", needsFixture, "-provider", "lib", "-consumer", "cmd/app")
	if code != 1 {
		t.Fatalf("needs exit %d, want 1: %s", code, errw)
	}
	if err := check([]byte(out)); err != nil {
		t.Fatalf("the report does not validate: %v", err)
	}
	checkGolden(t, "needs.json", []byte(out))
	var rep struct {
		SchemaVersion int  `json:"schema_version"`
		Complete      bool `json:"complete"`
		Stoppers      []struct {
			Cause, File, Detail string
		} `json:"stoppers"`
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil || rep.SchemaVersion != 1 || rep.Complete || len(rep.Stoppers) != 2 {
		t.Fatalf("schema_version %d complete %v stoppers %+v err %v", rep.SchemaVersion, rep.Complete, rep.Stoppers, err)
	}
	for _, s := range rep.Stoppers {
		if s.Cause != deps.NeedsOutsideCompleteSet {
			t.Errorf("stopper %+v, want only %s", s, deps.NeedsOutsideCompleteSet)
		}
	}
	// Two runs are byte-identical.
	if again, _, _ := runCmd(t, "needs", "-root", needsFixture, "-provider", "lib", "-consumer", "cmd/app"); again != out {
		t.Error("two runs differ")
	}
	// A limit that is reached is a stopper: not complete, exit 1, still valid.
	out, _, code = runCmd(t, "needs", "-root", needsFixture, "-provider", "lib", "-consumer", "cmd/app", "-max-files", "2")
	if code != 1 || !strings.Contains(out, `"U7-walk-limit"`) {
		t.Fatalf("max-files 2: exit %d\n%.400s", code, out)
	}
	if err := check([]byte(out)); err != nil {
		t.Fatalf("the limited report does not validate: %v", err)
	}
}

// Round 4: a tree inside the narrowed set reads complete and exits 0.
func TestNeedsCommandCompleteExitsZero(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":          "module example.com/m\n\ngo 1.24\n",
		"cmd/app/main.go": "package main\n\nimport _ \"example.com/m/lib/a\"\n\nfunc main() {}\n",
		"lib/a/a.go":      "package a\n",
	} {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, errw, code := runCmd(t, "needs", "-root", root, "-provider", "lib")
	if code != 0 || !strings.Contains(out, `"complete": true`) {
		t.Fatalf("exit %d: %s\n%.600s", code, errw, out)
	}
}

func TestNeedsCommandMisuse(t *testing.T) {
	for _, args := range [][]string{
		{"needs", "-root", needsFixture},
		{"needs", "-root", needsFixture, "-provider", "lib", "extra"},
		{"needs", "-root", needsFixture, "-provider", "lib", "-on-unknown", "guess"},
		{"needs", "-root", needsFixture, "-provider", "../outside"},
		{"needs", "-root", needsFixture, "-provider", "nowhere"},
	} {
		if _, errw, code := runCmd(t, args...); code != 2 {
			t.Errorf("%v: exit %d, want 2 (%s)", args, code, errw)
		}
	}
}

// Round 2 item 5: the report states the memory ceiling of the child, and
// the reader's fixed bounds.
func TestNeedsCommandStatesTheMemoryCeiling(t *testing.T) {
	out, errw, code := runCmd(t, "needs", "-root", needsFixture, "-provider", "lib", "-consumer", "cmd/app", "-max-memory", "1GiB")
	if code != 1 {
		t.Fatalf("needs exit %d: %s", code, errw)
	}
	var rep struct {
		Limits struct {
			MaxMemoryBytes      uint64 `json:"max_memory_bytes"`
			MaxFileBytes        int    `json:"max_file_bytes"`
			MaxDirectoryEntries int    `json:"max_directory_entries"`
		} `json:"limits"`
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Limits.MaxMemoryBytes != 1<<30 || rep.Limits.MaxFileBytes != 2<<20 || rep.Limits.MaxDirectoryEntries != 4096 {
		t.Errorf("limits %+v", rep.Limits)
	}
}

// Round 2 item 2: a child killed under -on-unknown widen listed nothing of
// the provider, and the report says so.
func TestNeedsKilledWidenIsIncomplete(t *testing.T) {
	req := needsRequest{Options: deps.NeedsOptions{Provider: "lib", OnUnknown: deps.NeedsWiden, MaxFiles: 10}, Deadline: time.Second, Memory: 1 << 30}
	rep := needsKilled(req, "deadline exceeded")
	found := false
	for _, s := range rep.Stoppers {
		found = found || (s.Cause == deps.NeedsWidenIncomplete && s.File == "lib" && strings.Contains(s.Detail, "deadline"))
	}
	if rep.Complete || !found {
		t.Errorf("stoppers %+v", rep.Stoppers)
	}
	if rep.Limits.MaxMemoryBytes != 1<<30 || rep.Limits.MaxFileBytes == 0 {
		t.Errorf("limits %+v", rep.Limits)
	}
	payload, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	schemaOut, _, _ := runCmd(t, "schema", "needs")
	if err := schemaChecker(t, "needs", []byte(schemaOut))(payload); err != nil {
		t.Errorf("the killed report does not validate: %v", err)
	}
}

// LX-68: needs -check with -entry and -declared. A tree whose every provider
// file is proven or declared passes (exit 0); a stray file is unexplained
// (exit 1); a usage error exits 2. Every output validates against the
// printed schema.
func TestNeedsCommandCheck(t *testing.T) {
	schemaOut, _, _ := runCmd(t, "schema", "needs")
	check := schemaChecker(t, "needs", []byte(schemaOut))
	root := t.TempDir()
	write := func(name, body string) {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/m\n\ngo 1.24\n")
	write("cmd/app/main.go", "package main\n\nimport _ \"example.com/m/lib/a\"\n\nfunc main() {}\n")
	write("lib/a/a.go", "package a\n")
	write("lib/tool/main.go", "package main\n\nimport _ \"example.com/m/lib/c\"\n\nfunc main() {}\n")
	write("lib/c/c.go", "package c\n")
	write("lib/README.md", "r\n")
	declared := filepath.Join(t.TempDir(), "declared.tsv")
	if err := os.WriteFile(declared, []byte("lib/README.md\tread by people\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"needs", "-root", root, "-provider", "lib", "-entry", "lib/tool", "-check", "-declared", declared}
	out, errw, code := runCmd(t, args...)
	if code != 0 || !strings.Contains(out, `"verdict": "pass"`) {
		t.Fatalf("exit %d: %s\n%.800s", code, errw, out)
	}
	if err := check([]byte(out)); err != nil {
		t.Fatalf("the check does not validate: %v", err)
	}
	if again, _, _ := runCmd(t, args...); again != out {
		t.Error("two runs differ")
	}
	write("lib/a/stray.txt", "s\n")
	out, errw, code = runCmd(t, args...)
	if code != 1 || !strings.Contains(out, `"verdict": "fail"`) || !strings.Contains(out, `"lib/a/stray.txt"`) {
		t.Fatalf("a stray file: exit %d\n%.800s", code, out)
	}
	if !strings.Contains(errw, "the verdict is fail") || strings.Contains(errw, "could not be read") {
		t.Errorf("a failed check states %q, want the verdict and no unread file", errw)
	}
	if err := check([]byte(out)); err != nil {
		t.Fatalf("the failed check does not validate: %v", err)
	}
	for name, bad := range map[string][]string{
		"entry outside the provider": {"needs", "-root", root, "-provider", "lib", "-entry", "cmd/app", "-check"},
		"entry is a file":            {"needs", "-root", root, "-provider", "lib", "-entry", "lib/a/a.go", "-check"},
		"declared without check":     {"needs", "-root", root, "-provider", "lib", "-declared", declared},
	} {
		if _, errw, code := runCmd(t, bad...); code != 2 {
			t.Errorf("%s: exit %d, want 2: %s", name, code, errw)
		}
	}
}

// LX-69a: needs -written and -written-exclude. A non-Go provider file a
// file outside the provider names from the root is proven by that line; an
// excluded file proves nothing; misuse exits 2. Every output validates
// against the printed schema.
func TestNeedsCommandWritten(t *testing.T) {
	schemaOut, _, _ := runCmd(t, "schema", "needs")
	check := schemaChecker(t, "needs", []byte(schemaOut))
	root := t.TempDir()
	write := func(name, body string) {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/m\n\ngo 1.24\n")
	write("cmd/app/main.go", "package main\n\nimport _ \"example.com/m/lib/a\"\n\nfunc main() {}\n")
	write("lib/a/a.go", "package a\n")
	write("lib/b/b.go", "package b\n")
	write("lib/README.md", "r\n")
	write("lib/b/notes.txt", "n\n")
	write("docs/guide.md", "Read lib/README.md first; lib/b/b.go is not built.\n")
	write("lib.keep", "lib/b/notes.txt\n")
	args := []string{"needs", "-root", root, "-provider", "lib", "-check", "-written", "-written-exclude", "lib.keep"}
	out, errw, code := runCmd(t, args...)
	if code != 1 || !strings.Contains(out, `"verdict": "fail"`) {
		t.Fatalf("exit %d: %s\n%.1200s", code, errw, out)
	}
	if err := check([]byte(out)); err != nil {
		t.Fatalf("the written report does not validate: %v", err)
	}
	var rep struct {
		Kept []struct {
			Path, Reason string
			Chain        []struct {
				File string
				Line int
				Kind string
			}
		} `json:"kept"`
		Check struct {
			Unexplained []string `json:"unexplained"`
			Counts      struct {
				ProvenWritten *int `json:"proven_written"`
			} `json:"counts"`
		} `json:"check"`
		WrittenGo      []struct{ Path, File string } `json:"written_go"`
		WrittenExclude []string                      `json:"written_exclude"`
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, k := range rep.Kept {
		if k.Path == "lib/README.md" {
			found = k.Reason == "written path" && len(k.Chain) == 1 && k.Chain[0].File == "docs/guide.md" && k.Chain[0].Line == 1 && k.Chain[0].Kind == "written path"
		}
	}
	if !found || rep.Check.Counts.ProvenWritten == nil || *rep.Check.Counts.ProvenWritten != 1 ||
		len(rep.WrittenGo) != 1 || rep.WrittenGo[0].Path != "lib/b/b.go" || len(rep.WrittenExclude) != 1 ||
		strings.Join(rep.Check.Unexplained, ",") != "lib/b/b.go,lib/b/notes.txt" {
		t.Errorf("report %+v", rep)
	}
	if again, _, _ := runCmd(t, args...); again != out {
		t.Error("two runs differ")
	}
	// Without -written the output names no written key.
	out, _, _ = runCmd(t, "needs", "-root", root, "-provider", "lib", "-check")
	if strings.Contains(out, "written") {
		t.Errorf("a written key without -written:\n%.600s", out)
	}
	for name, bad := range map[string][]string{
		"exclude without written":  {"needs", "-root", root, "-provider", "lib", "-written-exclude", "lib.keep"},
		"exclude outside the root": {"needs", "-root", root, "-provider", "lib", "-written", "-written-exclude", "../x"},
		"provider dot":             {"needs", "-root", root, "-provider", ".", "-consumer", "cmd/app", "-written"},
	} {
		if _, errw, code := runCmd(t, bad...); code != 2 {
			t.Errorf("%s: exit %d, want 2: %s", name, code, errw)
		}
	}
	// A killed child's report under -written validates.
	killed := needsKilled(needsRequest{Options: deps.NeedsOptions{Provider: "lib", OnUnknown: deps.NeedsRefuse, Check: true, Written: true, MaxFiles: 10}, Deadline: time.Second}, "deadline exceeded")
	payload, err := json.Marshal(killed)
	if err != nil {
		t.Fatal(err)
	}
	if err := check(payload); err != nil {
		t.Errorf("the killed written report does not validate: %v", err)
	}
}
