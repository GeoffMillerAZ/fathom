package tsengine

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestRaiseMemoryLimitProcess(t *testing.T) {
	for _, scenario := range []string{"bounds", "raised", "raised-lowered", "lowered", "runtime"} {
		t.Run(scenario, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestRaiseMemoryLimitChild$", "-test.count=1")
			cmd.Env = append(os.Environ(), "FATHOM_RAISE_TEST="+scenario)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("child: %v\n%s", err, out)
			}
		})
	}
}

func TestRaiseMemoryLimitChild(t *testing.T) {
	switch os.Getenv("FATHOM_RAISE_TEST") {
	case "":
		t.Skip("subprocess only")
	case "bounds":
		for _, n := range []uint32{0, 1024, 4097, ^uint32(0)} {
			if RaiseMemoryLimitPages(n) == nil {
				t.Fatalf("accepted %d", n)
			}
		}
		if MemoryLimit() != MemoryLimitPages {
			t.Fatal("refusal changed limit")
		}
		if err := RaiseMemoryLimitPages(4096); err != nil {
			t.Fatal(err)
		}
	case "raised":
		if err := RaiseMemoryLimitPages(1025); err != nil {
			t.Fatal(err)
		}
		if MemoryLimit() != 1025 {
			t.Fatalf("limit = %d", MemoryLimit())
		}
		m := newLimitedMemory(0)
		if m.limit != 1025*65536 {
			t.Fatalf("allocator limit = %d", m.limit)
		}
		if m.Reallocate(m.limit+1) != nil || !m.refusedGrow() {
			t.Fatal("allocator did not refuse over limit")
		}
		if RaiseMemoryLimitPages(2048) == nil {
			t.Fatal("second raise accepted")
		}
		p, err := NewParser(context.Background(), "python", "tree_sitter_python")
		if err != nil {
			t.Fatal(err)
		}
		checkLimitHolds(t, p.mod, p.mem)
		p.Close()
	case "raised-lowered":
		if err := RaiseMemoryLimitPages(2048); err != nil {
			t.Fatal(err)
		}
		if err := LowerMemoryLimitPages(1024); err != nil {
			t.Fatal(err)
		}
		if RaiseMemoryLimitPages(2048) == nil {
			t.Fatal("raise after lowering accepted")
		}
	case "lowered":
		if err := LowerMemoryLimitPages(1023); err != nil {
			t.Fatal(err)
		}
		if RaiseMemoryLimitPages(2048) == nil {
			t.Fatal("raise after lowering accepted")
		}
	case "runtime":
		if _, err := ensureRuntime(context.Background()); err != nil {
			t.Fatal(err)
		}
		if RaiseMemoryLimitPages(2048) == nil {
			t.Fatal("raise after runtime accepted")
		}
	default:
		t.Fatal("unknown scenario")
	}
}

func TestEffectiveParseBackstop(t *testing.T) {
	oldTimeout, oldBackstop := ParseTimeout, ParseHardBackstop
	defer func() { ParseTimeout, ParseHardBackstop = oldTimeout, oldBackstop }()
	ParseTimeout, ParseHardBackstop = 3*time.Second, 0
	if got := EffectiveParseBackstop(); got != 6*time.Second {
		t.Fatal(got)
	}
	ParseTimeout = 4 * time.Second
	if got := EffectiveParseBackstop(); got != 8*time.Second {
		t.Fatal(got)
	}
	ParseHardBackstop = time.Second
	if got := EffectiveParseBackstop(); got != time.Second {
		t.Fatal(got)
	}
}
