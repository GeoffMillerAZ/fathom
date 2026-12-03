package main

// supervise.go -- the process boundary for fathom-lang supervised reads (ADR-092, the read guarantee).
// The shared supervisor takes a task: the child's arguments, the entry of a killed item and
// the name an item is shown by.
//
// pkg/lang returns by a deadline, but Go cannot interrupt a goroutine and a fatal stack overflow or a parser that
// allocates without bound ends or starves the process that runs it. So extract reads in a child: this same binary,
// started with a hidden flag. The parent writes one header line (the sibling list) and then one path per line to
// the child's standard input, and the child writes one JSON line per file, after a first line that says it is
// ready. The parent sends a path only after the answer to the last one, so the file in hand is always known.
//
// The parent kills and restarts the child when
//   - a file takes longer than the read deadline plus killMargin (a hang the library's deadline could not end),
//   - the child ends in the middle of a file, by any cause, including a fatal stack overflow,
//   - the child's own watchdog, which polls the Go runtime's memory about every 100 ms, finds it past
//     -max-memory and exits with exitMemory, and
//   - the child answered a file by abandoning its parser at the deadline (the parser still burns a core there).
//
// The file in hand then reads Incomplete with the reason in its notes, the batch goes on with the next file, and
// the output of a batch that faults nowhere is byte-equal to -in-process (TestSupervisedOutputEqualsInProcess).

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
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/geoffmilleraz/fathom/internal/readlimit"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const (
	// defaultMaxMemory is the memory the child may hold.
	defaultMaxMemory = "4GiB"
	// exitMemory is the exit status of a child whose watchdog found it past -max-memory. No other path exits with it.
	exitMemory = 75
	// memoryPoll is how often the child's watchdog reads the runtime's memory.
	memoryPoll = 100 * time.Millisecond
	// killedNotePrefix starts the one note of a file whose read ended the child or passed its time.
	killedNotePrefix = "read-killed: "
)

// The supervisor's timings, variables so a test can shorten them.
var (
	// killMargin is how long past the read deadline the parent waits for a file before it kills the child.
	killMargin = 10 * time.Second
	// startupTimeout is how long the parent waits for a child to build its Reader.
	startupTimeout = 2 * time.Minute
	// childCommand builds the command that starts the child with args, which ctx ends. A test replaces it to
	// re-execute the test binary.
	childCommand = func(ctx context.Context, args []string) (*exec.Cmd, error) {
		exe, err := os.Executable()
		if err != nil {
			return nil, err
		}
		return exec.CommandContext(ctx, exe, args...), nil
	}
	// waitGrace is how long a child that is ending, or was told to, has to exit before it is killed.
	waitGrace = 5 * time.Second
)

// parseSize reads a byte count: a number, with an optional K, M or G (or KiB, MiB, GiB) suffix, all powers of 1024.
func parseSize(s string) (uint64, error) {
	t := strings.ToUpper(strings.TrimSpace(s))
	mult := uint64(1)
	for _, u := range []struct {
		suffix string
		mult   uint64
	}{{"GIB", 1 << 30}, {"MIB", 1 << 20}, {"KIB", 1 << 10}, {"GB", 1 << 30}, {"MB", 1 << 20}, {"KB", 1 << 10}, {"G", 1 << 30}, {"M", 1 << 20}, {"K", 1 << 10}, {"B", 1}} {
		if strings.HasSuffix(t, u.suffix) {
			t, mult = strings.TrimSpace(strings.TrimSuffix(t, u.suffix)), u.mult
			break
		}
	}
	n, err := strconv.ParseUint(t, 10, 64)
	if err != nil || n == 0 || n > (1<<62)/mult {
		return 0, fmt.Errorf("-max-memory %q is not a size such as 512MiB or 4GiB", s)
	}
	return n * mult, nil
}

// childHeader is the first line the parent writes to the child.
type childHeader struct {
	Siblings               []string `json:"siblings"`
	ParentHandlesInterrupt bool     `json:"parent_handles_interrupt,omitempty"`
}

// childHello is the first line the child writes: ready, or why it cannot be.
type childHello struct {
	Ready bool   `json:"ready"`
	Fatal string `json:"fatal"`
}

// runChild is extract's child half: build the Reader, say so, and answer one path per line until standard input ends.
func runChild(ctx context.Context, cfg readConfig, root string, memory uint64, in io.Reader, out io.Writer) error {
	return serveChild(ctx, memory, in, out, func(hdr childHeader) (func(context.Context, string) (fileResult, error), func(), error) {
		rootAbs, err := filepath.Abs(root)
		if err != nil {
			return nil, nil, err
		}
		r, err := lang.New(cfg.options()...)
		if err != nil {
			return nil, nil, err
		}
		read := func(ctx context.Context, p string) (fileResult, error) {
			return readOne(ctx, r, rootAbs, hdr.Siblings, p)
		}
		return read, func() { r.Close() }, nil
	})
}

// serveChild is the child's half for every command: read the header, open the command's reader (which says why it
// cannot be built as a fatal hello), say it is ready, and answer one item per line until standard input ends.
func serveChild[T any](ctx context.Context, memory uint64, in io.Reader, out io.Writer,
	open func(hdr childHeader) (read func(context.Context, string) (entry[T], error), done func(), err error)) error {
	watchMemory(memory, func() { os.Exit(exitMemory) })
	br := bufio.NewReaderSize(in, 1<<20)
	bw := bufio.NewWriterSize(out, 1<<20)
	enc := json.NewEncoder(bw)
	line, err := br.ReadBytes('\n')
	if err != nil {
		return fmt.Errorf("supervised child: no header: %w", err)
	}
	var hdr childHeader
	if err := json.Unmarshal(line, &hdr); err != nil {
		return fmt.Errorf("supervised child: bad header: %w", err)
	}
	if hdr.ParentHandlesInterrupt {
		// The parent catches group SIGINT during the read and reaps the child.
		signal.Ignore(os.Interrupt)
	}
	read, done, err := open(hdr)
	if err != nil {
		enc.Encode(childHello{Fatal: err.Error()})
		bw.Flush()
		return err
	}
	defer done()
	enc.Encode(childHello{Ready: true})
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
			if err := enc.Encode(toWire(fr)); err != nil {
				return err
			}
			if err := bw.Flush(); err != nil {
				return err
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

// watchMemory polls the runtime's memory about every memoryPoll and calls exit once the process holds more than
// limit bytes from the operating system (the runtime's Sys less what it has handed back). It is the child's own
// limit: the parent cannot read a child's memory without a platform call, and a child past its limit has little
// time left to be asked.
func watchMemory(limit uint64, exit func()) {
	var m runtime.MemStats
	var poll func()
	poll = func() {
		runtime.ReadMemStats(&m)
		if m.Sys-m.HeapReleased > limit {
			exit()
			return
		}
		time.AfterFunc(memoryPoll, poll) // a timer callback, so no goroutine of this package outlives the run
	}
	time.AfterFunc(memoryPoll, poll)
}

// task is what differs between the commands that read in a supervised child: the arguments that start the child, the
// entry of a file whose child was killed, whether an entry says the child abandoned a parser, and the name a path is
// shown by.
type task[T any] struct {
	childArgs func(root string, memory uint64) []string
	killed    func(path, why string) entry[T]
	abandoned func(entry[T]) bool
	shown     func(root, item string) string
}

// extractTask is extract's task.
func extractTask(cfg readConfig, cache string) task[*lang.Result] {
	return task[*lang.Result]{
		childArgs: func(root string, memory uint64) []string {
			args := []string{"extract", "-supervised-child", "-root", root, "-deadline", cfg.deadline.String(), "-max-memory", strconv.FormatUint(memory, 10)}
			if cfg.pack != "" {
				args = append(args, "-pack", cfg.pack)
			}
			if cache != "" {
				args = append(args, "-cache", cache)
			}
			return args
		},
		killed:    killedResult,
		abandoned: abandoned,
		shown: func(root, p string) string {
			_, shown, _ := resolvePath(root, p)
			return shown
		},
	}
}

// extractSupervised reads every path through a child the parent kills and restarts as the file in hand makes it fail.
func extractSupervised(ctx context.Context, cfg readConfig, rootAbs, cache string, memory uint64, sibs, paths []string) ([]fileResult, bool, error) {
	return superviseAll(ctx, &supervisor[*lang.Result]{deadline: cfg.deadline, root: rootAbs, memory: memory, sibs: sibs, task: extractTask(cfg, cache)}, paths)
}

type supervisedInterruptKey struct{}

// supervisedInterrupt registers SIGINT only on a command's parent read path.
func supervisedInterrupt(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	return context.WithValue(ctx, supervisedInterruptKey{}, true), stop
}

// superviseAll reads every item through sup and stops it at the end. It reports whether an entry has an error.
func superviseAll[T any](ctx context.Context, sup *supervisor[T], items []string) ([]entry[T], bool, error) {
	defer sup.stop()
	files := []entry[T]{}
	unreadable := false
	for _, p := range items {
		fr, err := sup.read(ctx, p)
		if err != nil {
			if canceled := ctx.Err(); canceled != nil {
				files = append(files, entry[T]{Path: sup.task.shown(sup.root, p), Error: canceled.Error()})
				return files, true, nil
			}
			return nil, false, err
		}
		unreadable = unreadable || fr.Error != ""
		files = append(files, fr)
	}
	return files, unreadable, nil
}

// supervisor owns the current child, if there is one.
type supervisor[T any] struct {
	deadline time.Duration
	root     string
	memory   uint64
	sibs     []string
	task     task[T]

	cmd    *exec.Cmd
	stdin  io.WriteCloser
	out    *bufio.Reader
	stderr *headBuffer
}

type childReply struct {
	line []byte
	sent bool
}

// exchange bounds both the request write and the reply read. Local references
// keep the exchange valid until killing the child releases its pipes.
func (s *supervisor[T]) exchange(ctx context.Context, d time.Duration, request []byte) (childReply, readlimit.Outcome, error) {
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
func (s *supervisor[T]) start(ctx context.Context) error {
	cmd, err := childCommand(ctx, s.task.childArgs(s.root, s.memory))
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
	hdr, _ := json.Marshal(childHeader{
		Siblings:               s.sibs,
		ParentHandlesInterrupt: ctx.Value(supervisedInterruptKey{}) != nil,
	})
	reply, out, err := s.exchange(ctx, startupTimeout, append(hdr, '\n'))
	switch {
	case out == readlimit.Canceled || err != nil && ctx.Err() != nil:
		s.kill()
		return ctx.Err()
	case out == readlimit.DeadlineExceeded:
		s.kill()
		return fmt.Errorf("the reader process was not ready in %v", startupTimeout)
	case err != nil:
		return fmt.Errorf("the reader process did not start: %s", s.reap())
	}
	var hello childHello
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

// read asks the child for one path, starting or restarting it as needed. A file whose read ends the child, or passes
// its time, is a result that reads Incomplete; the error is for a run that cannot go on (a cancelled context, a
// child that will not start).
func (s *supervisor[T]) read(ctx context.Context, p string) (entry[T], error) {
	return s.readInput(ctx, p, s.task.shown(s.root, p))
}

func (s *supervisor[T]) readInput(ctx context.Context, input, shown string) (entry[T], error) {
	if err := ctx.Err(); err != nil {
		s.kill()
		return entry[T]{}, fmt.Errorf("%s: %w", shown, err)
	}
	if s.cmd == nil {
		if err := s.start(ctx); err != nil {
			return entry[T]{}, err
		}
	}
	request, _ := json.Marshal(input)
	reply, out, err := s.exchange(ctx, s.deadline+killMargin, append(request, '\n'))
	switch {
	case out == readlimit.Canceled || err != nil && ctx.Err() != nil:
		s.kill()
		return entry[T]{}, fmt.Errorf("%s: %w", shown, ctx.Err())
	case out == readlimit.DeadlineExceeded:
		s.kill()
		return s.task.killed(shown, fmt.Sprintf("the reader process passed the %v read deadline and a %v margin on this file and was killed", s.deadline, killMargin)), nil
	case err != nil && !reply.sent:
		return s.task.killed(shown, "the reader process ended before it took this file ("+s.reap()+")"), nil
	case err != nil:
		return s.task.killed(shown, "the reader process ended while it read this file ("+s.reap()+")"), nil
	}
	var w wireEntry[T]
	if err := json.Unmarshal(reply.line, &w); err != nil {
		s.kill()
		return s.task.killed(shown, "the reader process answered with something other than a result"), nil
	}
	fr := w.fromWire()
	if s.task.abandoned(fr) {
		s.kill() // the child gave up on a parser that is still running: end it rather than let it burn a core
	}
	return fr, nil
}

// abandoned reports whether the child answered by abandoning a parser, which keeps running in it.
func abandoned(fr fileResult) bool {
	if fr.Result == nil {
		return false
	}
	if fr.Result.Skipped == lang.SkipBusy || fr.Result.Skipped == lang.SkipDeadline {
		return true
	}
	for _, n := range fr.Result.Notes {
		if strings.HasPrefix(n, "read-deadline:") {
			return true
		}
	}
	return false
}

// killedResult is the result of a file the child could not finish.
func killedResult(path, why string) fileResult {
	return fileResult{Path: path, Result: &lang.Result{
		Symbols: []lang.Symbol{}, References: []lang.Reference{}, Unresolved: []lang.Unresolved{}, Facts: []lang.Fact{},
		Incomplete: true,
		Notes:      []string{killedNotePrefix + why + ", so none of its facts are returned"},
	}}
}

// kill ends the child and reaps it.
func (s *supervisor[T]) kill() {
	if s.cmd == nil {
		return
	}
	if s.cmd.Process != nil {
		s.cmd.Process.Kill()
	}
	s.reap()
}

// reap waits for the child, which is ending or was killed, and says how it ended. A child that has not exited
// after waitGrace is killed. The next read starts a new one.
func (s *supervisor[T]) reap() string {
	cmd, tail := s.cmd, s.stderr
	s.cmd, s.stdin, s.out, s.stderr = nil, nil, nil, nil
	if cmd == nil {
		return "no reader process"
	}
	err := waitChild(cmd)
	var ee *exec.ExitError
	switch {
	case err == nil:
		return "the reader process exited"
	case errors.As(err, &ee) && ee.ExitCode() == exitMemory:
		return fmt.Sprintf("the reader process passed its memory limit of %d bytes and exited", s.memory)
	}
	why := err.Error()
	if f := tail.fatalLine(); f != "" {
		why += ": " + f
	}
	return why
}

// waitChild waits for cmd to exit and kills it when it does not within waitGrace.
func waitChild(cmd *exec.Cmd) error {
	killed := make(chan struct{})
	timer := time.AfterFunc(waitGrace, func() {
		cmd.Process.Kill()
		close(killed)
	})
	err := cmd.Wait()
	if !timer.Stop() {
		<-killed
	}
	return err
}

// stop ends the child at the end of a run: closing its standard input makes it exit, and a child that does not is killed.
func (s *supervisor[T]) stop() {
	if s.cmd == nil {
		return
	}
	s.stdin.Close()
	s.reap()
}

var activeCommandInputs atomic.Int64

// readCommandInput lets cancellation end a caller's wait without closing its
// input. A blocked Read keeps its slot until the caller releases the stream.
func readCommandInput[T any](ctx context.Context, read func() (T, error)) (T, error) {
	if ctx.Done() == nil {
		return read()
	}
	var zero T
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if activeCommandInputs.Add(1) > int64(max(4, runtime.GOMAXPROCS(0))) {
		activeCommandInputs.Add(-1)
		return zero, errors.New("too many active command input reads")
	}
	result, _, err := readlimit.Run(ctx, nil, 0, func() (T, error) {
		defer activeCommandInputs.Add(-1)
		return read()
	})
	return result, err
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

// wireEntry is one answer on the supervised child's wire: the entry and, for an extract result, the Joins its JSON
// form leaves out (lang.Result.Joins is not part of the document), so a supervised read exports the same row
// positions as an in-process one.
type wireEntry[T any] struct {
	entry[T]
	Joins *lang.Joins `json:"joins,omitempty"`
}

func toWire[T any](fr entry[T]) wireEntry[T] {
	w := wireEntry[T]{entry: fr}
	if r, ok := any(fr.Result).(*lang.Result); ok && r != nil {
		w.Joins = r.Joins
	}
	return w
}

func (w wireEntry[T]) fromWire() entry[T] {
	if r, ok := any(w.Result).(*lang.Result); ok && r != nil {
		r.Joins = w.Joins
	}
	return w.entry
}
