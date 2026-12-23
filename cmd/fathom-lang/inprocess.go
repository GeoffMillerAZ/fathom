package main

// inprocess.go -- supervised reads on a host that cannot start a process (wasip1). The same child protocol runs in
// the calling process: the command's own -supervised-child run hands back the child's half as a start step and a
// handle step, which are called directly. Nothing here can kill a read.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"sync/atomic"

	"github.com/geoffmilleraz/fathom/internal/readlimit"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// inProcessNotice is what a run that has no process boundary says on standard error, once.
const inProcessNotice = "fathom-lang: no process boundary on this host: supervised reads run in this process, memory is capped only by the host's instance, and a stuck read ends only when the host ends it"

var (
	// hostOS is the platform that chooses the read path. A test replaces it.
	hostOS = runtime.GOOS
	// noticeTo is where inProcessNotice goes.
	noticeTo io.Writer = os.Stderr
	noticed  atomic.Bool
)

// processless reports whether goos cannot start a process. No flag sets it.
func processless(goos string) bool { return goos == "wasip1" }

// inProcessKey holds, in the context of a child that runs in this process, the inProcessChild that serveChild fills.
type inProcessKey struct{}

// inProcessChild is the child's half, as the steps the parent calls.
type inProcessChild struct {
	start  func(childHeader) childHello
	handle func(request []byte) ([]byte, error)
	done   func() // closes what start opened
}

// inProcessWire is an answer as the parent reads it. It carries two things that the entry's own JSON leaves out
// (pkg/lang/supervise).
type inProcessWire[T any] struct {
	entry[T]
	Joins         *lang.Joins `json:"joins,omitempty"`
	SyntaxChecked bool        `json:"syntax_checked,omitempty"`
}

// bindChild makes c's two steps from what serveChild was given.
func bindChild[T any](ctx context.Context, c *inProcessChild,
	open func(hdr childHeader) (func(context.Context, string) (entry[T], error), func(), error)) {
	var read func(context.Context, string) (entry[T], error)
	c.start = func(hdr childHeader) childHello {
		r, done, err := open(hdr)
		if err != nil {
			return childHello{Fatal: err.Error()}
		}
		read, c.done = r, done
		return childHello{Ready: true}
	}
	c.handle = func(request []byte) ([]byte, error) {
		var p string
		if err := json.Unmarshal(request, &p); err != nil {
			return nil, fmt.Errorf("supervised child: bad path line: %w", err)
		}
		fr, err := read(ctx, p)
		if err != nil {
			return nil, err
		}
		w := inProcessWire[T]{entry: fr}
		if r, ok := any(fr.Result).(*lang.Result); ok && r != nil {
			w.Joins = r.Joins
			w.SyntaxChecked = r.SyntaxErrors != nil && len(r.SyntaxErrors) == 0
		}
		return json.Marshal(w)
	}
}

// step runs one step of c until it returns or ctx ends, which leaves the step running. A step left behind closes c
// itself once it returns.
func step[T any](ctx context.Context, c *inProcessChild, fn func() (T, error)) (T, readlimit.Outcome, error) {
	return readlimit.Run(ctx, nil, 0, func() (T, error) {
		v, err := fn()
		if ctx.Err() != nil && c.done != nil {
			c.done()
		}
		return v, err
	})
}

// readInProcess is readInput without a process. An entry that abandoned a parser ends the child, as it does a
// process, so the next read has a new one. The abandoned parser keeps running in this process.
func (s *supervisor[T]) readInProcess(ctx context.Context, input, shown string) (entry[T], error) {
	var none entry[T]
	if err := ctx.Err(); err != nil {
		return none, fmt.Errorf("%s: %w", shown, err)
	}
	if s.local == nil {
		child, err := s.startInProcess(ctx)
		if err != nil {
			return none, err
		}
		s.local = child
	}
	request, _ := json.Marshal(input)
	child := s.local
	line, out, err := step(ctx, child, func() ([]byte, error) { return child.handle(request) })
	if out == readlimit.Canceled {
		s.local = nil // the step closes it
		return none, fmt.Errorf("%s: %w", shown, err)
	}
	if err != nil {
		s.endInProcess()
		if canceled := ctx.Err(); canceled != nil {
			return none, fmt.Errorf("%s: %w", shown, canceled)
		}
		return none, fmt.Errorf("%s: the reader ended: fathom-lang: %s", shown, err)
	}
	var w inProcessWire[json.RawMessage]
	if err := json.Unmarshal(line, &w); err != nil {
		return none, fmt.Errorf("%s: %w", shown, err)
	}
	fr := none
	if err := json.Unmarshal(line, &w); err != nil {
		return none, fmt.Errorf("%s: %w", shown, err)
	}
	fr.Path, fr.Error = w.Path, w.Error
	if len(w.Result) > 0 {
		if err := json.Unmarshal(w.Result, &fr.Result); err != nil {
			return none, fmt.Errorf("%s: %w", shown, err)
		}
	}
	if r, ok := any(fr.Result).(*lang.Result); ok && r != nil {
		r.Joins = w.Joins
		if w.SyntaxChecked {
			r.SyntaxErrors = []lang.SyntaxError{}
		}
	}
	if s.task.abandoned(fr) {
		s.endInProcess()
	}
	return fr, nil
}

// startInProcess takes the child's half from the command's own run and starts it.
func (s *supervisor[T]) startInProcess(ctx context.Context) (*inProcessChild, error) {
	if !noticed.Swap(true) {
		fmt.Fprintln(noticeTo, inProcessNotice)
	}
	c := &inProcessChild{}
	var said bytes.Buffer
	run(context.WithValue(ctx, inProcessKey{}, c), s.task.childArgs(s.root, s.memory), strings.NewReader(""), io.Discard, &said)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.start == nil {
		return nil, fmt.Errorf("the reader did not start: %s", strings.TrimSpace(said.String()))
	}
	hello, _, err := step(ctx, c, func() (childHello, error) { return c.start(childHeader{Siblings: s.sibs}), nil })
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case err != nil:
		return nil, fmt.Errorf("the reader did not start: %w", err)
	case !hello.Ready:
		return nil, errors.New(hello.Fatal)
	}
	return c, nil
}

// endInProcess closes the child. It waits no longer than waitGrace, since closing its reader may wait on a parser
// that never returns.
func (s *supervisor[T]) endInProcess() {
	if s.local == nil {
		return
	}
	done := s.local.done
	s.local = nil
	readlimit.Run(context.Background(), nil, waitGrace, func() (struct{}, error) {
		done()
		return struct{}{}, nil
	})
}
