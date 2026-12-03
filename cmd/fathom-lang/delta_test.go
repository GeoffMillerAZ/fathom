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
