package main

// supervise.go -- the process boundary for fathom-lang supervised reads (ADR-092, the read guarantee).
// The supervisor is pkg/lang/supervise. Each command gives it a task: the child's arguments, the entry of a killed
// item and the name an item is shown by. The hidden flag stays the CLI's entry point.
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
	"context"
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
	"sync/atomic"
	"time"

	"github.com/geoffmilleraz/fathom/internal/readlimit"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/gittree"
	"github.com/geoffmilleraz/fathom/pkg/lang/supervise"
)

const (
	// defaultMaxMemory is the memory the child may hold.
	defaultMaxMemory = "4GiB"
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

// The child protocol is the library's (pkg/lang/supervise).
type (
	childHeader = supervise.Header
	childHello  = supervise.Hello
)

// runChild is extract's child half: build the Reader, say so, and answer one path per line until standard input ends.
func runChild(ctx context.Context, cfg readConfig, root string, memory uint64, sent bool, in io.Reader, out io.Writer) error {
	return serveChild(ctx, memory, in, out, func(hdr childHeader) (func(context.Context, string) (fileResult, error), func(), error) {
		rootAbs, err := filepath.Abs(root)
		if err != nil {
			return nil, nil, err
		}
		r, err := lang.New(cfg.options()...)
		if err != nil {
			return nil, nil, err
		}
		reader, err := cfg.reader(r)
		if err != nil {
			r.Close()
			return nil, nil, err
		}
		if cfg.git != "" {
			tree, err := gittree.OpenGitTree(cfg.git, cfg.rev, gittree.Limits{})
			if err != nil {
				r.Close()
				return nil, nil, err
			}
			read := func(ctx context.Context, p string) (fileResult, error) {
				return readGitOne(ctx, reader, tree, hdr.Siblings, p)
			}
			return read, func() { r.Close() }, nil
		}
		read := func(ctx context.Context, p string) (fileResult, error) {
			if !sent {
				return readOne(ctx, reader, rootAbs, hdr.Siblings, p)
			}
			s, err := parseSent(p)
			if err != nil {
				return fileResult{}, err
			}
			return readSent(ctx, reader, rootAbs, hdr.Siblings, s)
		}
		return read, func() { r.Close() }, nil
	})
}

// serveChild is the child's half for every command (supervise.Serve).
func serveChild[T any](ctx context.Context, memory uint64, in io.Reader, out io.Writer,
	open func(hdr childHeader) (read func(context.Context, string) (entry[T], error), done func(), err error)) error {
	// In this process there is no memory watchdog, since it would end the whole run.
	if c, ok := ctx.Value(inProcessKey{}).(*inProcessChild); ok {
		bindChild(ctx, c, open)
		return nil
	}
	return supervise.Serve(ctx, memory, in, out, open)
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
			if cfg.git != "" {
				args = append(args, "-git", cfg.git, "-rev", cfg.rev)
			}
			if cache != "" {
				args = append(args, "-cache", cache)
			}
			if cfg.results != "" {
				args = append(args, "-result-cache", cfg.results)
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

// supervisedInterrupt registers SIGINT only on a command's parent read path.
func supervisedInterrupt(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	return supervise.OwnsInterrupt(ctx), stop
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

// supervisor is one command's task over the library's supervised reader, which it makes on the first read.
type supervisor[T any] struct {
	deadline time.Duration
	root     string
	memory   uint64
	sibs     []string
	task     task[T]

	child *supervise.Supervised
	local *inProcessChild // the child of a host that cannot start a process
}

// read asks the child for one path. A file whose read ends the child, or passes its time, is a result that reads
// Incomplete; the error is for a run that cannot go on (a cancelled context, a child that will not start).
func (s *supervisor[T]) read(ctx context.Context, p string) (entry[T], error) {
	return s.readInput(ctx, p, s.task.shown(s.root, p))
}

func (s *supervisor[T]) readInput(ctx context.Context, input, shown string) (entry[T], error) {
	if processless(hostOS) {
		return s.readInProcess(ctx, input, shown)
	}
	if s.child == nil {
		readCtx := ctx
		child, err := supervise.NewSupervised(supervise.Options{
			Command: func(ctx context.Context) (*exec.Cmd, error) {
				cmd, err := childCommand(ctx, childModuleArgs(readCtx, s.task.childArgs(s.root, s.memory)))
				if err == nil && readCtx.Value(moduleBudgetKey{}) != nil {
					cmd.Env = append(cmd.Environ(), moduleBudgetParent+"="+strconv.Itoa(os.Getpid()))
				}
				return cmd, err
			},
			Siblings: s.sibs, Deadline: s.deadline, MaxMemory: s.memory,
			KillMargin: killMargin, StartupTimeout: startupTimeout, WaitGrace: waitGrace,
		})
		if err != nil {
			return entry[T]{}, err
		}
		s.child = child
	}
	return supervise.Ask(ctx, s.child, input, shown, supervise.Task[T]{
		Killed:    func(shown, _, why string) entry[T] { return s.task.killed(shown, why) },
		Abandoned: s.task.abandoned,
	})
}

// kill ends the child and reaps it.
func (s *supervisor[T]) kill() {
	s.endInProcess()
	if s.child != nil {
		s.child.Kill()
	}
}

// stop ends the child at the end of a run.
func (s *supervisor[T]) stop() {
	s.endInProcess()
	if s.child != nil {
		s.child.End()
	}
}

// pid is the current child's process id, and 0 when there is none.
func (s *supervisor[T]) pid() int {
	if s.child == nil {
		return 0
	}
	return s.child.Pid()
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
