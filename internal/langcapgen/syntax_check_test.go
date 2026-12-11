package langcapgen

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func syntaxFixture(t *testing.T, grades map[string][]string, rows []string, population string) (reading, receipt []byte) {
	t.Helper()
	aggregate := strings.Repeat("a", 64)
	var err error
	receipt, err = json.Marshal(syntaxGradeReceipt{SchemaVersion: 1, AggregateSHA256: aggregate, Dialects: grades})
	if err != nil {
		t.Fatal(err)
	}
	reading = fmt.Appendf(nil, "Per-case receipt SHA-256 `%s`\nCount receipt SHA-256 `%x`\n%s\n%s\n|---|---|---|---|---|---|---|\n%s\n",
		aggregate, sha256.Sum256(receipt), population, syntaxTableHeader, strings.Join(rows, "\n"))
	return reading, receipt
}

func TestSyntaxCheckReading(t *testing.T) {
	const readingPath = "docs/bench/readings/check.md"
	candidate := rule{
		fact:     fact{Name: "check", Scope: "pinned paths", Reason: "Native parser.", Evidence: []citation{{Path: readingPath}}},
		Dialects: []string{"go"}, Reading: "syntax_check",
	}
	for _, c := range []struct {
		name, state                         string
		accepted, alarms, rejected, covered int
		uncovered                           int
	}{
		{"threshold", "proven", 200, 0, 500, 450, 0},
		{"below accepted minimum", "partial", 199, 0, 500, 500, 0},
		{"below rejected minimum", "partial", 200, 0, 499, 499, 0},
		{"below detection rate", "partial", 200, 0, 501, 450, 0},
		{"short", "partial", 2, 0, 9, 8, 0},
		{"zero", "partial", 2, 0, 9, 0, 0},
		{"false alarm at one percent", "partial", 200, 2, 500, 500, 0},
		{"false alarm above one percent", "ceiling", 200, 3, 500, 500, 0},
		{"omitted cases", "partial", 2, 0, 9, 9, 1},
		{"no original", "partial", 0, 0, 9, 9, 0},
		{"no denominator", "unmeasured", 2, 0, 0, 0, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := candidate
			if c.state == "ceiling" {
				r.DecidingInput = "Pinned grammar that accepts these constructs."
			}
			total := c.accepted + c.rejected + c.uncovered
			grades := strings.Repeat("oac", c.accepted-c.alarms) + strings.Repeat("oad", c.alarms) +
				strings.Repeat("mrd", c.covered) + strings.Repeat("mrc", c.rejected-c.covered) +
				strings.Repeat("muu", c.uncovered)
			population := fmt.Sprintf("Replay population: %d cases, %d applicable, 0 with no edit site, "+
				"%d accepted originals, 0 rejected originals, %d rejected mutants.", total, total, c.accepted, c.rejected)
			rows := []string{fmt.Sprintf("| go | Native | %d | %d | %d / %d | %d | %s |",
				c.accepted, c.alarms, c.covered, c.rejected, c.uncovered, c.state)}
			reading, receipt := syntaxFixture(t, map[string][]string{"go": {grades}}, rows, population)
			load := func(path string) ([]byte, error) {
				if path == readingPath {
					return reading, nil
				}
				if path == "docs/bench/readings/check-cases.json" {
					return receipt, nil
				}
				return nil, fmt.Errorf("unexpected read %q", path)
			}
			f, err := resolve(load, r)
			if c.state == "unmeasured" {
				if err == nil || !strings.Contains(err.Error(), "needs native-rejected mutants") {
					t.Fatalf("empty native denominator: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if c.state == "ceiling" {
				if f.State != c.state || f.Coverage != nil || !strings.HasPrefix(f.Reason, "grammar-false-alarms:") {
					t.Fatalf("unexpected withhold state: %+v", f)
				}
				r.DecidingInput = ""
				if _, err := resolve(load, r); err == nil || !strings.Contains(err.Error(), "ceiling needs a deciding input") {
					t.Fatalf("missing deciding input accepted: %v", err)
				}
				return
			}
			if strings.HasSuffix(c.name, " minimum") && !strings.Contains(f.Reason, "sample below minimum") {
				t.Fatalf("undersized replay omitted its population reason: %+v", f)
			}
			if f.State != c.state || f.Coverage == nil || f.Coverage.Measure != "syntax_check" ||
				f.Coverage.Numerator != c.covered || f.Coverage.Denominator != c.rejected ||
				!strings.Contains(f.Reason, "false alarms:") {
				t.Fatalf("unexpected check coverage: %+v, %+v", f, f.Coverage)
			}
		})
	}
}

func TestSyntaxCheckRefusesPublishedCountTampering(t *testing.T) {
	population := "Replay population: 5 cases, 4 applicable, 1 with no edit site, 1 accepted originals, 1 rejected originals, 1 rejected mutants."
	original := "| go | Native | 1 | 0 | 1 / 1 | 0 | partial |"
	unmeasured := "| c | Unavailable | 0 | 0 | 0 / 0 | 1 | unmeasured |"
	reading, receipt := syntaxFixture(t, map[string][]string{"go": {"oacmrdorc---"}, "c": {"ouu"}},
		[]string{original, unmeasured}, population)
	c, _, _, err := resolveSyntaxCheck(reading, receipt, []string{"go"}, "Native parser.")
	if err != nil || c.Numerator != 1 || c.Denominator != 1 {
		t.Fatalf("intact receipt did not yield coverage: %+v, %v", c, err)
	}
	for _, patch := range [][2]string{
		{"1 / 1", "0 / 1"}, {"| 1 | unmeasured |", "| 0 | unmeasured |"},
		{"4 applicable", "5 applicable"}, {original, original + "\n" + original},
	} {
		corrupt := []byte(strings.Replace(string(reading), patch[0], patch[1], 1))
		_, _, _, err := resolveSyntaxCheck(corrupt, receipt, []string{"go"}, "Native parser.")
		if err == nil || !strings.Contains(err.Error(), "published") {
			t.Errorf("accepted changed reading %q: %v", patch[1], err)
		}
	}
	// A valid count symbol does not make a tampered receipt publishable.
	modified := []byte(strings.Replace(string(receipt), "mrd", "mrc", 1))
	if _, _, _, err := resolveSyntaxCheck(reading, modified, []string{"go"}, ""); err == nil {
		t.Fatal("accepted a modified count receipt")
	}
}
