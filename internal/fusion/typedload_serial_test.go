package fusion

// HK-18: the typed loader type-checks one package at a time within a load.
// go/types races when two checkers read one finished dependency's lazily
// expanded generic instance (golang/go#81122): (*Checker).isComplete reads
// a Named's right-hand side while (*Named).unpack writes it.

import (
	"context"
	"errors"
	"go/token"
	"go/types"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/tools/go/packages"
)

// typedLoadSerialFixture has three leaf packages a root imports, so the
// loader can release all three checks at once.
var typedLoadSerialFixture = map[string]string{
	"go.mod":  "module example.com/serial\n\ngo 1.23\n",
	"root.go": "package root\nimport (\"example.com/serial/a\"; \"example.com/serial/b\"; \"example.com/serial/c\")\nfunc Root() int { return a.A() + b.B() + c.C() }\n",
	"a/a.go":  "package a\nfunc A() int { return 1 }\n",
	"b/b.go":  "package b\nfunc B() int { return 2 }\n",
	"c/c.go":  "package c\nfunc C() int { return 3 }\n",
}

// setTypedLoadTestProcs gives the loader enough CPU tokens to start
// several checks together.
func setTypedLoadTestProcs(t *testing.T) {
	t.Helper()
	if prev := runtime.GOMAXPROCS(0); prev < 4 {
		runtime.GOMAXPROCS(4)
		t.Cleanup(func() { runtime.GOMAXPROCS(prev) })
	}
}

func setTypedLoadCheckHook(t *testing.T, hook func(string) func()) {
	t.Helper()
	old := onTypedLoadCheck
	onTypedLoadCheck = hook
	t.Cleanup(func() { onTypedLoadCheck = old })
}

func TestTypedLoadChecksOnePackageAtATime(t *testing.T) {
	setTypedLoadTestProcs(t)
	dir := t.TempDir()
	writeTypedLoadFixture(t, dir, typedLoadSerialFixture)
	var inFlight, maxInFlight, checks atomic.Int32
	setTypedLoadCheckHook(t, func(string) func() {
		checks.Add(1)
		n := inFlight.Add(1)
		for m := maxInFlight.Load(); n > m && !maxInFlight.CompareAndSwap(m, n); m = maxInFlight.Load() {
		}
		// Hold the check open until a second one starts or the wait ends:
		// a loader that checks concurrently always overlaps here.
		deadline := time.Now().Add(150 * time.Millisecond)
		for inFlight.Load() < 2 && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		return func() { inFlight.Add(-1) }
	})
	gov := governTypedPass(context.Background())
	defer gov.close()
	roots, _, err := loadTypedModule(gov, dir, goModule{}, TypedEdgeEnv())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range roots {
		if p.IllTyped {
			t.Fatalf("%s: %v", p.ID, typedPackageLoadErrors(p))
		}
	}
	if got := checks.Load(); got != 4 {
		t.Fatalf("type checks = %d, want 4 (a, b, c, root)", got)
	}
	if got := maxInFlight.Load(); got != 1 {
		t.Fatalf("at most %d type checks ran at once, want 1 (golang/go#81122)", got)
	}
}

func TestTypedLoadQueuedCheckHonorsCancel(t *testing.T) {
	setTypedLoadTestProcs(t)
	dir := t.TempDir()
	writeTypedLoadFixture(t, dir, typedLoadSerialFixture)
	gov := governTypedPass(context.Background())
	defer gov.close()
	stop := errors.New("stopped while checks were queued")
	var checks atomic.Int32
	var once sync.Once
	setTypedLoadCheckHook(t, func(string) func() {
		checks.Add(1)
		once.Do(func() {
			// The other leaves are released with this one and queue behind
			// it; cancel while they wait.
			time.Sleep(50 * time.Millisecond)
			gov.cancel(stop)
			time.Sleep(50 * time.Millisecond)
		})
		return nil
	})
	done := make(chan error, 1)
	go func() {
		_, _, err := loadTypedModule(gov, dir, goModule{}, TypedEdgeEnv())
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, stop) {
			t.Fatalf("err = %v, want the cancellation cause", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("load did not return after cancellation")
	}
	if got := checks.Load(); got != 1 {
		t.Fatalf("type checks started = %d, want 1", got)
	}
}

// A check queued for the slot returns on cancellation while another check
// still holds the slot, instead of waiting for the holder to release it.
func TestTypedLoadQueuedCheckReturnsBeforeSlotRelease(t *testing.T) {
	gov := governTypedPass(context.Background())
	defer gov.close()
	ld := &typedSourceLoader{
		gov: gov, fset: token.NewFileSet(),
		cpu: make(chan struct{}, 1), checkSlot: make(chan struct{}, 1),
	}
	ld.checkSlot <- struct{}{} // another package's check holds the slot
	var checks atomic.Int32
	setTypedLoadCheckHook(t, func(string) func() { checks.Add(1); return nil })
	p := &packages.Package{PkgPath: "example.com/queued", Types: types.NewPackage("example.com/queued", "queued")}
	done := make(chan bool, 1)
	go func() {
		ok, _ := ld.checkFiles(&types.Config{}, p, nil)
		done <- ok
	}()
	select {
	case <-done:
		t.Fatal("checkFiles returned while the slot was held and the load was live")
	case <-time.After(50 * time.Millisecond):
	}
	gov.cancel(errors.New("stopped while queued"))
	select {
	case ok := <-done:
		if ok {
			t.Fatal("checkFiles reported a check after cancellation")
		}
	case <-time.After(10 * time.Second):
		<-ld.checkSlot // unblock a waiter that ignores cancellation
		<-done
		t.Fatal("queued check waited for the slot holder instead of returning on cancellation")
	}
	if got := len(ld.checkSlot); got != 1 {
		t.Fatalf("slot tokens = %d, want the holder's 1", got)
	}
	if got := checks.Load(); got != 0 {
		t.Fatalf("type checks started = %d, want 0", got)
	}
	<-ld.checkSlot
}

// The upstream reproduction's shape (golang/go#81122): a finished
// dependency whose G[int].Clone() creates the instance H[int] lazily, read as
// a call result by some importers and ranged over by others.
var typedLoadInstanceRaceFixture = map[string]string{
	"go.mod":        "module example.com/inst\n\ngo 1.23\n",
	"dep/dep.go":    "package dep\n\ntype G[T any] []T\n\nfunc F() (g G[int]) { return }\n\ntype H[T any] []T\n\nfunc (G[T]) Clone() (c H[T]) { return }\n",
	"call1/call.go": "package call1\n\nimport \"example.com/inst/dep\"\n\nfunc Use() { x := dep.F().Clone(); _ = x }\n",
	"call2/call.go": "package call2\n\nimport \"example.com/inst/dep\"\n\nfunc Use() { x := dep.F().Clone(); _ = x }\n",
	"range1/rng.go": "package range1\n\nimport \"example.com/inst/dep\"\n\nfunc Use() { for range dep.F().Clone() {} }\n",
	"range2/rng.go": "package range2\n\nimport \"example.com/inst/dep\"\n\nfunc Use() { for range dep.F().Clone() {} }\n",
}

// Under -race, a loader that checks call1..range2 at once is reported by
// the race detector on affected toolchains. Each load builds a fresh
// dependency, so every round starts with H[int] unexpanded.
func TestTypedLoadSharedInstanceRace(t *testing.T) {
	setTypedLoadTestProcs(t)
	dir := t.TempDir()
	writeTypedLoadFixture(t, dir, typedLoadInstanceRaceFixture)
	rounds := 10
	if testing.Short() {
		rounds = 2
	}
	for range rounds {
		gov := governTypedPass(context.Background())
		roots, _, err := loadTypedModule(gov, dir, goModule{}, TypedEdgeEnv())
		gov.close()
		if err != nil {
			t.Fatal(err)
		}
		if len(roots) != 5 {
			t.Fatalf("roots = %d, want 5", len(roots))
		}
		for _, p := range roots {
			if p.IllTyped {
				t.Fatalf("%s: %v", p.ID, typedPackageLoadErrors(p))
			}
		}
	}
}
