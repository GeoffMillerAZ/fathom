package main

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestTreeCacheKilledFileIsReadAgain(t *testing.T) {
	cacheTestBuild(t)
	root, cache := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(root, "fault-kill.txt"), "x\n")
	var starts atomic.Int64
	previous := childCommand
	childCommand = func(ctx context.Context, args []string) (*exec.Cmd, error) { starts.Add(1); return previous(ctx, args) }
	t.Cleanup(func() { childCommand = previous })
	args := []string{"-root", root, "-result-cache", cache, "fault-kill.txt"}
	for i := 0; i < 2; i++ {
		starts.Store(0)
		files, code, out, stderr := runBatch(t, args...)
		if starts.Load() == 0 {
			t.Fatalf("attempt %d reused the killed read", i+1)
		}
		if code != 0 || len(files) != 1 || files[0].Path != "fault-kill.txt" || files[0].Result == nil || !files[0].Result.Incomplete || !strings.Contains(strings.Join(files[0].Result.Notes, " "), "signal: killed") {
			t.Fatalf("attempt %d: exit %d, output %s, stderr %s", i+1, code, out, stderr)
		}
		entries, err := filepath.Glob(filepath.Join(cache, "results", "*.json"))
		if err != nil || len(entries) != 0 {
			t.Fatalf("attempt %d: cached killed read: %v, %v", i+1, entries, err)
		}
	}
}

func TestTreeCacheLimitParity(t *testing.T) {
	cacheTestBuild(t)
	root, cache := t.TempDir(), t.TempDir()
	for _, name := range []string{"a.go", "b.go", "c.go", "d.go"} {
		writeFile(t, filepath.Join(root, name), "package p\nfunc F"+strings.TrimSuffix(name, ".go")+"() {}\n")
	}
	for _, bound := range [][]string{{"-max-files", "2"}, {"-max-bytes", "45"}} {
		t.Run(bound[0], func(t *testing.T) {
			args := append([]string{"find", "-root", root}, bound...)
			args = append(args, "*")
			want, wantErr, wantCode := runGraph(t, args...)
			reason, stopped := "file-limit", "c.go"
			if bound[0] == "-max-bytes" {
				reason, stopped = "byte-limit", "b.go"
			}
			if wantCode != 1 || !strings.Contains(want, `"path":"`+stopped+`","reason":"`+reason+`"`) {
				t.Fatalf("wrong cold boundary: exit %d, output %s, stderr %s", wantCode, want, wantErr)
			}
			cached := append([]string{"find", "-result-cache", cache}, args[1:]...)
			for i := 0; i < 2; i++ {
				got, gotErr, gotCode := runGraph(t, cached...)
				if got != want || gotErr != wantErr || gotCode != wantCode {
					t.Fatalf("attempt %d differs: exit %d/%d\nout %s\nwant %s\nstderr %s\nwant %s", i+1, gotCode, wantCode, got, want, gotErr, wantErr)
				}
			}
		})
	}
}

func TestTreeCacheComposedParity(t *testing.T) {
	cacheTestBuild(t)
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.go"), "package p\nfunc F() {}\n")
	writeFile(t, filepath.Join(root, "README.md"), "# Hello\n[missing](missing.md)\n")
	for _, verb := range [][]string{{"dossier", "-root", root}, {"links", "-broken", "-root", root}} {
		t.Run(verb[0], func(t *testing.T) {
			cache := t.TempDir()
			want, wantErr, wantCode := runGraph(t, verb...)
			if verb[0] == "links" && wantCode != 1 {
				t.Fatalf("broken links exit %d: %s %s", wantCode, want, wantErr)
			}
			if verb[0] == "dossier" && wantCode > 1 {
				t.Fatalf("dossier exit %d: %s", wantCode, wantErr)
			}
			args := append([]string{verb[0], "-result-cache", cache}, verb[1:]...)
			for i := 0; i < 2; i++ {
				got, gotErr, gotCode := runGraph(t, args...)
				if got != want || gotErr != wantErr || gotCode != wantCode {
					t.Fatalf("attempt %d differs: exit %d/%d\nout %s\nwant %s\nstderr %s\nwant %s", i+1, gotCode, wantCode, got, want, gotErr, wantErr)
				}
			}
		})
	}
}
