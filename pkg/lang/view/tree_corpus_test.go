package view_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// TestLX4PinnedTreeThroughput reuses the HLP corpus and starts timing after
// staging each selection as a memory-backed tree. The normal gate skips it
// unless FATHOM_LP8_CORPUS names the pinned checkout manifest.
func TestLX4PinnedTreeThroughput(t *testing.T) {
	for _, subject := range corpusSubjects(t) {
		t.Run(subject.Dialect+"/"+subject.Subject, func(t *testing.T) {
			files := corpusFiles(t, subject)
			fsys := make(fstest.MapFS, len(files))
			for _, name := range files {
				src, err := os.ReadFile(filepath.Join(subject.Path, filepath.FromSlash(name)))
				if err != nil {
					t.Fatal(err)
				}
				fsys[name] = &fstest.MapFile{Data: src}
			}
			var first []byte
			for _, workers := range []int{1, 4} {
				start := time.Now()
				out := view.ReadTree(context.Background(), fsys, view.TreeOptions{Workers: workers, Timeout: 2 * time.Minute})
				elapsed := time.Since(start)
				var complete, symbols int
				for _, file := range out.Files {
					if file.Err == "" && file.Result.Skipped == "" && !file.Result.Incomplete {
						complete++
					}
					symbols += len(file.Result.Symbols)
				}
				skips := make(map[string]int)
				for _, skip := range out.Skipped {
					skips[skip.Reason]++
				}
				row := map[string]any{
					"dialect": subject.Dialect, "subject": subject.Subject, "commit": subject.Commit,
					"selected": len(files), "files_read": out.FilesRead, "complete": complete,
					"symbols": symbols, "skip_reasons": skips, "workers": workers, "elapsed_seconds": elapsed.Seconds(),
					"files_per_second":   float64(out.FilesRead) / elapsed.Seconds(),
					"symbols_per_second": float64(symbols) / elapsed.Seconds(),
				}
				wire, err := json.Marshal(row)
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("LX-4 throughput %s", wire)
				if out.FilesRead != len(files) {
					t.Errorf("the whole pinned selection must be represented: read %d of %d (%v)", out.FilesRead, len(files), skips)
				}
				wire, err = json.Marshal(out)
				if err != nil {
					t.Fatal(err)
				}
				if first == nil {
					first = wire
				} else if !bytes.Equal(first, wire) {
					t.Error("one and four workers produced different results")
				}
			}
		})
	}
}

// TestLX4aPinnedCompiledFindParity compares the real CLI across the cut
// with the same frozen inputs used by the throughput reading.
func TestLX4aPinnedCompiledFindParity(t *testing.T) {
	baseline, candidate := os.Getenv("FATHOM_LX4_FIND_BASE"), os.Getenv("FATHOM_LX4_FIND_CANDIDATE")
	if baseline == "" || candidate == "" {
		t.Skip("set both compiled find paths")
	}
	for _, subject := range corpusSubjects(t) {
		t.Run(subject.Dialect+"/"+subject.Subject, func(t *testing.T) {
			root := t.TempDir()
			files := corpusFiles(t, subject)
			for _, name := range files {
				destination := filepath.Join(root, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
					t.Fatal(err)
				}
				src, err := os.ReadFile(filepath.Join(subject.Path, filepath.FromSlash(name)))
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(destination, src, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			read := func(binary string) []byte {
				t.Helper()
				cmd := exec.CommandContext(t.Context(), binary, "find", "-root", root, "-max", "100000", "*")
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				out, err := cmd.Output()
				if err != nil || stderr.Len() != 0 {
					t.Fatalf("compiled find: %v: %s", err, stderr.Bytes())
				}
				return out
			}
			want, got := read(baseline), read(candidate)
			if !bytes.Equal(want, got) {
				t.Fatalf("compiled find differed on %d pinned paths. Before %d bytes, after %d", len(files), len(want), len(got))
			}
			t.Logf("LX-4a compiled find parity %d paths %d rows", len(files), bytes.Count(got, []byte{'\n'}))
		})
	}
}
