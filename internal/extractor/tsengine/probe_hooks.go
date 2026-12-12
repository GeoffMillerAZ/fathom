//go:build fathom_engineprobe

package tsengine

import (
	"sync"
	"sync/atomic"
)

// The engine probe is a test build (LX-53b N-B1a, N-B6): built with the tag
// fathom_engineprobe, the engine reports every query run and every guest call
// made on a parser whose lease was discarded. The product build carries the
// no-op twins in probe_off.go.

var (
	queryRunHook atomic.Pointer[func(src string) error]
	queryRunDone atomic.Pointer[func(src string, err error)]
	discardedUse atomic.Pointer[func(call string)]
	rootFlagHook atomic.Pointer[func(flagged bool, err error) bool]
	discarded    sync.Map // *Parser -> struct{}: parsers whose lease was discarded
)

func swapHook[T any](p *atomic.Pointer[T], f *T) (restore func()) {
	old := p.Swap(f)
	return func() { p.Store(old) }
}

// SetQueryRunHook installs f, called at the start of every Query.Run with the
// query's source text. A non-nil error from f ends that run with the error,
// as a failed run would (a fault a test injects). Nil removes the hook.
func SetQueryRunHook(f func(src string) error) (restore func()) {
	if f == nil {
		return swapHook(&queryRunHook, nil)
	}
	return swapHook(&queryRunHook, &f)
}

// SetQueryRunDone installs f, called when a Query.Run returns, with the query's
// source text and the run's error. Nil removes the hook.
func SetQueryRunDone(f func(src string, err error)) (restore func()) {
	if f == nil {
		return swapHook(&queryRunDone, nil)
	}
	return swapHook(&queryRunDone, &f)
}

// SetDiscardedUse installs f, called with the export's name for every guest
// call made on a Parser after its lease was discarded. Nil removes the hook.
func SetDiscardedUse(f func(call string)) (restore func()) {
	if f == nil {
		return swapHook(&discardedUse, nil)
	}
	return swapHook(&discardedUse, &f)
}

// SetRootErrorFlagHook installs f, called with every RootErrorFlag result
// (LX-3c N3c-D2.3). f returns the flag the caller sees: it may force a clear
// flag to read set, and a set flag stays set whatever f returns. Nil removes
// the hook.
func SetRootErrorFlagHook(f func(flagged bool, err error) bool) (restore func()) {
	if f == nil {
		return swapHook(&rootFlagHook, nil)
	}
	return swapHook(&rootFlagHook, &f)
}

func probeRootErrorFlag(flagged bool, err error) bool {
	if f := rootFlagHook.Load(); f != nil {
		return (*f)(flagged, err) || flagged
	}
	return flagged
}

func probeQueryRun(q *Query) error {
	if f := queryRunHook.Load(); f != nil {
		return (*f)(q.src)
	}
	return nil
}

func probeQueryDone(q *Query, err *error) {
	if f := queryRunDone.Load(); f != nil {
		(*f)(q.src, *err)
	}
}

func probeDiscard(p *Parser) { discarded.Store(p, struct{}{}) }

func probeCall(p *Parser, name string) {
	if f := discardedUse.Load(); f != nil {
		if _, ok := discarded.Load(p); ok {
			(*f)(name)
		}
	}
}
