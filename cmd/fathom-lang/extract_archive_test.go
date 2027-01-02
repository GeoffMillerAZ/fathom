package main

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang/supervise"
)

func writeTar(t *testing.T, files ...string) string {
	t.Helper()
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for i := 0; i < len(files); i += 2 {
		if err := w.WriteHeader(&tar.Header{Name: files[i], Mode: 0o644, Size: int64(len(files[i+1])), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(files[i+1]))
	}
	w.Close()
	p := filepath.Join(t.TempDir(), "src.tar")
	if err := os.WriteFile(p, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func extractRun(args ...string) (string, string, int) {
	var out, errw bytes.Buffer
	code := run(context.Background(), append([]string{"extract"}, args...), strings.NewReader(""), &out, &errw)
	return out.String(), errw.String(), code
}

func TestExtractArchiveWritesAValidResumableStream(t *testing.T) {
	src := writeTar(t, "b.go", "package a\n\nfunc G() {}\n", "a.go", "package a\n\nfunc F() {}\n", "infra/main.tf", "resource \"x\" \"y\" {}\n")
	full, errw, code := extractRun("-archive", src, "-shards", "2")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	if sum, err := supervise.ValidateArchive(strings.NewReader(full)); err != nil || sum.Files != 3 {
		t.Fatalf("%+v %v\n%s", sum, err, full)
	}
	raw, err := os.ReadFile(filepath.Join("schemas", "archive.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	valid := schemaChecker(t, "archive", raw)
	for _, line := range strings.Split(strings.TrimSuffix(full, "\n"), "\n") {
		if err := valid([]byte(line)); err != nil {
			t.Errorf("%v: %s", err, line)
		}
	}
	out := filepath.Join(t.TempDir(), "out.jsonl")
	if err := os.WriteFile(out, []byte(full[:len(full)/2]), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, errw, code := extractRun("-archive", src, "-out", out)
	got, err := os.ReadFile(out)
	if code != 0 || stdout != "" || err != nil || string(got) != full {
		t.Fatalf("resume exit %d %v %s\n%s", code, err, errw, got)
	}
	if _, errw, code := extractRun("-archive", src, "-out", out, "-deadline", "1s"); code != 1 {
		t.Errorf("resume under another deadline: exit %d %s", code, errw)
	}
	named, errw, code := extractRun("-archive", "web="+src, "-archive", "api="+src)
	if sum, err := supervise.ValidateArchive(strings.NewReader(named)); code != 0 || err != nil || sum.Files != 6 ||
		strings.Index(named, `"root":"api","path"`) > strings.Index(named, `"root":"web","path"`) {
		t.Errorf("named roots exit %d %s: %+v %v", code, errw, sum, err)
	}
}

func TestExtractArchiveKilledReadIsAnIncompleteRow(t *testing.T) {
	src := writeTar(t, "fault-stack.txt", "x\n", "ok.go", "package a\n")
	out, errw, code := extractRun("-archive", src)
	sum, err := supervise.ValidateArchive(strings.NewReader(out))
	if code != 0 || err != nil || sum.Files != 2 || sum.Incomplete != 1 || !strings.Contains(out, `"stop":"`+supervise.StopDied+`"`) {
		t.Errorf("exit %d %s %+v %v\n%s", code, errw, sum, err, out)
	}
}

// A file read out of a tarball reads as the same file does on disk.
func TestExtractArchiveReadsBazelFetchesAsDiskDoes(t *testing.T) {
	body := "http_archive(name = \"x\", urls = [\"https://example.com/x.tar.gz\"])\nhttp_archive(name = \"y\", urls = [URL])\n"
	out, errw, code := extractRun("-archive", writeTar(t, "WORKSPACE", body))
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "WORKSPACE"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	disk, errw, code := extractRun("-root", root, "WORKSPACE")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	facts := func(doc string) string {
		_, after, _ := strings.Cut(doc, `"facts":`)
		list, _, _ := strings.Cut(after, "]")
		return strings.Join(strings.Fields(list), "")
	}
	if got, want := facts(out), facts(disk); got != want || !strings.Contains(want, "bazel.fetch.1.") {
		t.Errorf("archive facts %s\ndisk facts %s", got, want)
	}
}

func TestExtractArchiveRefusals(t *testing.T) {
	src := writeTar(t, "a.go", "package a\n")
	bad := writeTar(t, "../a.go", "package a\n")
	out := filepath.Join(t.TempDir(), "out")
	for name, c := range map[string]struct {
		args []string
		code int
	}{
		"hostile":          {[]string{"-archive", bad, "-out", out}, 1},
		"too large":        {[]string{"-archive", src, "-max-tree-bytes", "4B"}, 1},
		"path":             {[]string{"-archive", src, "a.go"}, 2},
		"root":             {[]string{"-archive", src, "-root", "."}, 2},
		"rows":             {[]string{"-archive", src, "-rows"}, 2},
		"in process":       {[]string{"-archive", src, "-in-process"}, 2},
		"two unnamed":      {[]string{"-archive", src, "-archive", src}, 2},
		"result cache":     {[]string{"-archive", src, "-result-cache", t.TempDir()}, 2},
		"name twice":       {[]string{"-archive", "a=" + src, "-archive", "a=" + src}, 2},
		"shards":           {[]string{"-archive", src, "-shards", "0"}, 2},
		"out alone":        {[]string{"-out", out, "a.go"}, 2},
		"shards alone":     {[]string{"-shards", "2", "a.go"}, 2},
		"tree bytes alone": {[]string{"-max-tree-bytes", "1G", "a.go"}, 2},
	} {
		stdout, errw, code := extractRun(c.args...)
		if code != c.code || stdout != "" {
			t.Errorf("%s: exit %d, want %d: %s%s", name, code, c.code, stdout, errw)
		}
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("a refused archive left an output file")
	}
}

func TestExtractArchiveValidate(t *testing.T) {
	src := writeTar(t, "a.go", "package a\n")
	full, errw, code := extractRun("-archive", src)
	if code != 0 {
		t.Fatalf("extract: exit %d: %s", code, errw)
	}
	path := filepath.Join(t.TempDir(), "input.jsonl")
	if err := os.WriteFile(path, []byte(full), 0o600); err != nil {
		t.Fatal(err)
	}
	const want = "files=1 errors=0 incomplete=0\n"
	if out, stderr, code := extractRun("-validate-archive", path); code != 0 || out != want {
		t.Fatalf("file: exit %d, got %q: %s", code, out, stderr)
	}
	for _, tc := range []struct {
		name, body string
		code       int
		text       string
	}{
		{"complete", full, 0, want},
		{"no final newline", strings.TrimSuffix(full, "\n"), 1, "truncated"},
		{"extra", full + "garbage\n", 1, "does not match"},
		{"bad row", strings.Replace(full, `"path":"a.go"`, `"path":"b.go"`, 1), 1, "does not match"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, stderr bytes.Buffer
			code := run(t.Context(), []string{"extract", "-validate-archive", "-"}, strings.NewReader(tc.body), &out, &stderr)
			if code != tc.code || code == 0 && out.String() != tc.text || code != 0 && (out.Len() != 0 || !strings.Contains(stderr.String(), tc.text)) {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, &out, &stderr)
			}
		})
	}
	for _, args := range [][]string{{"-out", path}, {"-archive", src}, {"a.go"}, {"-shards", "1"}, {"-root", "."}} {
		if _, _, code := extractRun(append([]string{"-validate-archive", path}, args...)...); code != 2 {
			t.Errorf("combined with %q: exit %d", args, code)
		}
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != full {
		t.Fatalf("validation modified input: %v", err)
	}
}

// Only a child of the process launched below gets this rendezvous path.
// Bound the pause even if the test itself is interrupted.
const archivePauseEnv = "FATHOM_LANG_TEST_ARCHIVE_PAUSE"

func pauseArchiveRead() {
	marker := os.Getenv(archivePauseEnv)
	if marker == "" {
		return
	}
	parent := os.Getppid()
	if err := os.WriteFile(marker, []byte("reading"), 0o600); err != nil {
		return
	}
	until := time.Now().Add(15 * time.Second)
	for os.Getppid() == parent && time.Now().Before(until) {
		if _, err := os.Stat(marker); err != nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestExtractArchiveKilledParentResumes(t *testing.T) {
	dir := t.TempDir()
	marker, output := filepath.Join(dir, "reading"), filepath.Join(dir, "out.jsonl")
	src := writeTar(t, "a.go", "package a\nfunc A() {}\n", "pause-archive.go", "package a\nfunc B() {}\n", "z.py", "z = 1\n")
	args := []string{"-archive", src, "-shards", "1", "-out", output}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], append([]string{"extract"}, args...)...)
	cmd.Env = append(os.Environ(), childEnv+"=1", archivePauseEnv+"="+marker)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	for {
		select {
		case err := <-done:
			t.Fatalf("parent ended before interruption: %v", err)
		case <-time.After(10 * time.Millisecond):
		}
		if _, err := os.Stat(marker); err != nil {
			continue
		}
		// A single shard has finished a.go and entered its second read.
		b, err := os.ReadFile(output)
		if err == nil && bytes.Count(b, []byte{'\n'}) == 2 {
			break
		}
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil {
		t.Fatal("parent completed before the kill")
	}
	// On platforms where Getppid retains the original id, release the child.
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	partial, err := os.ReadFile(output)
	if err != nil || bytes.Count(partial, []byte{'\n'}) != 2 || !bytes.Contains(partial, []byte(`"path":"a.go"`)) {
		t.Fatalf("expected a header and one completed file, got %d bytes: %v", len(partial), err)
	}
	if _, err := supervise.ValidateArchive(bytes.NewReader(partial)); !errors.Is(err, supervise.ErrTruncated) {
		t.Fatalf("expected truncated archive, got %v", err)
	}
	if stdout, stderr, code := extractRun(args...); code != 0 || stdout != "" {
		t.Fatalf("resume exit %d: %s", code, stderr)
	}
	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	want, stderr, code := extractRun("-archive", src, "-shards", "2")
	if code != 0 || !bytes.HasPrefix(got, partial) || string(got) != want {
		t.Fatalf("resume differs from uninterrupted stream: %d vs %d bytes, exit %d: %s", len(got), len(want), code, stderr)
	}
	if sum, err := supervise.ValidateArchive(bytes.NewReader(got)); err != nil || sum.Files != 3 || sum.Errors != 0 || sum.Incomplete != 0 {
		t.Fatalf("resumed summary %+v: %v", sum, err)
	}
	t.Logf("kept %d bytes, %d resumed bytes equal to a fresh export", len(partial), len(got))
}
