package main

import (
	"encoding/json"
	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestClosureHonoursGoKindCompleteness(t *testing.T) {
	root := filepath.Join("testdata", "graph-go-kind-complete")
	mixed := t.TempDir()
	for _, name := range []string{"go.mod", "p.go", "p_linux.go", "asset.txt"} {
		src, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if name == "p.go" {
			src = append(src, "\n//go:generate echo fixture\n"...)
		}
		write(t, mixed, name, string(src))
	}
	for _, tc := range []struct {
		name, root, kinds string
		wantComplete      bool
		wantStopper       string
		onlyStopper       bool
	}{
		{"imports", root, "import", true, "", false},
		{"imports and embeds", root, "import,embed", false, "f:asset.txt", true},
		{"default includes build inputs", root, "", false, "f:p.go", false},
		{"inert directive certifies imports", mixed, "import", true, "", false},
		{"default still follows other kinds", mixed, "", false, "f:p.go", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{"closure", "-root", tc.root}
			if tc.kinds != "" {
				args = append(args, "-deps-kinds", tc.kinds)
			}
			wire, stderr, code := runGraph(t, append(args, "p.go")...)
			if code != 0 || stderr != "" {
				t.Fatalf("closure exit %d: %s", code, stderr)
			}
			var got closureReport
			if err := json.Unmarshal([]byte(wire), &got); err != nil {
				t.Fatal(err)
			}
			if got.Complete != tc.wantComplete || got.TreeComplete != tc.wantComplete {
				t.Errorf("complete=%v tree_complete=%v, want %v", got.Complete, got.TreeComplete, tc.wantComplete)
			}
			if tc.wantComplete && len(got.Stoppers) != 0 {
				t.Fatalf("complete closure carries stoppers: %+v", got.Stoppers)
			}
			if tc.wantStopper != "" && !slices.ContainsFunc(got.Stoppers, func(s compose.StopperOut) bool {
				return s.ID == tc.wantStopper
			}) {
				t.Errorf("missing stopper %s in %+v", tc.wantStopper, got.Stoppers)
			}
			if tc.onlyStopper && len(got.Stoppers) != 1 {
				t.Errorf("want only stopper %s, got %+v", tc.wantStopper, got.Stoppers)
			}
		})
	}
}
