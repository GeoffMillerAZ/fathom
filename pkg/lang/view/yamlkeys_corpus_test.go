package view

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// TestPlainYAMLCorpusReading is the measurement behind docs/bench/readings/library-platform/lp2-176-plain-yaml.md.
// FATHOM_LP176_ORACLE names what oracle.rb printed for files under FATHOM_LP176_ROOT. Every listed file that
// no dialect claims is graded, path, first line and last line.
func TestPlainYAMLCorpusReading(t *testing.T) {
	root, record := os.Getenv("FATHOM_LP176_ROOT"), os.Getenv("FATHOM_LP176_ORACLE")
	if root == "" || record == "" {
		t.Skip("FATHOM_LP176_ROOT and FATHOM_LP176_ORACLE not set")
	}
	f, err := os.Open(record)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	count := map[string]int{}
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 1<<26)
	for lines.Scan() {
		var want yamlOracle
		if err := json.Unmarshal(lines.Bytes(), &want); err != nil {
			t.Fatal(err)
		}
		src, err := os.ReadFile(filepath.Join(root, want.Path))
		if err != nil {
			count["unreadable"]++
			continue
		}
		res, err := r.Extract(context.Background(), lang.File{Path: want.Path, Src: src})
		if err != nil || !PlainYAMLCandidate(want.Path, res) {
			count["claimed or not read"]++
			continue
		}
		got, reason := PlainYAML(context.Background(), res, src)
		switch {
		case reason != "":
			count["refused "+reason+", libyaml "+want.Error]++
		case want.Error != "":
			count["answered, libyaml "+want.Error]++
			t.Logf("answered, libyaml %s: %s", want.Error, want.Path)
		default:
			g, w := yamlRows(got.Symbols), oracleRows(want.Keys)
			count["files compared"]++
			count["libyaml paths"] += len(w)
			equal := 0
			for _, row := range w {
				if _, ok := slices.BinarySearch(g, row); ok {
					equal++
				}
			}
			count["equal paths"] += equal
			if !slices.Equal(g, w) {
				count["files differing"]++
				t.Logf("differs: %s (%d of %d equal, %d answered)", want.Path, equal, len(w), len(g))
			}
		}
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	out, _ := json.MarshalIndent(count, "", "  ")
	t.Logf("%s", out)
}
