//go:build unix

package main

import (
	"os"
	"syscall"
)

// openForRead opens path without blocking, so a FIFO nobody writes (or one swapped in after a Stat) opens at once
// and is then refused by its mode. A regular file opens the same either way.
func openForRead(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}
