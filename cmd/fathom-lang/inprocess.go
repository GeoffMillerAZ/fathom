package main

// inprocess.go -- supervised reads on a host that cannot start a process (wasip1). The same child protocol runs in
// the calling process: the child's half is the command's own -supervised-child run, on a goroutine, and the two ends
// are joined by pipes. Nothing here can kill a read.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"runtime"
	"strings"
	"sync/atomic"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// inProcessNotice is what a run that has no process boundary says on standard error, once.
const inProcessNotice = "fathom-lang: no process boundary on this host: supervised reads run in this process, memory is capped only by the host's instance, and a stuck read ends only when the host ends it"

// inProcessKey marks the context of a child that runs in this process.
type inProcessKey struct{}

// watched is the memory the child's watchdog is given. In this process it has no limit, since it would end the whole
// run. The command still reads its own -max-memory, so what it reports does not change.
func watched(ctx context.Context, memory uint64) uint64 {
	if ctx.Value(inProcessKey{}) != nil {
		return math.MaxUint64
	}
	return memory
}

var (
	// hostOS is the platform that chooses the read path. A test replaces it.
	hostOS = runtime.GOOS
	// noticeTo is where inProcessNotice goes.
	noticeTo io.Writer = os.Stderr
	noticed  atomic.Bool
)

// processless reports whether goos cannot start a process. No flag sets it.
func processless(goos string) bool { return goos == "wasip1" }

// inProcessChild is the parent's ends of a child that runs on a goroutine.
type inProcessChild struct {
	in     *io.PipeWriter
	out    *bufio.Reader
	close  func()
	done   chan struct{}
	errors bytes.Buffer // read only after done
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
	line, err := s.local.exchange(ctx, request)
	if err != nil {
		child := s.local
		s.endInProcess(true)
		if canceled := ctx.Err(); canceled != nil {
			return none, fmt.Errorf("%s: %w", shown, canceled)
		}
		<-child.done
		return none, fmt.Errorf("%s: the reader ended: %s", shown, child.why(err))
	}
	// The wire form carries two things that the entry's own JSON leaves out (pkg/lang/supervise).
	var w struct {
		entry[json.RawMessage]
		Joins         *lang.Joins `json:"joins"`
		SyntaxChecked bool        `json:"syntax_checked"`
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
		s.endInProcess(true)
	}
	return fr, nil
}

// startInProcess runs the command's child half on a goroutine and waits for it to say it is ready.
func (s *supervisor[T]) startInProcess(ctx context.Context) (*inProcessChild, error) {
	if !noticed.Swap(true) {
		fmt.Fprintln(noticeTo, inProcessNotice)
	}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	c := &inProcessChild{in: inW, out: bufio.NewReaderSize(outR, 1<<20), done: make(chan struct{})}
	c.close = func() {
		inW.Close()
		outR.Close()
	}
	args := s.task.childArgs(s.root, s.memory)
	childCtx := context.WithValue(ctx, inProcessKey{}, true)
	//fathom:tenancy-allow bare-go one reader for one CLI command, and closing the pipes ends it
	go func() {
		defer close(c.done)
		defer outW.Close()
		defer inR.Close()
		run(childCtx, args, inR, outW, &c.errors)
	}()
	header, _ := json.Marshal(childHeader{Siblings: s.sibs})
	line, err := c.exchange(ctx, header)
	var hello childHello
	if err == nil {
		err = json.Unmarshal(line, &hello)
	}
	switch {
	case ctx.Err() != nil:
		c.close()
		return nil, ctx.Err()
	case err != nil:
		c.close()
		<-c.done
		return nil, fmt.Errorf("the reader did not start: %s", c.why(err))
	case !hello.Ready:
		c.close()
		return nil, errors.New(hello.Fatal)
	}
	return c, nil
}

// exchange writes one line and reads one line. A cancelled context closes both pipes, which ends the wait here and
// not the read itself.
func (c *inProcessChild) exchange(ctx context.Context, request []byte) ([]byte, error) {
	stop := context.AfterFunc(ctx, c.close)
	defer stop()
	if _, err := c.in.Write(append(request, '\n')); err != nil {
		return nil, err
	}
	return c.out.ReadBytes('\n')
}

// why is what the child said when it ended, or else err. The caller waits for done first.
func (c *inProcessChild) why(err error) string {
	if said := strings.TrimSpace(c.errors.String()); said != "" {
		return said
	}
	return err.Error()
}

// endInProcess closes the child. abandoned does not wait for it, since closing its reader may wait on a parser
// that never returns.
func (s *supervisor[T]) endInProcess(abandoned bool) {
	if s.local == nil {
		return
	}
	s.local.close()
	if !abandoned {
		<-s.local.done
	}
	s.local = nil
}
