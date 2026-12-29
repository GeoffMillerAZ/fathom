// Copied from app-kit. Return a fix with: slipstock back app-kit

package text

import (
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

var consoleInfo = syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleScreenBufferInfo")

func terminalWidth(file *os.File) (int, bool) {
	var info struct {
		size, cursor [2]int16
		attrs        uint16
		window       [4]int16
		maxSize      [2]int16
	}
	ok, _, _ := consoleInfo.Call(file.Fd(), uintptr(unsafe.Pointer(&info)))
	runtime.KeepAlive(file)
	return int(info.window[2]) - int(info.window[0]) + 1, ok != 0
}
