package view

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestTOMLTableCorpusReading is the measurement behind docs/bench/readings/library-platform/lp2-177-toml-tables.md.
// FATHOM_LP177_ORACLE names what oracle.py printed for files under FATHOM_LP177_ROOT.
func TestTOMLTableCorpusReading(t *testing.T) {
	root, record := os.Getenv("FATHOM_LP177_ROOT"), os.Getenv("FATHOM_LP177_ORACLE")
	if root == "" || record == "" {
		t.Skip("FATHOM_LP177_ROOT and FATHOM_LP177_ORACLE not set")
	}
	f, err := os.Open(record)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	count := map[string]int{}
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 1<<26)
	for lines.Scan() {
		var want tomlOracle
		if err := json.Unmarshal(lines.Bytes(), &want); err != nil {
			t.Fatal(err)
		}
		src, err := os.ReadFile(filepath.Join(root, want.Path))
		if err != nil {
			count["unreadable"]++
			continue
		}
		got, reason := tomlTableSymbols(src)
		switch {
		case reason != "":
			count["refused "+reason+", tomllib "+want.Error]++
		case want.Error != "":
			count["answered, tomllib "+want.Error]++
			t.Logf("answered, tomllib %s: %s", want.Error, want.Path)
		default:
			g, w := tomlRows(got), tomlOracleRows(want.Tables)
			count["files compared"]++
			count["tomllib tables"] += len(w)
			count["tables whose lines differ alone"] += len(want.Bad)
			for _, row := range w {
				if _, ok := slices.BinarySearch(g, row); ok {
					count["equal tables"]++
				}
			}
			if !slices.Equal(g, w) || len(want.Bad) > 0 {
				t.Logf("differs: %s (%d read, %d answered, bad %d)", want.Path, len(w), len(g), len(want.Bad))
			}
		}
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	out, _ := json.MarshalIndent(count, "", "  ")
	t.Logf("%s", out)
}
