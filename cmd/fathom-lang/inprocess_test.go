package main

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// onProcessless makes the supervised verbs read as they do on wasip1 and fails any start of a process. It returns
// what the run said about the missing boundary.
func onProcessless(t *testing.T) *bytes.Buffer {
	t.Helper()
	oldOS, oldTo, oldCommand := hostOS, noticeTo, childCommand
	said := &bytes.Buffer{}
	hostOS, noticeTo = "wasip1", said
	noticed.Store(false)
	childCommand = func(context.Context, []string) (*exec.Cmd, error) {
		return nil, errors.New("this host starts no process")
	}
	t.Cleanup(func() { hostOS, noticeTo, childCommand = oldOS, oldTo, oldCommand })
	return said
}

func treeFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, p)
		files = append(files, filepath.ToSlash(rel))
		return err
	})
	if err != nil || len(files) == 0 {
		t.Fatalf("%s: %d files, %v", root, len(files), err)
	}
	return files
}

// Every supervised verb writes the same bytes through the in-process path as under supervision, on every golden tree.
func TestInProcessEqualsSupervised(t *testing.T) {
	trees := []string{
		filepath.Join("testdata", "golden", "src"), filepath.Join("testdata", "links"),
		filepath.Join("testdata", "links-kubernetes"), filepath.Join("testdata", "outline", "src"), needsFixture,
	}
	type call struct {
		args []string
		in   string
	}
	var calls []call
	for _, root := range trees {
		files := treeFiles(t, root)
		var lines []string
		for _, f := range files {
			lines = append(lines, f+":1")
		}
		with := func(args []string, rest []string) call {
			return call{args: append(append(args, "-root", root), rest...)}
		}
		calls = append(calls,
			with([]string{"extract"}, files),
			with([]string{"extract", "-walk", "-rows"}, files),
			with([]string{"outline"}, files),
			with([]string{"check"}, files),
			with([]string{"resources", "-values"}, files),
			with([]string{"resources", "-declarations"}, files),
			with([]string{"at"}, lines),
			with([]string{"window"}, lines),
			with([]string{"links"}, nil),
			with([]string{"facts"}, nil),
			call{args: []string{"annotate", "-root", root}, in: strings.Join(lines, "\n") + "\n"},
			with([]string{"delta"}, []string{files[0], files[len(files)-1]}),
			call{args: []string{"review", root, root}},
		)
	}
	calls = append(calls,
		call{args: []string{"needs", "-root", needsFixture, "-provider", "lib", "-consumer", "cmd/app"}},
		call{args: []string{"review", trees[0], trees[3]}},
	)
	ran := map[string]bool{}
	do := func(c call) (string, string, int) {
		var out, errw bytes.Buffer
		code := run(t.Context(), c.args, strings.NewReader(c.in), &out, &errw)
		return out.String(), errw.String(), code
	}
	for _, c := range calls {
		name := strings.Join(c.args[:min(len(c.args), 5)], " ")
		t.Run(name, func(t *testing.T) {
			wantOut, wantErr, wantCode := do(c)
			said := onProcessless(t)
			out, errw, code := do(c)
			if out != wantOut || errw != wantErr || code != wantCode {
				t.Errorf("exit %d, want %d\n--- stderr\n%s\n--- want\n%s\n--- got\n%s", code, wantCode, errw, wantOut, out)
			}
			if said.Len() > 0 {
				if said.String() != inProcessNotice+"\n" {
					t.Errorf("notice %q", said)
				}
				ran[c.args[0]] = true
			}
		})
	}
	for _, verb := range []string{"extract", "outline", "check", "resources", "at", "window", "links", "facts", "annotate", "delta", "review", "needs"} {
		if !ran[verb] {
			t.Errorf("%s never read through the in-process path", verb)
		}
	}
}

// ranOut reports whether the read of a file says that it reached the deadline.
func ranOut(f batchFile) bool {
	return f.Result != nil && slices.ContainsFunc(f.Result.Notes, func(n string) bool { return strings.HasPrefix(n, "read-deadline:") })
}

// The parser bombs through the in-process path. A bomb outside mayBeIncomplete equals the supervised output.
func TestInProcessParserBomb(t *testing.T) {
	shortTimings(t)
	root := t.TempDir()
	write(t, root, "after.go", "package p\n\nfunc F() {}\n")
	for name, src := range parserBombs() {
		t.Run(name, func(t *testing.T) {
			write(t, root, name, src)
			deadline := "5s"
			if name == "balanced.js" {
				deadline = "1s"
			}
			args := []string{"-root", root, "-deadline", deadline, "-max-memory", "512MiB", name, "after.go"}
			mayBeIncomplete := strings.HasPrefix(name, "deep.") || name == "balanced.js" || name == ".github/workflows/alias.yml"
			var want []byte
			var wantFiles []batchFile
			if !mayBeIncomplete {
				wantFiles, _, want, _ = runBatch(t, args...)
			}
			onProcessless(t)
			start := time.Now()
			files, code, raw, stderr := runBatch(t, args...)
			if took := time.Since(start); took > 30*time.Second {
				t.Errorf("%s took %v", name, took)
			}
			if code != 0 || len(files) != 2 || files[0].Result == nil || files[1].Result == nil {
				t.Fatalf("exit %d, %d files: %s", code, len(files), stderr)
			}
			// On a loaded host either read can reach the deadline. It says so, and then the two may differ.
			late := ranOut(files[0]) || len(wantFiles) > 0 && ranOut(wantFiles[0])
			if r := files[0].Result; !mayBeIncomplete && !late && !bytes.Equal(raw, want) {
				t.Errorf("%s differs from the supervised read: incomplete %t, notes %q", name, r.Incomplete, r.Notes)
			} else if r.Incomplete && len(r.Notes) == 0 {
				t.Errorf("%s reads incomplete with no reason", name)
			}
			if after := files[1].Result; after.Incomplete || len(after.Symbols) != 1 {
				t.Errorf("the file after %s did not read: %+v", name, files[1])
			}
		})
	}
}

// Only wasip1 has no process boundary, and no command reads in process on a host that has one.
func TestInProcessOnlyWithoutProcesses(t *testing.T) {
	for goos, want := range map[string]bool{"wasip1": true, "linux": false, "darwin": false, "windows": false, "freebsd": false, "js": false} {
		if processless(goos) != want {
			t.Errorf("processless(%s) = %t", goos, !want)
		}
	}
	if hostOS != runtime.GOOS {
		t.Fatalf("hostOS is %s", hostOS)
	}
	oldTo, oldCommand := noticeTo, childCommand
	defer func() { noticeTo, childCommand = oldTo, oldCommand }()
	said := &bytes.Buffer{}
	noticeTo = said
	noticed.Store(false)
	// A start that fails stays a failure: there is no fallback.
	childCommand = func(context.Context, []string) (*exec.Cmd, error) { return nil, errors.New("no start") }
	root := filepath.Join("testdata", "golden", "src")
	for _, verb := range []string{"extract", "outline", "check"} {
		var out, errw bytes.Buffer
		code := run(t.Context(), []string{verb, "-root", root, "a.go"}, strings.NewReader(""), &out, &errw)
		if code == 0 || !strings.Contains(errw.String(), "no start") || said.Len() > 0 {
			t.Errorf("%s: exit %d, %s%s", verb, code, errw.String(), said)
		}
	}
}
