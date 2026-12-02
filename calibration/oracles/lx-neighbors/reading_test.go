package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// readingDir holds the committed census JSON and the reading that reports it.
var readingDir = filepath.Join("..", "..", "..", "docs", "bench", "readings", "library-excellence")

// TestReadingNamesSampleBelowMinimum: every cell a frozen census JSON records
// with sample_minimum_holds false is marked "sample below minimum" in its
// language's row of the reading's count table (B2), and the reading never
// claims every counted cell holds the minimum without naming the exception.
func TestReadingNamesSampleBelowMinimum(t *testing.T) {
	md, err := os.ReadFile(filepath.Join(readingDir, "lx-45-neighbors-census.md"))
	if err != nil {
		t.Fatal(err)
	}
	reading := string(md)
	rows := map[string][]string{}
	for _, line := range strings.Split(reading, "\n") {
		if !strings.HasPrefix(line, "| ") {
			continue
		}
		cols := strings.Split(strings.Trim(line, "|"), "|")
		for i := range cols {
			cols[i] = strings.TrimSpace(cols[i])
		}
		// The count table is the first table whose rows carry eight cells.
		if len(cols) == 8 {
			if _, seen := rows[cols[0]]; !seen {
				rows[cols[0]] = cols
			}
		}
	}
	files, err := filepath.Glob(filepath.Join(readingDir, "lx-45-census-*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 5 {
		t.Fatalf("want five frozen census files, got %d", len(files))
	}
	below := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var r Reading
		if err := json.Unmarshal(b, &r); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		row, ok := rows[r.Language]
		if !ok {
			t.Errorf("%s: no count-table row in the reading", r.Language)
			continue
		}
		for _, c := range []struct {
			name string
			cell Verdict
			col  int
		}{{"same-file", r.Same, 4}, {"imported", r.Imported, 7}} {
			if c.cell.Sample {
				continue
			}
			below++
			if !strings.Contains(row[c.col], "sample below minimum") {
				t.Errorf("%s %s: sample_minimum_holds is false but the count table reads %q", r.Language, c.name, row[c.col])
			}
		}
	}
	if below > 0 && strings.Contains(reading, "Every counted cell holds the 300-pair sample minimum (") {
		t.Error("the reading claims every counted cell holds the sample minimum")
	}
}
