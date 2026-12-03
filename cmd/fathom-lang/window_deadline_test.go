package main

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The controlled clock of LX-6 r3 F1: a file's acquisition takes slowAcquire, its extraction would take slowExtract,
// and the deadline is slowDeadline, so one deadline across both leaves slowDeadline-slowAcquire for the extraction.
const (
	slowDeadline = 600 * time.Millisecond
	slowAcquire  = 540 * time.Millisecond
	slowExtract  = 3 * time.Second
)

type slowExtractor struct{}

func (slowExtractor) Extract(_ context.Context, _ lang.File) (lang.Extracted, error) {
	time.Sleep(slowExtract) // ignores the context, as a parser does
	return lang.Extracted{}, nil
}

// slowReaderOptions adds a native dialect for .slowx files whose extraction is slow.
func slowReaderOptions() []lang.Option {
	m := lang.Match{ID: "slowx", Kind: "tooling", Extensions: []string{".slowx"}, Kinds: map[string]string{"RowDef": "function"}}
	return []lang.Option{lang.WithExtractor(m, slowExtractor{})}
}

func slowRoot(t *testing.T) string {
	root := t.TempDir()
	write(t, root, "slow-acquire.slowx", "x\n")
	write(t, root, "a.go", "package a\n\nfunc F() {}\n")
	return root
}

// LX-6 r3 F1: acquisition and extraction share one per-file deadline, in-process and supervised. With the old fresh
// timer for the extraction, the in-process read returned after about 1.1 s and the supervised child was killed.
func TestWindowOneDeadlineAcrossAcquireAndExtract(t *testing.T) {
	shortTimings(t)
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(2)) // at one slot the abandoned extraction makes the neighbor read-busy
	root := slowRoot(t)
	for _, mode := range []string{"in-process", "supervised"} {
		args := []string{"-root", root, "-deadline", slowDeadline.String(), "slow-acquire.slowx:1", "a.go:3"}
		if mode == "in-process" {
			args = append([]string{"-in-process"}, args...)
		}
		begin := time.Now()
		out, errw, code := runWindow(t, args...)
		took := time.Since(begin)
		if code != 1 {
			t.Fatalf("%s: exit %d: %s\n%s", mode, code, errw, out)
		}
		q := decodeWindow(t, out)
		if len(q) != 2 || q[0].Plan != nil || !strings.HasPrefix(q[0].Error, "read-deadline:") || q[1].Plan == nil || q[1].Error != "" {
			t.Errorf("%s: want the slow file a read-deadline entry and its healthy neighbor answered: %+v", mode, q)
		}
		if mode == "in-process" && took > slowDeadline+300*time.Millisecond {
			t.Errorf("%s: %v for one file, more than one %v deadline", mode, took, slowDeadline)
		}
	}
}

// LX-6 r3 F1: a local acquisition that passed its deadline is counted until it returns.
func TestWindowCountsAbandonedAcquisition(t *testing.T) {
	stallAcquisitions(t)
	root := t.TempDir()
	write(t, root, "stall-acquire.txt", "x\n")
	before := acquireAbandoned.Abandoned()
	if _, _, code := runWindow(t, "-in-process", "-root", root, "-deadline", "150ms", "stall-acquire.txt:1"); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if got := acquireAbandoned.Abandoned(); got != before+1 {
		t.Errorf("abandoned acquisitions %d, want %d", got, before+1)
	}
}

// LX-6 r3 K131: when the reader's own timer ends the extraction a hair before the shared one, the file is still the
// same read-deadline entry, not an Incomplete Result with a plan. The reader here has a shorter deadline than the
// shared one, so its timer fires first every time.
func TestWindowReaderDeadlineIsTheSameEntry(t *testing.T) {
	root := t.TempDir()
	write(t, root, "fast.slowx", "x\n")
	opts := append(slowReaderOptions(), lang.WithLimits(lang.Limits{ReadDeadline: 100 * time.Millisecond}))
	r, err := lang.New(opts...)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	e, err := readWindowOne(context.Background(), r, root, 5*time.Second, "fast.slowx")
	if err != nil {
		t.Fatal(err)
	}
	if e.Result != nil || !strings.HasPrefix(e.Error, "read-deadline:") {
		t.Errorf("want a read-deadline entry with no Result: %+v", e)
	}
}

// LX-6 r3 K131: a fast acquisition and a slow extraction give the same answer on every run.
func TestWindowFastAcquireSlowExtractIsStable(t *testing.T) {
	root := t.TempDir()
	write(t, root, "fast.slowx", "x\n")
	for i := 0; i < 15; i++ {
		out, errw, code := runWindow(t, "-in-process", "-root", root, "-deadline", "150ms", "fast.slowx:1")
		q := decodeWindow(t, out)
		if code != 1 || len(q) != 1 || q[0].Plan != nil || !strings.HasPrefix(q[0].Error, "read-deadline:") {
			t.Fatalf("run %d: exit %d %s %+v", i, code, errw, q)
		}
	}
}

// LX-6 r3 K133: with the abandoned acquisitions at the limit, a file is a read-busy entry and its acquisition is
// not started.
func TestWindowStartsNoAcquisitionWhenSaturated(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.go", "package a\n\nfunc F() {}\n")
	old := windowAbandonLimit
	windowAbandonLimit = func() int { return int(acquireAbandoned.Abandoned()) }
	defer func() { windowAbandonLimit = old }()
	out, errw, code := runWindow(t, "-in-process", "-root", root, "a.go:3")
	q := decodeWindow(t, out)
	if code != 1 || len(q) != 1 || q[0].Plan != nil || !strings.HasPrefix(q[0].Error, "read-busy:") {
		t.Fatalf("exit %d %s %+v", code, errw, q)
	}
}

// LX-6 r3 K161: an acquisition stalled by a test ends at that test's cleanup, and the process-wide counter returns to
// its baseline, so a later in-process read is never refused for an earlier test's stall.
func TestStalledAcquisitionsEndAtCleanup(t *testing.T) {
	before := acquireAbandoned.Abandoned()
	t.Run("stall", func(t *testing.T) {
		stallAcquisitions(t)
		root := t.TempDir()
		write(t, root, "stall-acquire.txt", "x\n")
		if _, _, code := runWindow(t, "-in-process", "-root", root, "-deadline", "100ms", "stall-acquire.txt:1"); code != 1 {
			t.Fatalf("exit %d", code)
		}
	})
	if got := acquireAbandoned.Abandoned(); got != before {
		t.Errorf("abandoned acquisitions %d after the stalling test ended, want the baseline %d", got, before)
	}
}

// LX-6 r3 K162: when GOMAXPROCS extractions have been abandoned in the reader, the next file is a read-busy entry
// with no plan, as it is when acquisitions are saturated. In-process only: a supervised child is ended after the
// first deadline entry, so its reader never saturates.
func TestWindowExtractionSaturationIsReadBusy(t *testing.T) {
	shortTimings(t)
	// Two abandoned extractions saturate, and all start well inside slowExtract's sleep whatever the core count.
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(2))
	root := t.TempDir()
	write(t, root, "a.go", "package a\n\nfunc F() {}\n")
	args := []string{"-root", root, "-deadline", "100ms"}
	n := runtime.GOMAXPROCS(0)
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("s%d.slowx", i)
		write(t, root, name, "x\n")
		args = append(args, name+":1")
	}
	args = append(args, "a.go:3")
	out, errw, code := runWindow(t, append([]string{"-in-process"}, args...)...)
	q := decodeWindow(t, out)
	if code != 1 || len(q) != n+1 {
		t.Fatalf("exit %d %s %d queries", code, errw, len(q))
	}
	last := q[n]
	if last.Plan != nil || !strings.HasPrefix(last.Error, "read-busy:") {
		t.Errorf("want a read-busy entry with no plan for the file after %d abandoned extractions: %+v", n, last)
	}
	if strings.Contains(last.Error, "busy: busy:") {
		t.Errorf("the reader's busy prefix is doubled: %q", last.Error)
	}
}

// LX-6 r3 K162: the child's own busy answer is the same read-busy entry, and the supervisor ends that child.
func TestWindowTaskAbandonedOnReadBusy(t *testing.T) {
	task := windowTask(readConfig{deadline: time.Second})
	if !task.abandoned(windowEntry{Path: "x", Error: "read-busy: 4 reads past the 1s deadline are still running"}) {
		t.Error("a read-busy entry means the child holds abandoned work: end it")
	}
}

// LX-6 r4 F1: with the extraction slots full, an existing file is acquired and then refused parsing (read-busy), and a
// missing file never reaches the reader, so it gets its filesystem answer, not read-busy. The boundary is the one the
// help and the change note state: acquisition saturation refuses the acquisition, extraction saturation refuses parsing.
func TestWindowExtractionSaturationMissingPathGetsFilesystemAnswer(t *testing.T) {
	shortTimings(t)
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(2))
	root := t.TempDir()
	write(t, root, "a.go", "package a\n\nfunc F() {}\n")
	args := []string{"-in-process", "-root", root, "-deadline", "100ms"}
	n := runtime.GOMAXPROCS(0)
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("s%d.slowx", i)
		write(t, root, name, "x\n")
		args = append(args, name+":1")
	}
	args = append(args, "a.go:3", "missing.go:1")
	out, errw, code := runWindow(t, args...)
	q := decodeWindow(t, out)
	if code != 1 || len(q) != n+2 {
		t.Fatalf("exit %d %s %d queries", code, errw, len(q))
	}
	if existing := q[n]; existing.Plan != nil || !strings.HasPrefix(existing.Error, "read-busy:") {
		t.Errorf("an existing file under extraction saturation is acquired and refused parsing: %+v", existing)
	}
	missing := q[n+1]
	if missing.Plan != nil || missing.Error == "" || strings.HasPrefix(missing.Error, "read-busy:") || !strings.Contains(missing.Error, "no such file") {
		t.Errorf("a missing file under extraction saturation gets its filesystem answer: %+v", missing)
	}
}

// LX-6 r4 F1: at one slot, an abandoned local acquisition makes the next file of the same process read-busy, and the
// supervised run answers it with a fresh child. At two slots the one abandoned acquisition leaves a slot, so the
// in-process neighbor is read (the healthy-neighbor control). Each case stalls its own acquisition, ended at its cleanup.
func TestWindowOneSlotAbandonedAcquisitionNeighbor(t *testing.T) {
	shortTimings(t)
	root := t.TempDir()
	write(t, root, "a.go", "package a\n\nfunc F() {}\n")
	write(t, root, "stall-acquire.txt", "x\n")
	neighbor := func(t *testing.T, slots int, mode string) windowQuery {
		stallAcquisitions(t)
		defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(slots))
		args := []string{"-root", root, "-deadline", "300ms", "stall-acquire.txt:1", "a.go:3"}
		if mode == "in-process" {
			args = append([]string{"-in-process"}, args...)
		}
		out, errw, code := runWindow(t, args...)
		if code != 1 {
			t.Fatalf("exit %d: %s\n%s", code, errw, out)
		}
		q := decodeWindow(t, out)
		if len(q) != 2 || q[0].Plan != nil || !strings.Contains(q[0].Error, "read-deadline") {
			t.Fatalf("the stalled file is a read-deadline entry: %+v", q)
		}
		return q[1]
	}
	t.Run("one slot in-process", func(t *testing.T) {
		if n := neighbor(t, 1, "in-process"); n.Plan != nil || !strings.HasPrefix(n.Error, "read-busy:") {
			t.Errorf("the neighbor of an abandoned acquisition is read-busy: %+v", n)
		}
	})
	t.Run("one slot supervised", func(t *testing.T) {
		t.Setenv("GOMAXPROCS", "1") // the child inherits the environment, not the parent's runtime setting
		if n := neighbor(t, 1, "supervised"); n.Plan == nil || n.Error != "" {
			t.Errorf("the fresh child reads the neighbor: %+v", n)
		}
	})
	t.Run("two slots in-process", func(t *testing.T) {
		if n := neighbor(t, 2, "in-process"); n.Plan == nil || n.Error != "" {
			t.Errorf("one abandoned acquisition leaves a slot, the neighbor is read: %+v", n)
		}
	})
}
