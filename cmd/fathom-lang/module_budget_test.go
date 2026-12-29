package main

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestModuleBudgetCLI(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "x.go"), "package x\nfunc F() {}\n")
	for _, args := range [][]string{
		{"extract", "x.go"}, {"at", "x.go:1"}, {"outline", "x.go"},
		{"window", "x.go:1"}, {"inventory"}, {"links"},
	} {
		t.Run(args[0], func(t *testing.T) {
			call := func(options ...string) (string, string, int) {
				cmd := append([]string{args[0], "-root", root}, options...)
				return runGraph(t, append(cmd, args[1:]...)...)
			}
			stock, stderr, code := call()
			if stock == "" || code != 0 {
				t.Fatalf("stock: %d %.180s", code, stderr)
			}
			for _, limit := range []string{"64MiB", "128MiB", "256MiB"} {
				out, stderr, status := call("-module-memory", limit)
				if status != code || out != stock {
					t.Errorf("limit %s: exit %d, %.180s", limit, status, stderr)
				}
			}
			for _, opts := range [][]string{{"-module-memory", "63MiB"}, {"-module-memory", "257MiB"}, {"-module-memory", "65537KiB"}, {"-module-memory", "256MiB", "-max-memory", "3GiB"}} {
				if _, stderr, code := call(opts...); code != 2 || !strings.Contains(stderr, "module-memory") {
					t.Errorf("flags %v: %d %.180s", opts, code, stderr)
				}
			}
			if tsengine.MemoryLimit() != tsengine.MemoryLimitPages {
				t.Fatal("parent was raised")
			}
		})
	}
}

func TestModuleBudgetRefusals(t *testing.T) {
	for _, args := range [][]string{
		{"extract", "-in-process", "x.go"}, {"at", "-in-process", "x.go:1"},
		{"window", "-in-process", "x.go:1"}, {"outline", "-in-process", "x.go"},
		{"extract", "-archive", "fixture.tar"}, {"links", "-jobs", "2"},
		{"extract", "-supervised-child", "-max-memory", "1GiB"},
	} {
		cmd := append([]string{args[0], "-module-memory", "128MiB"}, args[1:]...)
		if _, stderr, code := runGraph(t, cmd...); code != 2 || !strings.Contains(stderr, "module-memory") {
			t.Errorf("%v: %d %.160s", args, code, stderr)
		}
	}
	saved := hostOS
	hostOS = "wasip1"
	t.Cleanup(func() { hostOS = saved })
	if _, _, code := runGraph(t, "extract", "-module-memory", "128MiB", "a.py"); code != 2 {
		t.Fatal("a processless host accepted a raise")
	}
}

func TestRaisedModuleReadingDoesNotEscapeToStock(t *testing.T) {
	cacheTestBuild(t)
	root, cache := t.TempDir(), t.TempDir()
	// A large literal tree, built here so the source stays synthetic.
	src := "table = {\n" + strings.Repeat("'name': 12345,\n", 70000) + "}\n"
	if err := os.WriteFile(filepath.Join(root, "table.py"), []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	var stock string
	for _, size := range []string{"64MiB", "256MiB", "64MiB", "256MiB"} {
		out, stderr, code := runGraph(t, "extract", "-root", root, "-module-memory", size, "-result-cache", cache, "table.py")
		if code > 1 || out == "" {
			t.Fatalf("%s: %d %.160s", size, code, stderr)
		}
		if size == "64MiB" {
			if !strings.Contains(out, "module-memory-limit") || (stock != "" && stock != out) {
				t.Fatalf("stock lost stop: %.300s", out)
			}
			stock = out
		} else if strings.Contains(out, "module-memory-limit") || strings.Contains(out, `"incomplete": true`) || strings.Contains(out, "read-killed:") || !strings.Contains(out, `"table"`) {
			t.Fatalf("raised read not complete: %.460s", out)
		}
	}
}

func TestModuleBudgetAccount(t *testing.T) {
	for _, tc := range []struct {
		mib      uint64
		deadline time.Duration
		want     uint64
	}{
		{256, 30 * time.Second, 3984},
		{256, 30*time.Second - time.Nanosecond, 3472},
		{128, 10 * time.Second, 2176},
		{128, 10*time.Second - time.Nanosecond, 1920},
	} {
		got, err := moduleBudgetMiB(tc.mib, tc.deadline, 20*time.Second)
		if err != nil || got != tc.want {
			t.Fatalf("%+v: %d (%v)", tc, got, err)
		}
	}
	f := flag.NewFlagSet("links", flag.ContinueOnError)
	ctx, err := configureModule(t.Context(), f, "256MiB", 3984<<20, lang.DefaultReadDeadline)
	if err != nil {
		t.Fatal(err)
	}
	sup := newTreeSupervisor(ctx, 3984<<20, nil)
	if treeJobs(ctx) != 1 || sup.deadline != lang.DefaultReadDeadline {
		t.Fatal("raised tree read must use one worker with a file deadline")
	}
	if _, err := configureModule(t.Context(), f, "256MiB", (3984<<20)-1, lang.DefaultReadDeadline); err == nil {
		t.Fatal("admitted a budget one byte too small")
	}
}

// Count references, including taking the setter as a function value.
// Test helpers exercise the internal setter in their own processes.
func TestOnlySupervisedCLIChangesModuleLimit(t *testing.T) {
	cmd := exec.Command("git", "grep", "-n", "-w", "RaiseMemoryLimitPages", "--", "*.go", ":!**/*_test.go")
	cmd.Dir = filepath.Join("..", "..")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("audit: %v: %.300s", err, out)
	}
	var decl, call int
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		file, _, _ := strings.Cut(line, ":")
		parts := strings.SplitN(line, ":", 3)
		if len(parts) == 3 && strings.HasPrefix(strings.TrimSpace(parts[2]), "//") {
			continue
		}
		switch file {
		case "internal/extractor/tsengine/compcache.go":
			if !strings.Contains(line, "func RaiseMemoryLimitPages(") {
				t.Errorf("unexpected setter alias %s", line)
			}
			decl++
		case "cmd/fathom-lang/module_budget.go":
			call++
		default:
			t.Errorf("new grammar limit authority: %s", line)
		}
	}
	if decl != 1 || call != 1 {
		t.Fatalf("setter declarations=%d calls=%d", decl, call)
	}
}

func TestRecycleRequiresRaisedLimitAndBackstop(t *testing.T) {
	for _, tc := range []struct {
		limit        uint32
		count        uint64
		want, called bool
	}{
		{1024, 1, false, false}, {1023, 1, false, false}, {1025, 0, false, true}, {1025, 1, true, true},
	} {
		called := false
		got := shouldRecycle(tc.limit, func() uint64 { called = true; return tc.count })
		if got != tc.want || called != tc.called {
			t.Errorf("limit=%d count=%d got=%t called=%t", tc.limit, tc.count, got, called)
		}
	}
}

func TestModuleBudgetRequiresSupervisor(t *testing.T) {
	cmd := exec.Command(os.Args[0], "extract", "-supervised-child", "-module-memory", "128MiB")
	cmd.Env = append(os.Environ(), childEnv+"=1", "FATHOM_LANG_BUDGET_PARENT=")
	cmd.Stdin = strings.NewReader("{}\n")
	out, err := cmd.CombinedOutput()
	if err == nil || cmd.ProcessState.ExitCode() != 2 || !strings.Contains(string(out), "-module-memory") {
		t.Fatalf("direct child accepted an increase: %v %.150s", err, out)
	}
}
