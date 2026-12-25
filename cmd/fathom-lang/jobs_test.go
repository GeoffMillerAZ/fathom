package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

// TestTreeJobsKeepEveryByte: the number of parsing children never changes a tree read's output, at a file limit, at a
// byte limit or when one file ends its child.
func TestTreeJobsKeepEveryByte(t *testing.T) {
	root := t.TempDir()
	for i := range 12 {
		write(t, root, fmt.Sprintf("f%02d.go", i), fmt.Sprintf("package fixture\nfunc Alpha%02d() {}\n", i))
		write(t, root, fmt.Sprintf("d%02d.md", i), fmt.Sprintf("[next](f%02d.go) [gone](gone%02d.go)\n", i, i))
	}
	write(t, root, "fault-kill.txt", "x\n")
	// These sort after the file that ends its child, so a restart that loses later files shows.
	for i := range 6 {
		write(t, root, fmt.Sprintf("z%02d.go", i), fmt.Sprintf("package fixture\nfunc AlphaZ%02d() {}\n", i))
	}

	var started atomic.Int64
	previous := childCommand
	childCommand = func(ctx context.Context, args []string) (*exec.Cmd, error) {
		started.Add(1)
		return previous(ctx, args)
	}
	t.Cleanup(func() { childCommand = previous })

	for _, verb := range [][]string{{"find", "Alpha*"}, {"links"}} {
		for _, bound := range [][]string{nil, {"-max-files", "7"}, {"-max-bytes", "300"}} {
			var want string
			var wantCode int
			for _, jobs := range []string{"1", "2", "4"} {
				args := append([]string{verb[0], "-root", root, "-jobs", jobs}, bound...)
				args = append(args, verb[1:]...)
				started.Store(0)
				out, errw, code := treeViewCommand("", args...)
				got := out + errw
				if bound == nil {
					if skipped := skippedOf(t, out); !slices.Equal(skipped, []string{"fault-kill.txt"}) {
						t.Fatalf("%v: skipped %v, want only the file that ends its child", args, skipped)
					}
					if verb[0] == "find" && !strings.Contains(out, "AlphaZ05") {
						t.Fatalf("%v: a file after the killed one is lost:\n%s", args, out)
					}
				}
				if jobs == "1" {
					want, wantCode = got, code
					continue
				}
				if got != want || code != wantCode {
					t.Fatalf("%v: exit %d, want %d\n%s\nwant\n%s", args, code, wantCode, got, want)
				}
				if bound == nil && started.Load() < 2 {
					t.Fatalf("%v: %d children started, want several", args, started.Load())
				}
			}
		}
	}
	for _, jobs := range []string{"0", "-1", "17", "x"} {
		if _, _, code := treeViewCommand("", "find", "-root", root, "-jobs", jobs, "Alpha*"); code != 2 {
			t.Errorf("-jobs %s: exit %d, want 2", jobs, code)
		}
	}
}

// skippedOf is the skipped paths of the last JSON value of a find or links answer.
func skippedOf(t *testing.T, out string) []string {
	t.Helper()
	var last struct {
		Skipped []struct {
			Path string `json:"path"`
		} `json:"skipped"`
	}
	for dec := json.NewDecoder(strings.NewReader(out)); dec.More(); {
		if err := dec.Decode(&last); err != nil {
			t.Fatalf("decoding %s: %v", out, err)
		}
	}
	var paths []string
	for _, skip := range last.Skipped {
		paths = append(paths, skip.Path)
	}
	return paths
}
