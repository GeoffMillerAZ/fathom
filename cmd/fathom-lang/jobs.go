package main

// jobs.go -- the supervised children that parse one tree read (-jobs). Each child has its own supervisor, so it keeps
// its own memory limit, restart rule and deadline, and a child that stops loses only the file it had in hand.

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"runtime"
	"strconv"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const (
	defaultTreeJobs = 4
	// maxTreeJobs bounds -jobs. serve runs one request at a time, so it also bounds the children of a session.
	maxTreeJobs = 16
)

type treeJobsKey struct{}

// treeJobsFlag adds -jobs. The function returned puts its value in the context.
func treeJobsFlag(flags *flag.FlagSet) func(context.Context) context.Context {
	jobs := 0
	flags.Func("jobs", "how many child processes parse the tree, 1 to 16 (default the smaller of 4 and the cores)", func(v string) error {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxTreeJobs {
			return errors.New("-jobs must be a number from 1 to 16")
		}
		jobs = n
		return nil
	})
	return func(ctx context.Context) context.Context {
		if jobs == 0 {
			return ctx
		}
		return context.WithValue(ctx, treeJobsKey{}, jobs)
	}
}

func treeJobs(ctx context.Context) int {
	// A host with no processes reads in this one, one file at a time.
	if processless(hostOS) {
		return 1
	}
	if n, ok := ctx.Value(treeJobsKey{}).(int); ok {
		return n
	}
	return min(defaultTreeJobs, runtime.GOMAXPROCS(0))
}

// treeChildren is the children of one tree read. read may be called from several goroutines.
type treeChildren struct {
	// ctx ends the reads in hand and the children, when the caller's context ends or close is called.
	ctx    context.Context
	cancel context.CancelFunc
	all    []*supervisor[*linkChildResult]
	idle   chan *supervisor[*linkChildResult]
}

// parallelTreeRead makes jobs supervisors, each of which starts its child at its first file. The caller must close it.
func parallelTreeRead(ctx context.Context, jobs int, memory uint64) *treeChildren {
	c := &treeChildren{idle: make(chan *supervisor[*linkChildResult], jobs)}
	c.ctx, c.cancel = context.WithCancel(ctx)
	for range jobs {
		sup := newTreeSupervisor(ctx, memory, nil)
		c.all = append(c.all, &sup)
		c.idle <- &sup
	}
	return c
}

// read sends one request to an idle child. A child that starts for it is told the siblings.
func (c *treeChildren) read(siblings []string, request, name string) (entry[*linkChildResult], error) {
	select {
	case sup := <-c.idle:
		defer func() { c.idle <- sup }()
		if err := c.ctx.Err(); err != nil {
			return entry[*linkChildResult]{}, err
		}
		if sup.child == nil && sup.local == nil {
			sup.sibs = siblings
		}
		return sup.readInput(c.ctx, request, name)
	case <-c.ctx.Done():
		return entry[*linkChildResult]{}, c.ctx.Err()
	}
}

// extract is a view.TreeOptions.Read that parses in a child.
func (c *treeChildren) extract(_ context.Context, file lang.File) (*lang.Result, error) {
	request, err := json.Marshal(linkSource{Path: file.Path, Src: file.Src})
	if err != nil {
		return nil, err
	}
	got, err := c.read(file.Siblings, string(request), file.Path)
	switch {
	case err != nil:
		return nil, err
	case got.Error != "":
		return nil, errors.New(got.Error)
	}
	return got.Result.result(), nil
}

// close ends every child and reaps it. It first takes each supervisor back, so none is in use.
func (c *treeChildren) close() {
	c.cancel()
	for range c.all {
		<-c.idle
	}
	for _, sup := range c.all {
		sup.kill()
	}
}
