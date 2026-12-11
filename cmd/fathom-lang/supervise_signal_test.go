//go:build darwin || linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestSupervisedSIGINTScope(t *testing.T) {
	for _, tc := range []struct {
		name       string
		command    string
		args       []string
		wantReport bool
	}{
		{"supervised", "extract", []string{"a.go", "blocked.go"}, true},
		{"in-process", "extract", []string{"-in-process", "blocked.go"}, false},
		{"unrelated", "boundaries", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "a.go", "package sample\nfunc Preserved() {}\n")
			fifo := filepath.Join(root, "blocked.go")
			args := append([]string{tc.command, "-root", root}, tc.args...)
			if tc.command == "boundaries" {
				args = append(args, "-rules", fifo)
			}
			if err := syscall.Mkfifo(fifo, 0o600); err != nil {
				t.Fatal(err)
			}

			cmd := exec.CommandContext(t.Context(), os.Args[0], args...)
			cmd.Env = append(os.Environ(), "FATHOM_LANG_TEST_MAIN=1")
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			finished := make(chan struct{})
			go func() {
				err := cmd.Wait()
				close(finished)
				done <- err
			}()
			t.Cleanup(func() {
				select {
				case <-finished:
				default:
					_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
					<-finished
				}
			})
			deadline := time.Now().Add(5 * time.Second)
			for {
				fd, err := syscall.Open(fifo, syscall.O_WRONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
				if err == nil {
					defer syscall.Close(fd)
					break
				}
				if !errors.Is(err, syscall.ENXIO) || time.Now().After(deadline) {
					t.Fatalf("did not witness the blocked read: %v", err)
				}
				time.Sleep(5 * time.Millisecond)
			}
			if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGINT); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				var exit *exec.ExitError
				if !errors.As(err, &exit) {
					t.Fatalf("run needs a nonzero exit, got %v", err)
				}
				if !tc.wantReport {
					status := exit.Sys().(syscall.WaitStatus)
					if status.Signal() != syscall.SIGINT || stdout.Len() != 0 {
						t.Fatalf("default SIGINT exit: %v, stdout %q", err, stdout.String())
					}
					return
				}
				var report struct{ Files []fileResult }
				decodeErr := json.Unmarshal(stdout.Bytes(), &report)
				if exit.ExitCode() != 1 || decodeErr != nil || len(report.Files) != 2 ||
					report.Files[0].Path != "a.go" || report.Files[0].Result == nil ||
					report.Files[1].Path != "blocked.go" || report.Files[1].Result != nil ||
					report.Files[1].Error != "context canceled" {
					t.Fatalf("SIGINT exit %v: %s\n%s (decode: %v)", err, stderr.String(), stdout.String(), decodeErr)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("run did not exit after SIGINT")
			}
		})
	}
}

func TestSupervisedSIGINTRestoredBeforeWriting(t *testing.T) {
	root := t.TempDir()
	var source strings.Builder
	source.WriteString("package sample\n")
	for i := range 5000 {
		fmt.Fprintf(&source, "var Decl%d = %d\n", i, i)
	}
	write(t, root, "large.go", source.String())
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "extract", "-root", root, "large.go")
	cmd.Env = append(os.Environ(), "FATHOM_LANG_TEST_MAIN=1")
	cmd.Stdout = writer
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	writer.Close()
	finished := make(chan struct{})
	var waitErr error
	go func() {
		waitErr = cmd.Wait()
		close(finished)
	}()
	t.Cleanup(func() {
		select {
		case <-finished:
		default:
			_ = cmd.Process.Kill()
			<-finished
		}
	})
	if err := reader.SetReadDeadline(time.Now().Add(15 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var prefix [1]byte
	if _, err := io.ReadFull(reader, prefix[:]); err != nil || prefix[0] != '{' {
		t.Fatalf("did not witness the first byte of the JSON report: %q, %v", prefix[:], err)
	}
	// The rest of the large report cannot fit in the unread stdout pipe.
	if err := cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	select {
	case <-finished:
		var exit *exec.ExitError
		if !errors.As(waitErr, &exit) || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGINT {
			t.Fatalf("blocked output should keep default SIGINT: %v", waitErr)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("SIGINT canceled a finished read and left the output blocked")
	}
}

// A later supervised verb can keep ordinary SIGINT handling. Its child must
// honor the process-group interrupt once it accepts the unowned header.
func TestSupervisedChildHonorsSIGINTWithoutParentOwner(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "extract", "-root", t.TempDir(), "-supervised-child")
	cmd.Env = append(os.Environ(), "FATHOM_LANG_TEST_MAIN=1")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.ProcessState == nil {
			cancel()
			_ = cmd.Wait()
		}
	}()
	if err := json.NewEncoder(in).Encode(childHeader{}); err != nil {
		t.Fatal(err)
	}
	var hello childHello
	if err := json.NewDecoder(out).Decode(&hello); err != nil || !hello.Ready {
		t.Fatalf("waiting for child: %v, %+v", err, hello)
	}
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	var exit *exec.ExitError
	if err := cmd.Wait(); !errors.As(err, &exit) || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGINT {
		t.Fatalf("child must exit by SIGINT: %v", err)
	}
}

// F165 delta: an interrupt during the read of `check` exits 1 and keeps the rows the run completed, as the
// supervised verbs do. The handler covers the read only.
func TestCheckSIGINTKeepsCompletedRows(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.go", "package sample\nfunc Preserved() {}\n")
	fifo := filepath.Join(root, "blocked.go")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "check", "-root", root, "a.go", "blocked.go")
	cmd.Env = append(os.Environ(), "FATHOM_LANG_TEST_MAIN=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	finished := make(chan struct{})
	go func() {
		err := cmd.Wait()
		close(finished)
		done <- err
	}()
	t.Cleanup(func() {
		select {
		case <-finished:
		default:
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			<-finished
		}
	})
	deadline := time.Now().Add(5 * time.Second)
	for {
		fd, err := syscall.Open(fifo, syscall.O_WRONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
		if err == nil {
			defer syscall.Close(fd)
			break
		}
		if !errors.Is(err, syscall.ENXIO) || time.Now().After(deadline) {
			t.Fatalf("did not witness the blocked read: %v", err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		var exit *exec.ExitError
		var report struct{ Files []checkFile }
		decodeErr := json.Unmarshal(stdout.Bytes(), &report)
		if !errors.As(err, &exit) || exit.ExitCode() != 1 || decodeErr != nil || len(report.Files) != 2 ||
			report.Files[0].Path != "a.go" || !report.Files[0].Clean || !report.Files[0].Checked ||
			report.Files[1].Path != "blocked.go" || report.Files[1].Error != "context canceled" || report.Files[1].Checked {
			t.Fatalf("SIGINT exit %v: %s\n%s (decode: %v)", err, stderr.String(), stdout.String(), decodeErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("check did not exit after SIGINT")
	}
}
