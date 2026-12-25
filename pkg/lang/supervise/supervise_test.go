package supervise

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// markEnv names the file a hooked child writes before it hangs on hang.go.
const markEnv = "FATHOM_SUPERVISE_TEST_MARK"

// dieEnv makes a hooked child end itself while it reads d/c.go: once, leaving the named file, or "always".
const dieEnv = "FATHOM_SUPERVISE_TEST_DIE"

func TestMain(m *testing.M) {
	beforeRead = func(path string) {
		if mark := os.Getenv(markEnv); mark != "" && path == "hang.go" {
			os.WriteFile(mark, nil, 0o600)
			time.Sleep(time.Hour)
		}
		if die := os.Getenv(dieEnv); die != "" && path == "d/c.go" {
			if die == "always" {
				os.Exit(9)
			}
			if f, err := os.OpenFile(die, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600); err == nil {
				f.Close()
				os.Exit(9)
			}
		}
	}
	Hook()
	os.Exit(m.Run())
}

var goFile = lang.File{Path: "a.go", Src: []byte("package a\n\nfunc F() {}\n")}

func newTest(t *testing.T, o Options) *Supervised {
	t.Helper()
	s, err := NewSupervised(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func withoutHook(t *testing.T) {
	t.Helper()
	hooked = false
	t.Cleanup(func() { hooked = true })
}

func TestNewSupervisedFailsClosedWithoutHook(t *testing.T) {
	withoutHook(t)
	for name, o := range map[string]Options{"nothing": {}, "unpinned binary": {Binary: os.Args[0]}, "digest alone": {Digest: "sha256:00"}} {
		if s, err := NewSupervised(o); s != nil || !errors.Is(err, ErrNoSupervisor) {
			t.Errorf("%s: got a reader %t and %v, want ErrNoSupervisor and none", name, s != nil, err)
		}
	}
}

func TestSupervisedResultEqualsInProcess(t *testing.T) {
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	s := newTest(t, Options{})
	for _, f := range []lang.File{goFile, {Path: "b.py", Src: []byte("import os\n\ndef g():\n    os.getcwd()\n")}} {
		want, err := r.Extract(t.Context(), f)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		got, err := s.Extract(ctx, f)
		cancel() // the child outlives the context of one call
		if err != nil {
			t.Fatal(err)
		}
		a, _ := json.Marshal(want)
		b, _ := json.Marshal(got)
		if string(a) != string(b) || (want.SyntaxErrors == nil) != (got.SyntaxErrors == nil) || (want.Joins == nil) != (got.Joins == nil) {
			t.Errorf("%s: the supervised result differs from the in-process one", f.Path)
		}
	}
}

func TestSupervisedChildKilledMidRead(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "mark")
	t.Setenv(markEnv, mark)
	s := newTest(t, Options{})
	go func() {
		for i := 0; i < 2000; i++ {
			if _, err := os.Stat(mark); err == nil {
				if p, err := os.FindProcess(s.Pid()); err == nil {
					p.Kill()
				}
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	assertKilled(t, s, StopDied)
}

func TestSupervisedDeadlineKill(t *testing.T) {
	t.Setenv(markEnv, filepath.Join(t.TempDir(), "mark"))
	assertKilled(t, newTest(t, Options{Deadline: 5 * time.Second, KillMargin: 100 * time.Millisecond}), StopDeadline)
}

func assertKilled(t *testing.T, s *Supervised, stop string) {
	t.Helper()
	got, err := s.Extract(t.Context(), lang.File{Path: "hang.go", Src: goFile.Src})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Incomplete || got.Stop != stop || len(got.Symbols) != 0 || len(got.Notes) != 1 {
		t.Errorf("incomplete=%t stop=%q symbols=%d notes=%d, want an Incomplete read stopped %q", got.Incomplete, got.Stop, len(got.Symbols), len(got.Notes), stop)
	}
	if next, err := s.Extract(t.Context(), goFile); err != nil || next.Incomplete || len(next.Symbols) != 1 {
		t.Errorf("the file after the kill did not read: %v", err)
	}
}

func TestSupervisedPinnedBinary(t *testing.T) {
	withoutHook(t)
	bin, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	s := newTest(t, Options{Binary: os.Args[0], Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(bin))})
	if got, err := s.Extract(t.Context(), goFile); err != nil || len(got.Symbols) != 1 {
		t.Fatalf("the pinned binary did not read: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Extract(t.Context(), goFile); !errors.Is(err, lang.ErrClosed) {
		t.Errorf("after Close: %v, want lang.ErrClosed", err)
	}
	bad := fmt.Sprintf("sha256:%x", sha256.Sum256(nil))
	if s, err := NewSupervised(Options{Binary: os.Args[0], Digest: bad}); s != nil || !errors.Is(err, ErrDigest) {
		t.Errorf("got a reader %t and %v, want ErrDigest and none", s != nil, err)
	}
}

// A call waiting for the child honors its own context.
func TestSupervisedQueuedCallHonorsContext(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "mark")
	t.Setenv(markEnv, mark)
	s := newTest(t, Options{})
	hung, stopHung := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := s.Extract(hung, lang.File{Path: "hang.go", Src: goFile.Src})
		done <- err
	}()
	defer func() {
		stopHung()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("the hung read: %v, want context.Canceled", err)
		}
	}()
	for deadline := time.Now().Add(60 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(mark); err == nil {
			break
		} else if time.Now().After(deadline) {
			t.Fatal("the child did not reach the hung read")
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := s.Extract(ctx, goFile)
	if took := time.Since(start); !errors.Is(err, context.DeadlineExceeded) || took > 5*time.Second {
		t.Errorf("the queued call returned %v after %v, want its own deadline", err, took)
	}
}
