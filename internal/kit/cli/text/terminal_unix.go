// Copied from app-kit. Return a fix with: slipstock back app-kit

//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package text

import (
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

func terminalWidth(file *os.File) (int, bool) {
	var size struct{ rows, cols, x, y uint16 }
	_, _, err := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&size)))
	runtime.KeepAlive(file)
	return int(size.cols), err == 0
}
