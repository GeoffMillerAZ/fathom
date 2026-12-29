package supervise

// The parent and child halves of the wire. The parent writes one header line and then one input per line to the
// child's standard input, and the child writes one JSON line per input, after a first line that says it is ready.
// The parent sends an input only after the answer to the last one, so the input in hand is always known.
//
// The parent kills and restarts the child when
//   - an input takes longer than the read deadline plus the kill margin,
//   - the child ends in the middle of an input, by any cause, including a fatal stack overflow,
//   - the child's own watchdog finds it past its memory limit and exits, and
//   - the child answered by abandoning its parser at the deadline (the parser still burns a core there).

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/geoffmilleraz/fathom/internal/readlimit"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const (
	// exitMemory is the exit status of a child whose watchdog found it past its memory limit. No other path exits with it.
	exitMemory = 75
	// exitOrphan is the exit status of a child whose watchdog found its parent gone. Nobody is left to read it.
	exitOrphan = 76
	// memoryPoll is how often the child's watchdog reads the runtime's memory and looks for its parent.
	memoryPoll = 100 * time.Millisecond
	// killedNotePrefix starts the one note of a file whose read ended the child or passed its time.
	killedNotePrefix = "read-killed: "
)

// Entry is one answer on the wire.
type Entry[T any] struct {
	Path   string `json:"path"`
	Error  string `json:"error"`
	Result T      `json:"result"`
}

// Header is the first line the parent writes to the child.
type Header struct {
	Siblings               []string `json:"siblings,omitempty"`
	ParentHandlesInterrupt bool     `json:"parent_handles_interrupt,omitempty"`
}

// Hello is the child's first line: it is ready, or why it is not.
type Hello struct {
	Ready bool   `json:"ready,omitempty"`
	Fatal string `json:"fatal,omitempty"`
}

// Task is what differs between the reads of one child protocol.
type Task[T any] struct {
	// Killed is the entry of an input the child could not finish. stop is a Stop value and why says it in words.
	Killed func(shown, stop, why string) Entry[T]
	// Abandoned says that an entry reports a parser the child gave up on, which is still running there.
	Abandoned func(Entry[T]) bool
}

type interruptKey struct{}

// OwnsInterrupt marks a context whose caller catches SIGINT, so a child started under it ignores the signal and
// the parent reaps it.
func OwnsInterrupt(ctx context.Context) context.Context {
	return context.WithValue(ctx, interruptKey{}, true)
}

// Serve is the child's half: read the header, open the reader (which says why it cannot be built as a fatal
// hello), say it is ready, and answer one input per line until standard input ends. It exits the process with a
// status of its own once the process holds more than memory bytes.
func Serve[T any](ctx context.Context, memory uint64, in io.Reader, out io.Writer,
	open func(hdr Header) (read func(context.Context, string) (Entry[T], error), done func(), err error)) error {
	parent := os.Getppid()
	watch(memory, func() bool { return os.Getppid() != parent }, os.Exit)
	br := bufio.NewReaderSize(in, 1<<20)
	bw := bufio.NewWriterSize(out, 1<<20)
	enc := json.NewEncoder(bw)
	line, err := br.ReadBytes('\n')
	if err != nil {
		return fmt.Errorf("supervised child: no header: %w", err)
	}
	var hdr Header
	if err := json.Unmarshal(line, &hdr); err != nil {
		return fmt.Errorf("supervised child: bad header: %w", err)
	}
	if hdr.ParentHandlesInterrupt {
		// The parent catches group SIGINT during the read and reaps the child.
		signal.Ignore(os.Interrupt)
	}
	read, done, err := open(hdr)
	if err != nil {
		enc.Encode(Hello{Fatal: err.Error()})
		bw.Flush()
		return err
	}
	defer done()
	enc.Encode(Hello{Ready: true})
	if err := bw.Flush(); err != nil {
		return err
	}
	for {
		line, err := br.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			var p string
			if jerr := json.Unmarshal(line, &p); jerr != nil {
				return fmt.Errorf("supervised child: bad path line: %w", jerr)
			}
			fr, rerr := read(ctx, p)
			if rerr != nil {
				return rerr
			}
			w := toWire(fr)
			w.Recycle = readlimit.RecycleChild(ctx)
			if err := enc.Encode(w); err != nil {
				return err
			}
			if err := bw.Flush(); err != nil {
				return err
			}
			if w.Recycle {
				return nil
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

// watch polls about every memoryPoll and calls exit once the process holds more than limit bytes from the operating
// system (the runtime's Sys less what it has handed back), or once its parent is gone. Memory is the child's own
// limit: the parent cannot read a child's memory without a platform call, and a child past its limit has little
// time left to be asked. A child stuck in a read never sees the end of its standard input, so without the second
// test it would outlive a killed parent. A platform that never changes the parent id keeps only the memory limit.
func watch(limit uint64, orphaned func() bool, exit func(int)) {
	var m runtime.MemStats
	var poll func()
	poll = func() {
		if orphaned() {
			exit(exitOrphan)
			return
		}
		runtime.ReadMemStats(&m)
		if m.Sys-m.HeapReleased > limit {
			exit(exitMemory)
			return
		}
		time.AfterFunc(memoryPoll, poll) // a timer callback, so no goroutine of this package outlives the run
	}
	time.AfterFunc(memoryPoll, poll)
}

// Ask sends one input to s's child and returns its answer, starting or restarting the child as needed. An input
// whose read ends the child, or passes its time, is task.Killed. The error is for a run that cannot go on (a
// cancelled context, a child that will not start). shown names the input in the entry and the error.
func Ask[T any](ctx context.Context, s *Supervised, input, shown string, task Task[T]) (Entry[T], error) {
	// Waiting for another call's read ends with this call's context, and leaves that read its child.
	select {
	case s.slot <- struct{}{}:
	case <-ctx.Done():
		return Entry[T]{}, fmt.Errorf("%s: %w", shown, ctx.Err())
	}
	defer s.unlock()
	if s.closed {
		return Entry[T]{}, lang.ErrClosed
	}
	if err := ctx.Err(); err != nil {
		s.kill()
		return Entry[T]{}, fmt.Errorf("%s: %w", shown, err)
	}
	if s.cmd == nil {
		if err := s.start(ctx); err != nil {
			return Entry[T]{}, err
		}
	}
	request, _ := json.Marshal(input)
	reply, out, err := s.exchange(ctx, s.opts.Deadline+s.opts.KillMargin, append(request, '\n'))
	switch {
	case out == readlimit.Canceled || err != nil && ctx.Err() != nil:
		s.kill()
		return Entry[T]{}, fmt.Errorf("%s: %w", shown, ctx.Err())
	case out == readlimit.DeadlineExceeded:
		s.kill()
		return task.Killed(shown, StopDeadline, fmt.Sprintf("the reader process passed the %v read deadline and a %v margin on this file and was killed", s.opts.Deadline, s.opts.KillMargin)), nil
	case err != nil:
		when := "before it took"
		if reply.sent {
			when = "while it read"
		}
		stop, how := s.reap()
		return task.Killed(shown, stop, "the reader process ended "+when+" this file ("+how+")"), nil
	}
	var w wireEntry[T]
	if err := json.Unmarshal(reply.line, &w); err != nil {
		s.kill()
		return task.Killed(shown, StopDied, "the reader process answered with something other than a result"), nil
	}
	fr := w.fromWire()
	if w.Recycle {
		s.reap()
	} else if task.Abandoned(fr) {
		s.kill() // the child gave up on a parser that is still running: end it rather than let it burn a core
	}
	return fr, nil
}

type childReply struct {
	line []byte
	sent bool
}

// exchange bounds both the request write and the reply read. Local references
// keep the exchange valid until killing the child releases its pipes.
func (s *Supervised) exchange(ctx context.Context, d time.Duration, request []byte) (childReply, readlimit.Outcome, error) {
	in, out := s.stdin, s.out
	return readlimit.Run(ctx, nil, d, func() (childReply, error) {
		if _, err := in.Write(request); err != nil {
			return childReply{}, err
		}
		line, err := out.ReadBytes('\n')
		return childReply{line: line, sent: true}, err
	})
}

// start launches a child and waits for it to say it is ready.
func (s *Supervised) start(ctx context.Context) error {
	cmd, err := s.opts.Command(ctx)
	if err != nil {
		return err
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	tail := &headBuffer{max: 8192}
	cmd.Stderr = tail
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting the reader process: %w", err)
	}
	s.cmd, s.stdin, s.out, s.stderr = cmd, stdin, bufio.NewReaderSize(stdout, 1<<20), tail
	s.pid.Store(int64(cmd.Process.Pid))
	hdr, _ := json.Marshal(Header{
		Siblings:               s.opts.Siblings,
		ParentHandlesInterrupt: ctx.Value(interruptKey{}) != nil,
	})
	reply, out, err := s.exchange(ctx, s.opts.StartupTimeout, append(hdr, '\n'))
	switch {
	case out == readlimit.Canceled || err != nil && ctx.Err() != nil:
		s.kill()
		return ctx.Err()
	case out == readlimit.DeadlineExceeded:
		s.kill()
		return fmt.Errorf("the reader process was not ready in %v", s.opts.StartupTimeout)
	case err != nil:
		_, how := s.reap()
		return fmt.Errorf("the reader process did not start: %s", how)
	}
	var hello Hello
	if err := json.Unmarshal(reply.line, &hello); err != nil || (!hello.Ready && hello.Fatal == "") {
		s.kill()
		return errors.New("the reader process said something other than ready")
	}
	if hello.Fatal != "" {
		s.kill()
		return errors.New(hello.Fatal)
	}
	return nil
}

// kill ends the child and reaps it.
func (s *Supervised) kill() {
	if s.cmd == nil {
		return
	}
	if s.cmd.Process != nil {
		s.cmd.Process.Kill()
	}
	s.reap()
}

// reap waits for the child, which is ending or was killed, and says how it ended. A child that has not exited
// after the wait grace is killed. The next read starts a new one.
func (s *Supervised) reap() (stop, how string) {
	cmd, tail := s.cmd, s.stderr
	s.cmd, s.stdin, s.out, s.stderr = nil, nil, nil, nil
	s.pid.Store(0)
	if cmd == nil {
		return StopDied, "no reader process"
	}
	err := waitChild(cmd, s.opts.WaitGrace)
	var ee *exec.ExitError
	switch {
	case err == nil:
		return StopDied, "the reader process exited"
	case errors.As(err, &ee) && ee.ExitCode() == exitMemory:
		return StopMemory, fmt.Sprintf("the reader process passed its memory limit of %d bytes and exited", s.opts.MaxMemory)
	}
	how = err.Error()
	if f := tail.fatalLine(); f != "" {
		how += ": " + f
	}
	return StopDied, how
}

// waitChild waits for cmd to exit and kills it when it does not within grace.
func waitChild(cmd *exec.Cmd, grace time.Duration) error {
	killed := make(chan struct{})
	timer := time.AfterFunc(grace, func() {
		cmd.Process.Kill()
		close(killed)
	})
	err := cmd.Wait()
	if !timer.Stop() {
		<-killed
	}
	return err
}

// headBuffer keeps the first max bytes written to it: a child's standard error, of which only a runtime fatal's
// first line is ever shown. The runtime prints that line before the long goroutine trace, so the head holds it.
type headBuffer struct {
	mu  sync.Mutex
	max int
	b   []byte
}

func (t *headBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if room := t.max - len(t.b); room > 0 {
		if len(p) < room {
			room = len(p)
		}
		t.b = append(t.b, p[:room]...)
	}
	return len(p), nil
}

// fatalLine is the line of a Go runtime fatal ("fatal error: stack overflow"), and "" when the child wrote none. It is
// the runtime's own text and never the file's.
func (t *headBuffer) fatalLine() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, l := range strings.Split(string(t.b), "\n") {
		if strings.HasPrefix(l, "fatal error: ") {
			if len(l) > 120 {
				l = l[:120]
			}
			return l
		}
	}
	return ""
}

// wireEntry is one answer on the wire: the entry and, for an extract result, what its JSON form leaves out
// (Joins, and a completed syntax check that found nothing), so a supervised read equals an in-process one.
type wireEntry[T any] struct {
	Entry[T]
	Joins         *lang.Joins `json:"joins,omitempty"`
	SyntaxChecked bool        `json:"syntax_checked,omitempty"`
	Recycle       bool        `json:"recycle,omitempty"`
}

func toWire[T any](fr Entry[T]) wireEntry[T] {
	w := wireEntry[T]{Entry: fr}
	if r, ok := any(fr.Result).(*lang.Result); ok && r != nil {
		w.Joins = r.Joins
		w.SyntaxChecked = r.SyntaxErrors != nil && len(r.SyntaxErrors) == 0
	}
	return w
}

func (w wireEntry[T]) fromWire() Entry[T] {
	if r, ok := any(w.Result).(*lang.Result); ok && r != nil {
		r.Joins = w.Joins
		if w.SyntaxChecked {
			r.SyntaxErrors = []lang.SyntaxError{}
		}
	}
	return w.Entry
}
