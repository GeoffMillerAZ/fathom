//go:build unix

package main

import (
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// LX-6 r1 F1 and F2: a stalled nonregular input (a FIFO nobody writes) is an unreadable entry in both modes, within
// the deadline, with a valid neighbour still answering.
func TestWindowStalledNonregularInput(t *testing.T) {
	shortTimings(t)
	root := t.TempDir()
	write(t, root, "a.go", "package a\n\nfunc F() {}\n")
	if err := syscall.Mkfifo(filepath.Join(root, "stall.go"), 0o644); err != nil {
		t.Skipf("no FIFO here: %v", err)
	}
	for _, mode := range [][]string{{"-in-process"}, {}} {
		type result struct {
			out  string
			code int
		}
		done := make(chan result, 1)
		go func() {
			args := append(append([]string{}, mode...), "-root", root, "-deadline", "50ms", "stall.go:1", "a.go:3")
			out, _, code := runWindow(t, args...)
			done <- result{out, code}
		}()
		select {
		case r := <-done:
			q := decodeWindow(t, r.out)
			if r.code != 1 || len(q) != 2 || q[0].Plan != nil || q[0].Error == "" || q[1].Plan == nil || q[1].Error != "" {
				t.Errorf("%v: exit %d %+v", mode, r.code, q)
			}
			if !strings.Contains(q[0].Error, "regular") {
				t.Errorf("%v: the entry should say the input is not a regular file: %q", mode, q[0].Error)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%v: a stalled input blocked past its 50ms deadline", mode)
		}
	}
}
