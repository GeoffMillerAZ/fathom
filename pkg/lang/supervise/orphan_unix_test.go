//go:build unix

package supervise

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// parentEnv makes this test binary the parent of TestStuckChildEndsWithItsParent: it holds the folder to work in.
const parentEnv = "FATHOM_SUPERVISE_TEST_PARENT"

// A child stuck in one read never sees the end of its standard input, so its watchdog must see that the parent is gone.
func TestStuckChildEndsWithItsParent(t *testing.T) {
	if dir := os.Getenv(parentEnv); dir != "" {
		s := newTest(t, Options{})
		if _, err := s.Extract(t.Context(), goFile); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "pid"), []byte(strconv.Itoa(s.Pid())), 0o600); err != nil {
			t.Fatal(err)
		}
		_, _ = s.Extract(t.Context(), lang.File{Path: "hang.go", Src: goFile.Src})
		return
	}
	dir := t.TempDir()
	mark := filepath.Join(dir, "mark")
	parent := exec.Command(os.Args[0], "-test.run=^TestStuckChildEndsWithItsParent$")
	parent.Env = append(os.Environ(), parentEnv+"="+dir, markEnv+"="+mark)
	if err := parent.Start(); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the child hangs in its read", func() bool { _, err := os.Stat(mark); return err == nil })
	b, err := os.ReadFile(filepath.Join(dir, "pid"))
	if err != nil {
		t.Fatal(err)
	}
	child, err := strconv.Atoi(string(b))
	if err != nil || child <= 1 {
		t.Fatalf("child pid %q: %v", b, err)
	}
	t.Cleanup(func() { _ = syscall.Kill(child, syscall.SIGKILL) })
	if err := syscall.Kill(child, 0); err != nil {
		t.Fatalf("the child ended before its parent: %v", err)
	}
	if err := parent.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = parent.Wait()
	waitUntil(t, "the child ends after its parent", func() bool { return errors.Is(syscall.Kill(child, 0), syscall.ESRCH) })
}

func waitUntil(t *testing.T, what string, done func() bool) {
	t.Helper()
	for range 3000 {
		if done() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("waited 30s: %s", what)
}
