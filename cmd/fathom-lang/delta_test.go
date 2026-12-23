package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeltaExactPathsAndStdin(t *testing.T) {
	root := t.TempDir()
	const before = "package p\nfunc F() string { return \"before-source-canary\" }\n"
	const after = "package p\nfunc F() string { return \"after-source-canary\" }\n"
	for name, content := range map[string]string{"old.go": before, "new.go": after} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	out, stderr, code := runCmd(t, "delta", "-root", root, "old.go", "new.go")
	if code != 0 || stderr != "" {
		t.Fatalf("delta exit %d: %s", code, stderr)
	}
	var report struct {
		Version int `json:"schema_version"`
		Path    string
		Partial bool
		Entries []struct {
			Kind string
		}
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	if report.Version != 1 || report.Path != "new.go" || report.Partial ||
		len(report.Entries) != 1 || report.Entries[0].Kind != "changed" {
		t.Fatalf("unexpected delta: %s", out)
	}
	if strings.Contains(out, "source-canary") {
		t.Fatalf("delta carries input text")
	}
	checkGolden(t, "delta.json", []byte(out))
	var stdinOut, stdinErr bytes.Buffer
	code = run(context.Background(), []string{"delta", "-root", root, "-path", "new.go", "old.go", "-"},
		strings.NewReader(after), &stdinOut, &stdinErr)
	if code != 0 || stdinErr.Len() > 0 || stdinOut.String() != out {
		t.Fatalf("stdin delta differs, exit %d: %s\n%s", code, stdinErr.String(), stdinOut.String())
	}

	if _, _, code := runCmd(t, "delta", "-root", root, "old.go", "-"); code != 2 {
		t.Fatalf("missing logical stdin path: exit %d", code)
	}
}

func TestDeltaClassifiesSnapshotsIndependently(t *testing.T) {
	root := t.TempDir()
	write(t, root, "old.go", "package p\nvar X = 1\n")
	write(t, root, "new.py", "X = 1\n")
	out, stderr, code := runCmd(t, "delta", "-root", root, "old.go", "new.py")
	if code != 0 || stderr != "" {
		t.Fatalf("delta exit %d: %s", code, stderr)
	}
	var report struct {
		Entries   []json.RawMessage
		Residuals []struct {
			Record, Reason string
		}
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Entries) != 0 {
		t.Fatalf("cross-dialect entries: %s", out)
	}
	for _, row := range report.Residuals {
		if row.Record == "symbol" && row.Reason == "dialect-changed" {
			return
		}
	}
	t.Fatalf("cross-dialect residual missing: %s", out)
}

func TestDeltaPythonUsesOneLogicalOwner(t *testing.T) {
	root := t.TempDir()
	const before = "def f():\n    return 1\n"
	write(t, root, "old_name.py", before)
	write(t, root, "new_name.py", before)
	var report deltaReport
	read := func(inputs ...string) deltaReport {
		t.Helper()
		out, stderr, code := runCmd(t, append([]string{"delta", "-root", root}, inputs...)...)
		if code != 0 || stderr != "" {
			t.Fatalf("delta exit %d: %s", code, stderr)
		}
		var got deltaReport
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	report = read("old_name.py", "new_name.py")
	if report.Path != "new_name.py" || report.Partial || len(report.Entries) != 0 || len(report.Residuals) != 2 ||
		report.Residuals[0].Record != "<module>" || report.Residuals[1].Before != 1 || report.Residuals[1].After != 1 {
		t.Fatalf("equal code under renamed paths: %+v", report)
	}
	const after = "def f():\n    return 2\n"
	write(t, root, "new_name.py", after)
	report = read("old_name.py", "new_name.py")
	if len(report.Entries) != 1 || report.Entries[0].Kind != "changed" ||
		report.Entries[0].Identity.Owner != "new_name" {
		t.Fatalf("changed code under renamed paths: %+v", report)
	}
	const shebang = "#!/usr/bin/env python3\n"
	write(t, root, "old_script", shebang+before)
	write(t, root, "new_script", shebang+after)
	report = read("old_script", "new_script")
	if len(report.Entries) != 1 || report.Entries[0].Kind != "changed" ||
		report.Entries[0].Identity.Owner != "new_script" {
		t.Fatalf("changed shebang-selected Python under renamed paths: %+v", report)
	}

	var out, stderr bytes.Buffer
	code := run(context.Background(), []string{"delta", "-root", root, "-path", "logical.py", "old_name.py", "-"},
		strings.NewReader(after), &out, &stderr)
	if code != 0 || stderr.Len() > 0 {
		t.Fatalf("stdin delta exit %d: %s", code, stderr.String())
	}
	report = deltaReport{}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Entries) != 1 || report.Entries[0].Identity.Owner != "logical" {
		t.Fatalf("stdin logical owner: %+v", report)
	}
}

func TestMarkdownDeltaExactPathsAndStdin(t *testing.T) {
	root := t.TempDir()
	const before = "# Section\nBefore\n"
	const after = "## Section\nAfter\n"
	write(t, root, "old.md", before)
	write(t, root, "new.md", after)
	write(t, root, "old.mdx", before)
	write(t, root, "old.MD", before)
	write(t, root, "plain.mdx", "Only prose.\n")
	read := func(args []string, input string) deltaReport {
		t.Helper()
		var out, errout bytes.Buffer
		code := run(context.Background(), append([]string{"delta", "-root", root}, args...),
			strings.NewReader(input), &out, &errout)
		var report deltaReport
		if code != 0 || errout.Len() != 0 {
			t.Fatalf("delta exit %d: %s", code, errout.String())
		}
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatal(err)
		}
		if len(args) == 2 && args[0] == "old.md" {
			checkGolden(t, "delta-markdown.json", out.Bytes())
		}
		return report
	}
	for _, report := range []deltaReport{
		read([]string{"old.md", "new.md"}, ""),
		read([]string{"-path", "new.md", "old.md", "-"}, after),
	} {
		if report.Path != "new.md" || report.Partial || len(report.Residuals) != 1 ||
			report.Residuals[0].Record != "<document>" || len(report.Entries) != 1 ||
			report.Entries[0].Kind != "changed" || report.Entries[0].Identity.Owner != "new" {
			t.Fatalf("unexpected Markdown comparison: %+v", report)
		}
	}
	for _, old := range []string{"old.mdx", "old.MD", "plain.mdx"} {
		report := read([]string{old, "new.md"}, "")
		reason := "no-fingerprint"
		partial := old == "old.MD"
		if partial {
			reason = "partial-input"
		}
		if report.Partial != partial || len(report.Entries) != 0 || len(report.Residuals) != 2 ||
			report.Residuals[0].Record != "<document>" || report.Residuals[1].Reason != reason {
			t.Errorf("%s was treated as another exact .md snapshot: %+v", old, report)
		}
	}
}

func TestDeltaParametersGolden(t *testing.T) {
	root := t.TempDir()
	for name, src := range map[string]string{
		"old.py": "def f(a, b=\"old-source-canary\"): pass\n@wraps(g)\ndef h(a): pass\n",
		"new.py": "def f(b=\"new-source-canary\", *, a): pass\n@wraps(g)\ndef h(): pass\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, stderr, code := runCmd(t, "delta", "-parameters", "-root", root, "old.py", "new.py")
	if code != 0 || strings.Contains(out, "source-canary") {
		t.Fatalf("delta -parameters exit %d: %s\n%s", code, stderr, out)
	}
	checkGolden(t, "delta-parameters.json", []byte(out))
	if _, _, code := runCmd(t, "delta", "-parameters", "-schema", "-root", root, "old.py", "new.py"); code == 0 {
		t.Error("-parameters with -schema was accepted")
	}
}

// A side that cannot be read says why without the absolute path of the root.
func TestDeltaReadErrorsHoldNoLocalPath(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("package p\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "dir.go"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"a.go", "nope.go"}, {"nope.go", "a.go"}, {"a.go", "dir.go"}} {
		out, stderr, _ := runCmd(t, "delta", "-root", root, args[0], args[1])
		if !strings.Contains(out, `_error":"`) && !strings.Contains(out, `_error": "`) {
			t.Fatalf("%v: no read error: %s %s", args, out, stderr)
		}
		if strings.Contains(out, filepath.Base(root)) || strings.Contains(stderr, filepath.Base(root)) {
			t.Errorf("%v holds the root: %s %s", args, out, stderr)
		}
	}
}

func TestDeltaParametersScriptGolden(t *testing.T) {
	root := t.TempDir()
	for name, src := range map[string]string{
		"old.ts": "export function f(a, b = \"old-source-canary\") {}\nexport function g({ x }) {}\n",
		"new.ts": "export function f(b = \"new-source-canary\", a) {}\nexport function g({ y }) {}\n",
		"new.js": "export function f(a) {}\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, stderr, code := runCmd(t, "delta", "-parameters", "-root", root, "old.ts", "new.ts")
	if code != 0 || strings.Contains(out, "source-canary") {
		t.Fatalf("delta -parameters exit %d: %s\n%s", code, stderr, out)
	}
	checkGolden(t, "delta-parameters-script.json", []byte(out))
	out, stderr, code = runCmd(t, "delta", "-parameters", "-root", root, "old.ts", "new.js")
	if code != 0 || !strings.Contains(out, "dialect-changed") {
		t.Fatalf("delta -parameters across dialects exit %d: %s\n%s", code, stderr, out)
	}
}
