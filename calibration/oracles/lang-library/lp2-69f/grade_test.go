// Package lp2_69f grades the frozen LP2-69f record of the WASI reading offline.
package lp2_69f

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

type run struct {
	Code       int     `json:"code"`
	Stdout     string  `json:"stdout"`
	FilesEqual bool    `json:"files_equal"`
	Seconds    float64 `json:"seconds"`
}

// TestGradeWASI recounts the record against the bar of the row. The reading's verdict, lists and pins must be
// what the record says. It runs no host.
func TestGradeWASI(t *testing.T) {
	var rec struct {
		Module   string `json:"module_sha256"`
		Commands []struct {
			Verb     string         `json:"verb"`
			Goldens  []string       `json:"goldens"`
			Grammars []string       `json:"grammars"`
			Runs     map[string]run `json:"runs"`
		} `json:"commands"`
	}
	data, err := os.ReadFile("record.json")
	if err == nil {
		err = json.Unmarshal(data, &rec)
	}
	if err != nil {
		t.Fatal(err)
	}
	verbs, grammars, failed := map[string]bool{}, map[string]bool{}, map[string]bool{}
	differences := 0
	for _, c := range rec.Commands {
		if len(c.Goldens) == 0 {
			t.Fatalf("%s: a command that pins no golden", c.Verb)
		}
		verbs[c.Verb] = true
		for _, g := range c.Grammars {
			grammars[g] = true
		}
		native, ok := c.Runs["native"]
		if !ok {
			t.Fatalf("%v: no native run", c.Goldens)
		}
		for _, host := range []string{"node", "wasmtime"} {
			r, ok := c.Runs[host]
			if !ok {
				t.Fatalf("%v: no %s run", c.Goldens, host)
			}
			differs := r.Code != native.Code || r.Stdout != native.Stdout || !r.FilesEqual
			if differs {
				differences++
			}
			if differs || r.Seconds > 60 {
				failed[c.Verb] = true
			}
		}
	}
	if len(rec.Commands) < 40 || len(verbs) < 15 || len(grammars) < 10 {
		t.Errorf("the counts are short: %d commands, %d verbs, %d grammar dialects", len(rec.Commands), len(verbs), len(grammars))
	}
	verdict := "PASS"
	if len(failed) > 0 {
		verdict = "NO-GO"
	}
	text, err := os.ReadFile("../../../../docs/bench/readings/library-platform/lp2-69f-wasi.md")
	if err != nil {
		t.Fatal(err)
	}
	reading := string(text)
	if first, _, _ := strings.Cut(reading, "\n"); first != "LP2-69f verdict: "+verdict {
		t.Errorf("the reading says %q, the record says %s", first, verdict)
	}
	if !strings.Contains(reading, rec.Module) {
		t.Error("the reading does not pin the module digest of the record")
	}
	names := make([]string, 0, len(failed))
	for v := range failed {
		names = append(names, "`"+v+"`")
	}
	slices.Sort(names)
	if want := "Verbs that failed: " + strings.Join(names, ", ") + "."; !strings.Contains(reading, want) {
		t.Errorf("the reading does not hold %q", want)
	}
	t.Logf("%s: %d commands, %d verbs, %d grammar dialects, %d differing host runs", verdict, len(rec.Commands), len(verbs), len(grammars), differences)
}
