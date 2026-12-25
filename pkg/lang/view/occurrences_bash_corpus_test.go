package view

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"
)

// LP2-152: every name range of every file, against the rows that
// calibration/oracles/lang-library/lp2-152/native.py writes.
func TestBashOccurrencesAgreeWithShfmt(t *testing.T) {
	input := os.Getenv("FATHOM_LP2152_INPUT")
	if input == "" {
		t.Skip("FATHOM_LP2152_INPUT names no native rows")
	}
	file, err := os.Open(input)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	lines := bufio.NewScanner(file)
	lines.Buffer(nil, 1<<26)
	accepted, read, exact, names, missing, extra := 0, 0, 0, 0, 0, 0
	skipped := map[string]int{}
	for lines.Scan() {
		var row struct {
			Path     string   `json:"path"`
			Source   []byte   `json:"source"`
			Accepted bool     `json:"accepted"`
			Names    [][2]int `json:"names"`
		}
		if err := json.Unmarshal(lines.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		if !row.Accepted {
			continue
		}
		accepted++
		got, reason := scanBash(t.Context(), row.Source)
		if reason != "" {
			skipped[reason]++
			continue
		}
		read++
		names += len(row.Names)
		differ := false
		report := func(kind string, at [2]int) {
			differ = true
			line := 1
			for _, c := range row.Source[:at[0]] {
				if c == '\n' {
					line++
				}
			}
			if testing.Verbose() {
				fmt.Printf("%s %s:%d %q\n", kind, row.Path, line, row.Source[at[0]:at[1]])
			}
		}
		for _, at := range row.Names {
			if !slices.Contains(got.names, at) {
				missing++
				report("missing", at)
			}
		}
		for _, at := range got.names {
			if !slices.Contains(row.Names, at) && bashPlainName(row.Source[at[0]:at[1]]) {
				extra++
				report("extra", at)
			}
		}
		if !differ {
			exact++
		}
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	t.Logf("accepted %d read %d exact %d names %d missing %d extra %d skipped %v", accepted, read, exact, names, missing, extra, skipped)
	if read < 300 || missing+extra != 0 {
		t.Errorf("bar not met")
	}
}
