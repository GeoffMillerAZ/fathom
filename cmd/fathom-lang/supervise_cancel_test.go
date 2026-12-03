package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const cancelChildEnv = "FATHOM_LANG_TEST_CANCEL_CHILD"

// The child speaks the normal supervisor protocol and deliberately stops at
// a proven boundary of the second exchange.
func runCancellationChild(mode string) int {
	in := bufio.NewReader(os.Stdin)
	out := json.NewEncoder(os.Stdout)
	if _, err := in.ReadBytes('\n'); err != nil {
		return 10
	}
	if err := out.Encode(childHello{Ready: true}); err != nil {
		return 11
	}
	var first string
	line, err := in.ReadBytes('\n')
	if err != nil || json.Unmarshal(line, &first) != nil || first != "a.go" {
		return 12
	}
	if err := out.Encode(fileResult{Path: first, Result: &lang.Result{
		Dialect: "go",
		Symbols: []lang.Symbol{{Name: "Preserved", Line: 2, EndLine: 2}},
	}}); err != nil {
		return 13
	}
	switch mode {
	case "accepting":
		_, err = in.ReadByte()
	case "accepted":
		_, err = in.ReadBytes('\n')
	default:
		return 14
	}
	if err != nil {
		return 15
	}
	ready := os.NewFile(3, "cancel-test-boundary")
	if _, err := ready.Write([]byte{'!'}); err != nil {
		return 16
	}
	ready.Close()
	for {
		time.Sleep(time.Second)
	}
}

type cancellationRun struct {
	out, errw bytes.Buffer
	code      int
}

func TestLX4SharedSupervisorRetainsPartialReportOnCancellation(t *testing.T) {
	for _, mode := range []string{"accepting", "accepted"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			mark, signal, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer mark.Close()
			defer signal.Close()
			started := make(chan *exec.Cmd, 1)
			childCtx, stopChild := context.WithCancel(context.Background())
			defer stopChild()
			base := childCommand
			childCommand = func(_ context.Context, args []string) (*exec.Cmd, error) {
				// The supervisor owns request cancellation independently of
				// the process factory.
				cmd := exec.CommandContext(childCtx, os.Args[0], args...)
				cmd.Env = append(os.Environ(), cancelChildEnv+"="+mode)
				cmd.ExtraFiles = []*os.File{signal}
				started <- cmd
				return cmd, nil
			}
			defer func() { childCommand = base }()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			second := "b.go"
			if mode == "accepting" {
				second = strings.Repeat("b", 1<<20) + ".go"
			}
			result := make(chan *cancellationRun, 1)
			go func() {
				r := &cancellationRun{}
				r.code = run(ctx, []string{"extract", "-root", root, "a.go", second}, strings.NewReader(""), &r.out, &r.errw)
				result <- r
			}()
			var cmd *exec.Cmd
			select {
			case cmd = <-started:
			case <-time.After(5 * time.Second):
				t.Fatal("supervisor did not start the child")
			}
			boundary := make(chan error, 1)
			go func() {
				var got [1]byte
				_, err := io.ReadFull(mark, got[:])
				boundary <- err
			}()
			select {
			case err := <-boundary:
				if err != nil {
					cancel()
					stopChild()
					<-result
					t.Fatal(err)
				}
			case got := <-result:
				t.Fatalf("reader exited before the cancellation boundary, exit %d: %s", got.code, got.errw.String())
			case <-time.After(5 * time.Second):
				cancel()
				stopChild()
				<-result
				t.Fatal("native child did not reach the cancellation boundary")
			}
			cancel()
			var got *cancellationRun
			select {
			case got = <-result:
			case <-time.After(3 * time.Second):
				stopChild()
				<-result
				t.Fatal("supervisor did not cancel the stalled exchange")
			}
			if cmd.ProcessState == nil {
				t.Fatal("canceled reader process was not reaped")
			}
			if got.code != 1 || got.errw.Len() == 0 {
				t.Fatalf("exit %d, want a reported cancellation (stderr has %d bytes)", got.code, got.errw.Len())
			}
			var report struct{ Files []fileResult }
			if err := json.Unmarshal(got.out.Bytes(), &report); err != nil {
				t.Fatalf("cancellation withheld the partial report: %v", err)
			}
			if len(report.Files) != 2 || report.Files[0].Path != "a.go" || report.Files[0].Result == nil ||
				len(report.Files[0].Result.Symbols) != 1 || report.Files[0].Result.Symbols[0].Name != "Preserved" ||
				report.Files[1].Path != second || report.Files[1].Result != nil ||
				!strings.Contains(report.Files[1].Error, context.Canceled.Error()) {
				t.Fatalf("expected a completed first file and an explicit canceled item, got %d rows", len(report.Files))
			}
		})
	}
}

type observedCommandInput struct {
	io.Reader
	entered chan struct{}
}

func (in observedCommandInput) Read(buffer []byte) (int, error) {
	select {
	case <-in.entered:
	default:
		close(in.entered)
	}
	return in.Reader.Read(buffer)
}

func TestLX4CanceledInputKeepsCallerOwnershipAndAllowsFreshFinitePipe(t *testing.T) {
	previousThreads := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(previousThreads)
	root := t.TempDir()
	write(t, root, "a.go", "package a\nfunc Preserved() {}\n")
	previous, previousWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer previous.Close()
	defer previousWriter.Close()
	entered := make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	old := make(chan *cancellationRun, 1)
	go func() {
		r := &cancellationRun{}
		r.code = run(ctx, []string{"extract", "-root", root, "-siblings", "-", "a.go"}, observedCommandInput{previous, entered}, &r.out, &r.errw)
		old <- r
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("extract did not begin reading")
	}
	cancel()
	select {
	case got := <-old:
		if got.code != 1 || !strings.Contains(got.errw.String(), context.Canceled.Error()) {
			t.Fatalf("canceled input exit %d: %s", got.code, got.errw.String())
		}
	case <-time.After(3 * time.Second):
		previousWriter.Close()
		<-old
		t.Fatal("extract did not return while the caller-owned writer stayed open")
	}
	if _, err := previous.Stat(); err != nil {
		t.Fatalf("cancellation closed caller-owned input: %v", err)
	}
	finite, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer finite.Close()
	if _, err := io.WriteString(writer, "a.go\n"); err != nil {
		writer.Close()
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	fresh, done := context.WithTimeout(t.Context(), 3*time.Second)
	defer done()
	var out, errw bytes.Buffer
	if code := run(fresh, []string{"extract", "-root", root, "-siblings", "-", "a.go"}, finite, &out, &errw); code != 0 {
		t.Fatalf("fresh pipe exit %d: %s", code, errw.String())
	}
	var got struct{ Files []fileResult }
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || len(got.Files) != 1 ||
		got.Files[0].Result == nil || len(got.Files[0].Result.Symbols) != 1 ||
		got.Files[0].Result.Symbols[0].Name != "Preserved" {
		t.Fatalf("fresh finite pipe did not read with the old pipe open: %v, %s", err, out.String())
	}
}
