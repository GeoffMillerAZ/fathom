package supervise

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/geoffmilleraz/fathom/internal/readlimit"
)

func TestRecycleChildExitsWithInputOpen(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestRecycleHelper$")
	cmd.Env = append(os.Environ(), "FATHOM_RECYCLE_HELPER=1", "GORACE=atexit_sleep_ms=0")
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
	defer cmd.Process.Kill()
	defer in.Close()
	if _, err := fmt.Fprint(in, "{}\n\"recycle\"\n\"next\"\n"); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(out)
	if _, err := br.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	answer, err := br.ReadString('\n')
	if err != nil || !strings.Contains(answer, `"recycle":true`) {
		t.Fatalf("answer=%q err=%v", answer, err)
	}
	wait := make(chan error, 1)
	go func() { wait <- cmd.Wait() }()
	select {
	case err := <-wait:
		if err != nil {
			t.Fatalf("child exit: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("child did not exit while input remained open")
	}
}

func TestRecycleHelper(t *testing.T) {
	if os.Getenv("FATHOM_RECYCLE_HELPER") != "1" {
		return
	}
	recycled := false
	err := Serve(readlimit.WithChildRecycle(context.Background(), func() bool { return recycled }), 4<<30, os.Stdin, os.Stdout, func(Header) (func(context.Context, string) (Entry[int], error), func(), error) {
		return func(_ context.Context, p string) (Entry[int], error) {
			recycled = p == "recycle"
			return Entry[int]{Path: p, Result: os.Getpid()}, nil
		}, func() {}, nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func TestRecycleSubprocess(t *testing.T) {
	s := newTest(t, Options{Deadline: time.Second, WaitGrace: time.Second, Command: func(context.Context) (*exec.Cmd, error) {
		cmd := exec.Command(os.Args[0], "-test.run=^TestRecycleHelper$")
		cmd.Env = append(os.Environ(), "FATHOM_RECYCLE_HELPER=1")
		return cmd, nil
	}})
	task := Task[int]{Killed: func(p, stop, why string) Entry[int] { return Entry[int]{Path: p, Error: stop + why} }, Abandoned: func(Entry[int]) bool { return false }}
	first, err := Ask(t.Context(), s, "recycle", "recycle", task)
	if err != nil || first.Error != "" || first.Result == 0 || s.Pid() != 0 {
		t.Fatalf("first=%+v pid=%d err=%v", first, s.Pid(), err)
	}
	second, err := Ask(t.Context(), s, "next", "next", task)
	if err != nil || second.Error != "" || second.Result == 0 || second.Result == first.Result || s.Pid() != second.Result {
		t.Fatalf("second=%+v first=%+v pid=%d err=%v", second, first, s.Pid(), err)
	}
}

func TestRecycleWireAndStop(t *testing.T) {
	for _, tc := range []struct {
		name    string
		recycle bool
		want    string
	}{
		{"ordinary", false, "{\"ready\":true}\n{\"path\":\"one\",\"error\":\"\",\"result\":1}\n{\"path\":\"two\",\"error\":\"\",\"result\":1}\n"},
		{"recycle", true, "{\"ready\":true}\n{\"path\":\"one\",\"error\":\"\",\"result\":1,\"recycle\":true}\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := Serve(readlimit.WithChildRecycle(context.Background(), func() bool { return tc.recycle }), 4<<30, strings.NewReader("{}\n\"one\"\n\"two\"\n"), &out, func(Header) (func(context.Context, string) (Entry[int], error), func(), error) {
				return func(_ context.Context, p string) (Entry[int], error) { return Entry[int]{Path: p, Result: 1}, nil }, func() {}, nil
			})
			if err != nil || out.String() != tc.want {
				t.Fatalf("output=%q err=%v want=%q", out.String(), err, tc.want)
			}
		})
	}
}
