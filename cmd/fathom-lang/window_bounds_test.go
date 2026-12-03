package main

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func decodeWindow(t *testing.T, out string) []windowQuery {
	t.Helper()
	var doc windowDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("a run prints JSON: %v\n%s", err, out)
	}
	return doc.Queries
}

// LX-6 r1 F1: a read that the supervisor killed is an entry with an error, and the batch goes on with the next
// file in a new child. The parent never reopens a file outside the child's deadline.
func TestWindowTimeoutThenHealthyQuery(t *testing.T) {
	shortTimings(t)
	root := faultRoot(t)
	start := time.Now()
	out, errw, code := runWindow(t, "-root", root, "-deadline", "1s", "fault-hang.txt:1", "a.go:3", "b.go:3")
	if code != 1 {
		t.Fatalf("exit %d, want 1: %s\n%s", code, errw, out)
	}
	if d := time.Since(start); d > 20*time.Second {
		t.Errorf("took %v", d)
	}
	q := decodeWindow(t, out)
	if len(q) != 3 {
		t.Fatalf("%+v", q)
	}
	if q[0].Plan != nil || !strings.Contains(q[0].Error, "read-killed") {
		t.Errorf("the killed read is an error with no plan: %+v", q[0])
	}
	for i, key := range map[int]string{1: "a.F", 2: "b.G"} {
		if q[i].Error != "" || q[i].Plan == nil || q[i].Plan.Snapped == nil || q[i].Plan.Snapped.Key != key || q[i].Lines != 3 {
			t.Errorf("query %d after the timeout: %+v", i, q[i])
		}
	}
	if err := validator(t, "window")([]byte(out)); err != nil {
		t.Errorf("does not validate: %v", err)
	}
}

// LX-6 r1 F1: the line count and the symbols come from the same bytes. The file is replaced after it was read.
func TestWindowCountComesFromTheReadBytes(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.go", "package a\n\nfunc F() {}\n")
	replaced := false
	afterWindowRead = func(p string) {
		if filepath.Base(p) == "a.go" {
			replaced = true
			os.WriteFile(p, []byte("package a\n"), 0o644)
		}
	}
	defer func() { afterWindowRead = nil }()
	out, errw, code := runWindow(t, "-in-process", "-root", root, "a.go:3")
	if code != 0 {
		t.Fatalf("exit %d: %s\n%s", code, errw, out)
	}
	q := decodeWindow(t, out)
	if !replaced {
		t.Error("the read did not reach the afterWindowRead seam")
	}
	if q[0].Lines != 3 || q[0].Plan == nil || q[0].Plan.Snapped == nil || q[0].Plan.Snapped.Key != "a.F" {
		t.Errorf("a replaced source must not change the answer: %+v", q[0])
	}
}

// LX-6 r1 F2 and F3: an input over the size bound is an unreadable entry in both modes, beside a valid neighbour.
func TestWindowOversizeIsUnreadableInBothModes(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.go", "package a\n\nfunc F() {}\n")
	write(t, root, "big.go", strings.Repeat("\n", lang.DefaultMaxFileBytes+1))
	for _, mode := range [][]string{{"-in-process"}, {}} {
		args := append(append([]string{}, mode...), "-root", root, "big.go:1", "a.go:3")
		out, errw, code := runWindow(t, args...)
		if code != 1 {
			t.Errorf("%v: exit %d, want 1: %s", mode, code, errw)
		}
		q := decodeWindow(t, out)
		if len(q) != 2 || q[0].Plan != nil || !strings.Contains(q[0].Error, "larger than") {
			t.Errorf("%v: oversize: %+v", mode, q)
			continue
		}
		if q[1].Error != "" || q[1].Plan == nil || q[1].Plan.Snapped == nil || q[1].Plan.Snapped.Key != "a.F" {
			t.Errorf("%v: the neighbour still answers: %+v", mode, q[1])
		}
	}
}

// LX-6 r1 F3: a missing file beside a valid one exits 1 in both modes and the neighbour answers.
func TestWindowUnreadableEntryExitsUnreadableInBothModes(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.go", "package a\n\nfunc F() {}\n")
	for _, mode := range [][]string{{"-in-process"}, {}} {
		args := append(append([]string{}, mode...), "-root", root, "gone.go:1", "a.go:3")
		out, _, code := runWindow(t, args...)
		q := decodeWindow(t, out)
		if code != 1 || len(q) != 2 || q[0].Error == "" || q[0].Plan != nil || q[1].Plan == nil || q[1].Error != "" {
			t.Errorf("%v: exit %d %+v", mode, code, q)
		}
	}
}

// LX-6 r1 F6: PATH:LINE may come before the flags (spec 6.4), and flags and paths may mix.
func TestWindowFlagsAfterThePath(t *testing.T) {
	want, errw, code := runWindow(t, "-root", windowSrc, "-size", "5", "doc.go:14", "doc.go:5")
	if code != 0 {
		t.Fatalf("flag-first exit %d: %s", code, errw)
	}
	for name, args := range map[string][]string{
		"path-first":  {"doc.go:14", "doc.go:5", "-root", windowSrc, "-size", "5"},
		"interleaved": {"-root", windowSrc, "doc.go:14", "-size", "5", "doc.go:5"},
		"one flag":    {"-root", windowSrc, "doc.go:14", "-size=5", "doc.go:5"},
		"terminator":  {"-root", windowSrc, "-size", "5", "--", "doc.go:14", "doc.go:5"},
	} {
		got, errw, code := runWindow(t, args...)
		if code != 0 || got != want {
			t.Errorf("%s: exit %d %s\n%s", name, code, errw, got)
		}
	}
	for name, args := range map[string][]string{
		"unknown flag after the path": {"-root", windowSrc, "doc.go:14", "-nope"},
		"bad size after the path":     {"-root", windowSrc, "doc.go:14", "-size", "0"},
		"flag with no value":          {"-root", windowSrc, "doc.go:14", "-size"},
	} {
		if o, _, code := runWindow(t, args...); code != 2 || o != "" {
			t.Errorf("%s: exit %d stdout %q, want 2 and none", name, code, o)
		}
	}
}

// LX-6 r2 K51: an acquisition that outlasts its deadline is an unreadable entry in both modes, the batch goes on,
// and a child that holds the stalled acquisition is ended rather than reused.
func TestWindowAcquireDeadlineThenHealthyQuery(t *testing.T) {
	shortTimings(t)
	root := t.TempDir()
	write(t, root, "a.go", "package a\n\nfunc F() {}\n")
	write(t, root, "stall-acquire.txt", "x\n")
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(2)) // at one slot the abandoned stall makes the in-process neighbor read-busy
	stallAcquisitions(t)                            // in-process stalls end at cleanup; the supervised child's stall dies with the child
	for _, mode := range []string{"in-process", "supervised"} {
		args := []string{"-root", root, "-deadline", "300ms", "stall-acquire.txt:1", "a.go:3"}
		if mode == "in-process" {
			args = append([]string{"-in-process"}, args...)
		}
		out, errw, code := runWindow(t, args...)
		if code != 1 {
			t.Fatalf("%s: exit %d: %s\n%s", mode, code, errw, out)
		}
		q := decodeWindow(t, out)
		if len(q) != 2 || q[0].Plan != nil || !strings.Contains(q[0].Error, "read-deadline") || q[1].Plan == nil || q[1].Error != "" {
			t.Errorf("%s: %+v", mode, q)
		}
	}
}

// LX-6 r2 K51: the supervisor ends a child that answered with an abandoned acquisition.
func TestWindowTaskAbandonedOnReadDeadline(t *testing.T) {
	task := windowTask(readConfig{deadline: time.Second})
	if !task.abandoned(windowEntry{Path: "x", Error: "read-deadline: reading the file passed its 1s deadline"}) {
		t.Error("a read-deadline entry holds a blocked goroutine: the child must be ended")
	}
	if task.abandoned(windowEntry{Path: "x", Error: "not a regular file"}) {
		t.Error("an ordinary error does not abandon work")
	}
}

// LX-6 r2 K57: "--" taken as a flag's value is not the terminator, and a later "--" still is.
func TestParseFlagsAnywhereDashDash(t *testing.T) {
	newFS := func() (*flag.FlagSet, *string, *int) {
		fs := flag.NewFlagSet("window", flag.ContinueOnError)
		return fs, fs.String("root", ".", ""), fs.Int("size", 100, "")
	}
	fs, root, size := newFS()
	pos, err := parseFlagsAnywhere(fs, []string{"-root", "--", "a.go:1", "-size", "5"})
	if err != nil || *root != "--" || *size != 5 || len(pos) != 1 || pos[0] != "a.go:1" {
		t.Errorf("-root --: root %q size %d pos %v err %v", *root, *size, pos, err)
	}
	fs, _, size = newFS()
	pos, err = parseFlagsAnywhere(fs, []string{"a.go:1", "-size", "7", "--", "-b.go:2", "-size"})
	if err != nil || *size != 7 || len(pos) != 3 || pos[1] != "-b.go:2" || pos[2] != "-size" {
		t.Errorf("terminator: size %d pos %v err %v", *size, pos, err)
	}
}
