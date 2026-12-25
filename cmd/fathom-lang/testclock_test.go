package main

import (
	"syscall"
	"testing"
	"time"
)

// hangLimit tells a stopped process from a slow one. A test waits this long before it reports a hang, so a loaded host
// does not read as a defect. A test that measures work uses cpuTime.
const hangLimit = 60 * time.Second

// cpuTime is the processor time this process has used. Unlike the wall clock it does not grow while other work runs.
func cpuTime(t *testing.T) time.Duration {
	t.Helper()
	var u syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &u); err != nil {
		t.Fatal(err)
	}
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}
