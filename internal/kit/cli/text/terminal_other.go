// Copied from app-kit. Return a fix with: slipstock back app-kit

//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !windows

package text

import "os"

func terminalWidth(*os.File) (int, bool) { return 0, false }
