// Package supervise is provisional: it reads files with pkg/lang in a child process the caller's process kills.
//
// pkg/lang returns by a deadline, but Go cannot interrupt a goroutine, and a fatal stack overflow or a parser
// that allocates without bound ends or starves the process that runs it. A Supervised reader puts that process
// boundary around a read. The plain lang.Reader starts no process. Import this package to choose the boundary.
//
// The child is one of two entry points. The first is this same program, started again, when its main calls Hook
// before anything else:
//
//	func main() {
//		supervise.Hook()
//		// ...
//	}
//
// The second is a fathom-lang binary pinned by digest (Options.Binary and Options.Digest). With neither,
// NewSupervised returns ErrNoSupervisor and nothing is read. No read ever falls back to this process.
package supervise

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The Stop values of a lang.Result whose child was killed. Its Incomplete is true and it holds no facts.
const (
	StopMemory   = "process-memory-limit" // the child passed Options.MaxMemory and exited
	StopDeadline = "process-deadline"     // the child passed the read deadline and the margin and was killed
	StopDied     = "process-died"         // the child ended or broke the protocol during the read, by any other cause
)

var (
	// ErrNoSupervisor means there is no entry point: Hook was not called and no pinned binary was given.
	ErrNoSupervisor = errors.New("supervise: no supervisor: call supervise.Hook in main or give a binary and its digest")
	// ErrDigest means Options.Binary does not have the digest Options.Digest.
	ErrDigest = errors.New("supervise: the binary does not match its pinned digest")
)

// Options choose the entry point and the limits. The zero value of a limit is its default.
type Options struct {
	// Binary is a fathom-lang binary and Digest is its "sha256:<hex>" content digest. Both or neither.
	Binary, Digest string
	// Command builds the command of a child that serves its caller's own protocol with Serve and is read with
	// Ask. It replaces Hook and Binary. Extract does not use it.
	Command func(ctx context.Context) (*exec.Cmd, error)
	// Siblings is sent in the Header to the child. A file sent with none of its own is read with these.
	Siblings []string
	// Deadline is the time one read may take. With no Command it may only be lowered from lang.DefaultReadDeadline.
	Deadline time.Duration
	// MaxMemory is the memory in bytes the child may hold, 4 GiB by default.
	MaxMemory uint64
	// KillMargin is how long past Deadline the parent waits before it kills the child, 10s by default.
	KillMargin time.Duration
	// StartupTimeout is how long the parent waits for a child to be ready, 2m by default.
	StartupTimeout time.Duration
	// WaitGrace is how long an ending child has to exit before it is killed, 5s by default.
	WaitGrace time.Duration
}

// Supervised owns the current child, if there is one. It reads one input at a time and is safe for
// concurrent use.
type Supervised struct {
	opts    Options
	library bool   // the child serves this package's own protocol
	pinned  string // the private directory of the pinned binary's copy
	pid     atomic.Int64

	slot   chan struct{} // holds one token while a call owns the child and the fields below
	closed bool
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	out    *bufio.Reader
	stderr *headBuffer
}

// NewSupervised returns a reader over a child process. It starts no process: the first read does. The caller
// must Close it.
func NewSupervised(o Options) (*Supervised, error) {
	if o.MaxMemory == 0 {
		o.MaxMemory = 4 << 30
	}
	if o.KillMargin <= 0 {
		o.KillMargin = 10 * time.Second
	}
	if o.StartupTimeout <= 0 {
		o.StartupTimeout = 2 * time.Minute
	}
	if o.WaitGrace <= 0 {
		o.WaitGrace = 5 * time.Second
	}
	if o.Command != nil {
		return &Supervised{opts: o, slot: make(chan struct{}, 1)}, nil
	}
	if o.Deadline == 0 {
		o.Deadline = lang.DefaultReadDeadline
	}
	if o.Deadline < 0 || o.Deadline > lang.DefaultReadDeadline {
		return nil, fmt.Errorf("supervise: deadline %v must be above 0 and at most %v", o.Deadline, lang.DefaultReadDeadline)
	}
	s := &Supervised{library: true, slot: make(chan struct{}, 1)}
	var exe string
	switch {
	case o.Binary != "" && o.Digest != "":
		dir, path, err := pin(o.Binary, o.Digest)
		if err != nil {
			return nil, err
		}
		s.pinned, exe = dir, path
	case o.Binary != "" || o.Digest != "" || !hooked:
		return nil, ErrNoSupervisor
	default:
		path, err := os.Executable()
		if err != nil {
			return nil, fmt.Errorf("supervise: %w", err)
		}
		exe = path
	}
	args := []string{hookArg, strconv.FormatUint(o.MaxMemory, 10), o.Deadline.String()}
	o.Command = func(ctx context.Context) (*exec.Cmd, error) {
		// The child outlives the call that started it. Each exchange watches its own context.
		return exec.CommandContext(context.WithoutCancel(ctx), exe, args...), nil
	}
	s.opts = o
	return s, nil
}

// pin copies binary into a private directory and returns the copy once its digest matches, so what runs is what
// was hashed.
func pin(binary, digest string) (dir, path string, err error) {
	src, err := os.Open(binary)
	if err != nil {
		return "", "", fmt.Errorf("supervise: %w", err)
	}
	defer src.Close()
	if dir, err = os.MkdirTemp("", "fathom-supervise-"); err != nil {
		return "", "", fmt.Errorf("supervise: %w", err)
	}
	path = filepath.Join(dir, "reader"+filepath.Ext(binary))
	sum := sha256.New()
	dst, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o700)
	if err == nil {
		_, err = io.Copy(io.MultiWriter(dst, sum), src)
		err = errors.Join(err, dst.Close())
	}
	if err == nil && !strings.EqualFold(digest, fmt.Sprintf("sha256:%x", sum.Sum(nil))) {
		err = ErrDigest
	}
	if err != nil {
		os.RemoveAll(dir)
		return "", "", fmt.Errorf("supervise: pinned binary: %w", err)
	}
	return dir, path, nil
}

// Extract reads one file in the child and returns what lang.Reader.Extract returns for it. A read that ends the
// child, or passes its time, returns an Incomplete result with a Stop and one note, and no error.
func (s *Supervised) Extract(ctx context.Context, f lang.File) (lang.Result, error) {
	if !s.library {
		return lang.Result{}, ErrNoSupervisor
	}
	if ctx == nil {
		ctx = context.Background()
	}
	input, err := json.Marshal(f)
	if err != nil {
		return lang.Result{}, fmt.Errorf("supervise: %w", err)
	}
	path := filepath.ToSlash(f.Path)
	got, err := Ask(ctx, s, string(input), path, Task[*lang.Result]{
		Killed:    killedEntry,
		Abandoned: abandoned,
	})
	switch {
	case err != nil:
		return lang.Result{}, err
	case got.Error != "":
		return lang.Result{}, errors.New(got.Error)
	case got.Result == nil:
		return lang.Result{}, errors.New("supervise: the reader process returned no result")
	}
	return *got.Result, nil
}

// killedEntry is the entry of a file the child could not finish.
func killedEntry(shown, stop, why string) Entry[*lang.Result] {
	return Entry[*lang.Result]{Path: shown, Result: &lang.Result{
		Symbols: []lang.Symbol{}, References: []lang.Reference{}, Unresolved: []lang.Unresolved{}, Facts: []lang.Fact{},
		Incomplete: true,
		Stop:       stop,
		Notes:      []string{killedNotePrefix + why + ", so none of its facts are returned"},
	}}
}

// abandoned reports whether the child answered by abandoning a parser, which keeps running in it.
func abandoned(e Entry[*lang.Result]) bool {
	if e.Result == nil {
		return false
	}
	if e.Result.Skipped == lang.SkipBusy || e.Result.Skipped == lang.SkipDeadline {
		return true
	}
	for _, n := range e.Result.Notes {
		if strings.HasPrefix(n, "read-deadline:") {
			return true
		}
	}
	return false
}

func (s *Supervised) lock()   { s.slot <- struct{}{} }
func (s *Supervised) unlock() { <-s.slot }

// Pid is the process id of the current child, and 0 when there is none.
func (s *Supervised) Pid() int { return int(s.pid.Load()) }

// Kill kills the current child and reaps it. The next read starts a new one.
func (s *Supervised) Kill() {
	s.lock()
	defer s.unlock()
	s.kill()
}

// End closes the current child's standard input, which makes it exit, and reaps it. The next read starts a new one.
func (s *Supervised) End() {
	s.lock()
	defer s.unlock()
	s.end()
}

func (s *Supervised) end() {
	if s.cmd == nil {
		return
	}
	s.stdin.Close()
	s.reap()
}

// Close ends the child and removes the pinned copy. Later reads return lang.ErrClosed.
func (s *Supervised) Close() error {
	s.lock()
	defer s.unlock()
	s.end()
	s.closed = true
	if s.pinned == "" {
		return nil
	}
	return os.RemoveAll(s.pinned)
}

// hookArg is the first argument of a process started to be the child of this package's own protocol.
const hookArg = "-fathom-lang-supervised-read"

var (
	// hooked records that main called Hook, so this program may be started again as a child.
	hooked bool
	// beforeRead is a test seam, nil outside tests: it runs in the child with the path about to be read.
	beforeRead func(path string)
)

// Hook is the one line an embedder puts first in main. In a process started as a supervised child it serves
// reads and exits. In any other process it records the entry point and returns.
func Hook() {
	if len(os.Args) != 4 || os.Args[1] != hookArg {
		hooked = true
		return
	}
	memory, merr := strconv.ParseUint(os.Args[2], 10, 64)
	deadline, derr := time.ParseDuration(os.Args[3])
	err := errors.Join(merr, derr)
	if err == nil {
		err = serveLibrary(context.Background(), memory, deadline)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "supervised child:", err)
		os.Exit(1)
	}
	os.Exit(0)
}

func serveLibrary(ctx context.Context, memory uint64, deadline time.Duration) error {
	return Serve(ctx, memory, os.Stdin, os.Stdout, func(hdr Header) (func(context.Context, string) (Entry[*lang.Result], error), func(), error) {
		r, err := lang.New(lang.WithLimits(lang.Limits{ReadDeadline: deadline}))
		if err != nil {
			return nil, nil, err
		}
		read := func(ctx context.Context, input string) (Entry[*lang.Result], error) {
			var f lang.File
			if err := json.Unmarshal([]byte(input), &f); err != nil {
				return Entry[*lang.Result]{}, errors.New("invalid read request")
			}
			if f.Siblings == nil {
				f.Siblings = hdr.Siblings // a batch sends the list once
			}
			if beforeRead != nil {
				beforeRead(f.Path)
			}
			got, err := r.Extract(ctx, f)
			if err != nil {
				return Entry[*lang.Result]{Path: f.Path, Error: err.Error()}, nil
			}
			return Entry[*lang.Result]{Path: f.Path, Result: &got}, nil
		}
		return read, func() { r.Close() }, nil
	})
}
