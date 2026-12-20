package tsengine

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tetratelabs/wazero/api"
)

// T177-R3 a: every grammar module is created through instantiate, so every
// module has the allocator that holds the memory limit.
func TestOneModuleConstructor(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		want := 0
		if f == "memlimit.go" {
			want = 1
		}
		if got := strings.Count(string(src), ".InstantiateModule("); got != want {
			t.Errorf("%s calls InstantiateModule %d times, want %d: every module goes through instantiate", f, got, want)
		}
		// The WASI host module has no linear memory and is no grammar module.
		rest := strings.ReplaceAll(string(src), "wasi_snapshot_preview1.Instantiate(", "")
		for _, other := range []string{".Instantiate(", ".InstantiateWithConfig("} { // wazero's other module constructors
			if strings.Contains(rest, other) {
				t.Errorf("%s calls %s: every module goes through instantiate", f, other)
			}
		}
	}
}

// T177-R3 e: whatever capacity and maximum wazero passes, the allocator never
// holds a buffer whose capacity is over the limit.
func TestLimitedMemoryNeverReservesPastLimit(t *testing.T) {
	// From a small start the buffer grows by copying; it stays within the limit.
	small := newLimitedMemory(264 * 65536)
	for size := uint64(264 * 65536); size <= small.limit; size += 65536 {
		if b := small.Reallocate(size); uint64(len(b)) != size || uint64(cap(b)) > small.limit {
			t.Fatalf("from 264 pages, size %d: len %d cap %d, limit %d", size, len(b), cap(b), small.limit)
		}
	}
	m := newLimitedMemory(1 << 32)
	if uint64(cap(m.buf)) > m.limit {
		t.Fatalf("initial capacity %d over the limit %d", cap(m.buf), m.limit)
	}
	for size := uint64(65536); size <= m.limit; size += 3 * 65536 {
		if b := m.Reallocate(size); uint64(len(b)) != size || uint64(cap(b)) > m.limit {
			t.Fatalf("size %d: len %d cap %d, limit %d", size, len(b), cap(b), m.limit)
		}
	}
	if b := m.Reallocate(m.limit); uint64(len(b)) != m.limit || uint64(cap(b)) != m.limit {
		t.Fatalf("at the limit: len %d cap %d", len(b), cap(b))
	}
	if m.refusedGrow() {
		t.Fatal("a grow within the limit was recorded as refused")
	}
	if b := m.Reallocate(m.limit + 65536); b != nil || !m.refusedGrow() {
		t.Fatal("a grow past the limit was not refused and recorded")
	}
	m.beginCall()
	if m.refusedGrow() {
		t.Fatal("the refusal record outlived its call")
	}
}

// checkLimitHolds is T177-R3 b at one site: a module cannot hold a page past
// the limit. A grow that would cross it is refused from below, and at the
// limit one more page is refused.
func checkLimitHolds(t *testing.T, mod api.Module, mem *limitedMemory) {
	t.Helper()
	limit := MemoryLimit()
	pages := mod.Memory().Size() / 65536
	if pages >= limit {
		t.Fatalf("module starts at %d pages, limit %d", pages, limit)
	}
	if _, ok := mod.Memory().Grow(limit - pages + 1); ok || !mem.refusedGrow() {
		t.Fatalf("a grow from %d pages to one past the limit was not refused (ok=%v)", pages, ok)
	}
	if got := mod.Memory().Size() / 65536; got != pages {
		t.Fatalf("after the refused grow the module holds %d pages, want %d", got, pages)
	}
	mem.beginCall()
	if _, ok := mod.Memory().Grow(limit - pages); !ok || mem.refusedGrow() {
		t.Fatalf("a grow to exactly the limit was refused")
	}
	if _, ok := mod.Memory().Grow(1); ok || !mem.refusedGrow() {
		t.Fatal("at the limit a grow of one page was not refused")
	}
	if got := mod.Memory().Size() / 65536; got != limit {
		t.Fatalf("the module holds %d pages, limit %d", got, limit)
	}
	if uint64(cap(mem.buf)) > mem.limit {
		t.Fatalf("the module's buffer has capacity %d, over the limit %d", cap(mem.buf), mem.limit)
	}
}

// T177-R3 d on one module: a grow refused before a call is not read as a
// memory stop by that call. Here the call fails on the deadline, and the
// failure names the deadline.
func TestRefusalDoesNotCarry(t *testing.T) {
	p, err := NewParser(context.Background(), "python", "tree_sitter_python")
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if _, ok := p.mod.Memory().Grow(MemoryLimit()); ok || !p.mem.refusedGrow() {
		t.Fatal("a grow past the limit was not refused and recorded")
	}
	old, oldBackstop := ParseTimeout, ParseHardBackstop
	ParseTimeout, ParseHardBackstop = time.Nanosecond, 30*time.Second
	defer func() { ParseTimeout, ParseHardBackstop = old, oldBackstop }()
	_, err = p.Parse([]byte(strings.Repeat("def f():\n    return 1\n\n", 2000)))
	var be *BudgetError
	if !errors.As(err, &be) || be.Budget != BudgetTime {
		t.Fatalf("the call after a refused grow: %v, want the deadline budget", err)
	}
}

// T177-R3 c on the branch after instantiation: a module whose start function
// has a grow refused (and handles it) is closed and not returned.
func TestInstantiateClosesAModuleWithARefusedGrow(t *testing.T) {
	// One page of memory and a start function: (drop (memory.grow (i32.const 2000))).
	wasm := []byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00,
		0x01, 0x04, 0x01, 0x60, 0x00, 0x00, // type: () -> ()
		0x03, 0x02, 0x01, 0x00, // function 0 has type 0
		0x05, 0x03, 0x01, 0x00, 0x01, // memory: min 1 page, no maximum
		0x08, 0x01, 0x00, // start: function 0
		0x0a, 0x0a, 0x01, 0x08, 0x00, 0x41, 0xd0, 0x0f, 0x40, 0x00, 0x1a, 0x0b} // code
	ctx := context.Background()
	r, err := ensureRuntime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cm, err := r.CompileModule(ctx, wasm)
	if err != nil {
		t.Fatal(err)
	}
	defer cm.Close(ctx)
	mod, mem, err := instantiate(ctx, r, cm)
	if err == nil || mod != nil || mem != nil || !strings.Contains(err.Error(), "not allocated within") {
		t.Fatalf("instantiate after a refused grow: mod %v mem %v err %v", mod, mem, err)
	}
}

// The limit holds at the parser site. The grammar audit site is checked in
// the fathom_grammar_audit build (memlimit_audit_test.go).
func TestLimitHoldsAtParser(t *testing.T) {
	p, err := NewParser(context.Background(), "python", "tree_sitter_python")
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	checkLimitHolds(t, p.mod, p.mem)
}

// The limit is lowered only before the runtime is built (T175-R4 a).
func TestLowerMemoryLimitRefusedAfterRuntime(t *testing.T) {
	if _, err := ensureRuntime(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := LowerMemoryLimitPages(MemoryLimit() - 1); err == nil {
		t.Fatal("the limit was lowered after the runtime was built")
	}
}

const failClosedEnv = "FATHOM_TSENGINE_FAIL_CLOSED"

// T177-R3 c: a module whose first allocation the limit refuses is not made.
func TestInstantiateFailsClosed(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestInstantiateFailsClosedChild$", "-test.count=1", "-test.v")
	cmd.Env = append(os.Environ(), failClosedEnv+"=1")
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--- PASS: TestInstantiateFailsClosedChild") {
		t.Fatalf("child: %v\n%s", err, out)
	}
}

// TestInstantiateFailsClosedChild runs alone in its own process; without the
// variable it does nothing.
func TestInstantiateFailsClosedChild(t *testing.T) {
	if os.Getenv(failClosedEnv) == "" {
		t.Skip("run by TestInstantiateFailsClosed")
	}
	if err := LowerMemoryLimitPages(0); err == nil {
		t.Fatal("a limit of zero was accepted")
	}
	if err := LowerMemoryLimitPages(MemoryLimitPages + 1); err == nil {
		t.Fatal("a raised limit was accepted")
	}
	if err := LowerMemoryLimitPages(8); err != nil { // under the Python module's initial 264 pages
		t.Fatal(err)
	}
	base := LiveModules()
	p, err := NewParser(context.Background(), "python", "tree_sitter_python")
	if err == nil {
		p.Close()
		t.Fatal("a module whose first allocation exceeds the limit was made")
	}
	if LiveModules() != base {
		t.Fatalf("live modules %d after the refused instantiation, want %d", LiveModules(), base)
	}
}
