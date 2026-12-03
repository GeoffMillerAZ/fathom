package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Inject the signal synchronously while publishing the record. The fake
// subscription delivers through the channel used by the real drainer.
func runDaemonRecordSignalHelper() int {
	number, err := strconv.Atoi(os.Getenv("HK4_SIGNAL"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	sig := syscall.Signal(number)
	var queue chan<- os.Signal
	var subscribed []os.Signal
	out := writerFunc(func(p []byte) (int, error) {
		n, err := os.Stdout.Write(p)
		if err != nil || !strings.Contains(string(p), "daemon record: ") {
			return n, err
		}
		if !slices.Contains(subscribed, os.Signal(sig)) {
			fmt.Fprintf(os.Stderr, "daemon record published before subscribing to %s\n", sig)
			os.Exit(2)
		}
		select {
		case queue <- sig:
		default:
			fmt.Fprintln(os.Stderr, "startup signal queue cannot retain a signal during publication")
			os.Exit(2)
		}
		return n, nil
	})
	args := []string{"--store", os.Getenv("HK4_STORE"), "--addr", "127.0.0.1:0", "--call-log", ""}
	if os.Getenv("HK4_MANAGED") == "true" {
		args = append(args, "--managed")
	}
	return runServeHTTPWithSignalNotify(args, out, out, func(sigs chan<- os.Signal, names ...os.Signal) {
		queue, subscribed = sigs, names
	})
}

func TestDaemonRecordSignalAtPublication(t *testing.T) {
	if testing.Short() {
		t.Skip("spawns serve-http")
	}
	for _, tc := range []struct {
		name    string
		signal  syscall.Signal
		managed bool
		exit    int
	}{
		{"unmanaged SIGTERM", syscall.SIGTERM, false, 143},
		{"unmanaged SIGINT", syscall.SIGINT, false, 130},
		{"unmanaged SIGHUP", syscall.SIGHUP, false, 129},
		{"managed SIGTERM", syscall.SIGTERM, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0])
			cmd.Env = append(os.Environ(),
				testHelperEnv+"=hk4-serve-record",
				"HK4_STORE="+filepath.Join(t.TempDir(), "scratch.sqlite"),
				"HK4_SIGNAL="+strconv.Itoa(int(tc.signal)),
				"HK4_MANAGED="+strconv.FormatBool(tc.managed),
				"XPC_SERVICE_NAME=",
			)
			logBytes, err := cmd.CombinedOutput()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.exit {
				t.Fatalf("serve-http on %s: %v, want exit %d\n%s", tc.signal, err, tc.exit, logBytes)
			}
			log := string(logBytes)
			reason := "signal " + tc.signal.String()
			if tc.managed {
				reason = "drain: " + tc.signal.String()
				if !strings.Contains(log, "— exit 0") {
					t.Fatalf("managed daemon did not finish draining:\n%s", log)
				}
			}
			if !strings.Contains(log, reason) {
				t.Fatalf("exit reason %q absent:\n%s", reason, log)
			}
			var recordPath string
			scan := bufio.NewScanner(strings.NewReader(log))
			for scan.Scan() {
				if _, rest, ok := strings.Cut(scan.Text(), "daemon record: "); ok {
					recordPath, _, _ = strings.Cut(rest, " (call log")
					break
				}
			}
			if recordPath == "" {
				t.Fatalf("daemon record was never published:\n%s", log)
			}
			if _, err := os.Stat(recordPath); !os.IsNotExist(err) {
				t.Fatalf("record %s remains after %s (stat: %v)", recordPath, tc.signal, err)
			}
		})
	}
}
