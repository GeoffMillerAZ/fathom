//go:build linux || darwin

package deps_test

import (
	"path/filepath"
	"syscall"
	"testing"
)

// Item 3: a declared FIFO is not called a symbolic link.
func TestNeedsCheckDeclaredFIFO(t *testing.T) {
	root := checkTree(t)
	if err := syscall.Mkfifo(filepath.Join(root, "lib/a/pipe"), 0o644); err != nil {
		t.Skipf("no FIFO here: %v", err)
	}
	assertWhy(t, root, "lib/a/pipe")
}
