package langcapgen

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// syntaxFixture publishes grades the way the generator's reading does: the
// table between its two marker lines is the one the receipts produce.
func syntaxFixture(t *testing.T, grades map[string][]string) (reading, receipt []byte) {
	t.Helper()
	aggregate := strings.Repeat("a", 64)
	var err error
	receipt, err = json.Marshal(syntaxGradeReceipt{SchemaVersion: 1, AggregateSHA256: aggregate, Dialects: grades})
	if err != nil {
		t.Fatal(err)
	}
	counts := make(map[string]syntaxCounts, len(grades))
	for dialect, batches := range grades {
		n, err := countSyntaxCases(batches)
		if err != nil {
			t.Fatal(err)
		}
		counts[dialect] = n
	}
	reading = fmt.Appendf(nil, "Per-case receipt SHA-256 `%s`\nCount receipt SHA-256 `%x`\n%s%s%s\nAfter.\n",
		aggregate, sha256.Sum256(receipt), syntaxTableBegin, renderSyntaxTable(counts), syntaxTableEnd)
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
			grades := strings.Repeat("oac", c.accepted-c.alarms) + strings.Repeat("oad", c.alarms) +
				strings.Repeat("mrd", c.covered) + strings.Repeat("mrc", c.rejected-c.covered) +
				strings.Repeat("muu", c.uncovered)
			reading, receipt := syntaxFixture(t, map[string][]string{"go": {grades}})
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

func TestSyntaxCheckAcceptedMutants(t *testing.T) {
	for _, tc := range []struct {
		name, mutant, want string
		originals          int
	}{
		{"one accepted mutant with an error", "mad", "partial", 200},
		{"accepted mutant without an error", "mac", "proven", 200},
		{"below original minimum", "mac", "partial", 199},
	} {
		t.Run(tc.name, func(t *testing.T) {
			grades := strings.Repeat("oac", tc.originals) + strings.Repeat("mrd", 500) + tc.mutant
			reading, receipt := syntaxFixture(t, map[string][]string{"go": {grades}})
			coverage, got, reason, err := resolveSyntaxCheck(reading, receipt, []string{"go"}, "Native parser.")
			if err != nil || got != tc.want {
				t.Fatalf("state = %q, err = %v, want %q", got, err, tc.want)
			}
			if coverage == nil || coverage.Numerator != 500 || coverage.Denominator != 500 {
				t.Fatalf("rejected-mutant detection changed: %+v", coverage)
			}
			if tc.mutant == "mad" && !strings.Contains(reason, "Accepted mutants with an error: 1.") {
				t.Fatalf("missing accepted-mutant reason: %s", reason)
			}
		})
	}
}

func TestRenderSyntaxTable(t *testing.T) {
	// The Python verifier test test_the_rendered_text_is_pinned_and_shared_with_the_generator pins the same literal.
	got := renderSyntaxTable(map[string]syntaxCounts{
		"go": {cases: 5, inapplicable: 1, accepted: 1, rejectedOriginals: 1, acceptedMutantErrors: 1, rejected: 1, reported: 1},
		"c":  {cases: 1, uncovered: 1},
	})
	want := "Replay population: 6 cases, 5 applicable, 1 with no edit site, 1 accepted originals, " +
		"1 rejected originals, 1 rejected mutants.\n\n" +
		"| Dialect | Accepted originals | False alarms | Accepted mutants with an error | Raw detected / rejected mutants | Uncovered | State |\n" +
		"|---|---:|---:|---:|---:|---:|---|\n" +
		"| c | 0 | 0 | 0 | 0 / 0 | 1 | unmeasured |\n" +
		"| go | 1 | 0 | 1 | 1 / 1 | 0 | partial |\n"
	if got != want {
		t.Fatalf("rendered table:\n%s\nwant:\n%s", got, want)
	}
}

// F160-R3(C): nothing reads a count out of the reading. The generator renders the
// whole table from the receipts and compares it byte for byte with the text
// between the two marker lines.
func TestSyntaxCheckRefusesPublishedCountTampering(t *testing.T) {
	reading, receipt := syntaxFixture(t, map[string][]string{"go": {"oacmadmrdorc---"}, "c": {"ouu"}})
	c, _, _, err := resolveSyntaxCheck(reading, receipt, []string{"go"}, "Native parser.")
	if err != nil || c.Numerator != 1 || c.Denominator != 1 {
		t.Fatalf("intact receipt did not yield coverage: %+v, %v", c, err)
	}
	row := "| go | 1 | 0 | 1 | 1 / 1 | 0 | partial |"
	text := string(reading)
	for label, corrupt := range map[string]string{
		"changed digit":                         strings.Replace(text, "1 / 1", "0 / 1", 1),
		"changed digit in the population":       strings.Replace(text, "5 applicable", "6 applicable", 1),
		"removed row":                           strings.Replace(text, row+"\n", "", 1),
		"appended row, no leading pipe, inside": strings.Replace(text, syntaxTableEnd, row[1:]+"\n"+syntaxTableEnd, 1),
		"appended row, no leading pipe, past":   strings.Replace(text, syntaxTableEnd+"\n", syntaxTableEnd+"\n"+row[1:]+"\n", 1),
		"appended row with its pipe, past":      strings.Replace(text, syntaxTableEnd+"\n", syntaxTableEnd+"\n"+row+"\n", 1),
		"duplicated row":                        strings.Replace(text, row+"\n", row+"\n"+row+"\n", 1),
		"CRLF on the go row only":               strings.Replace(text, row+"\n", row+"\r\n", 1),
		"second table":                          text + row + "\n",
		"second population line":                text + "Replay population: 0 cases.\n",
		"indented population line past":         text + "  Replay population: 0 cases.\n",
		"blank line before the table":           strings.Replace(text, syntaxTableBegin, syntaxTableBegin+"\n", 1),
		"blank line after the table":            strings.Replace(text, syntaxTableEnd, "\n"+syntaxTableEnd, 1),
		"edited state":                          strings.Replace(text, "| partial |", "| proven |", 1),
		"no markers":                            strings.ReplaceAll(strings.ReplaceAll(text, syntaxTableBegin, ""), syntaxTableEnd, ""),
		"second begin marker":                   strings.Replace(text, "After.", syntaxTableBegin+"After.", 1),
		"stray marker mention":                  strings.Replace(text, "After.", "After lx3-syntax-table.", 1),
	} {
		_, _, _, err := resolveSyntaxCheck([]byte(corrupt), receipt, []string{"go"}, "Native parser.")
		if err == nil || !strings.Contains(err.Error(), "published syntax table") {
			t.Errorf("%s: accepted a changed reading: %v", label, err)
		}
	}
	// A valid count symbol does not make a tampered receipt publishable.
	modified := []byte(strings.Replace(string(receipt), "mrd", "mrc", 1))
	if _, _, _, err := resolveSyntaxCheck(reading, modified, []string{"go"}, ""); err == nil {
		t.Fatal("accepted a modified count receipt")
	}
}

func TestSyntaxCheckWaitsForLaterPopulation(t *testing.T) {
	grades := strings.Repeat("oac", 200) + strings.Repeat("mrd", 450) +
		strings.Repeat("mrc", 50) + "mac"
	batches := []string{grades}
	raw, err := countSyntaxCases(batches)
	if err != nil || raw.state() != "proven" {
		t.Fatalf("fixture must meet the raw proven bar: %+v, %v", raw, err)
	}

	reading, receipt := syntaxFixture(t, map[string][]string{"go": batches, "python": batches})
	for _, tc := range []struct{ dialect, state string }{{"go", "proven"}, {"python", "partial"}} {
		t.Run(tc.dialect, func(t *testing.T) {
			row := fmt.Sprintf("| %s | 200 | 0 | 0 | 450 / 500 | 0 | %s |", tc.dialect, tc.state)
			if !strings.Contains(string(reading), row+"\n") {
				t.Errorf("published table lacks %q:\n%s", row, reading)
			}
			coverage, state, reason, err := resolveSyntaxCheck(reading, receipt, []string{tc.dialect}, "Native parser.")
			if err != nil || state != tc.state {
				t.Errorf("capability state = %q, err = %v, want %q", state, err, tc.state)
			}
			if pending := strings.Contains(reason, "Waiting for a later population."); pending != (tc.dialect == "python") {
				t.Errorf("capability reason = %q", reason)
			}
			if coverage == nil || coverage.Numerator != 450 || coverage.Denominator != 500 {
				t.Errorf("capability changed the measured counts: %+v", coverage)
			}
		})
	}
}

func TestSyntaxLaterPopulationReceipt(t *testing.T) {
	for _, test := range []struct {
		name, dialect, override, mode string
		wantError                     bool
	}{
		{name: "bound Python", dialect: "python"},
		{name: "wrong dialect", dialect: "go", wantError: true},
		{name: "rehearsal", dialect: "python", mode: "rehearsal", wantError: true},
		{name: "wrong ledger", dialect: "python", override: strings.Repeat("9", 64), wantError: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			grades := map[string][]string{test.dialect: {"oacmrd"}}
			reading, old := syntaxFixture(t, grades)
			var compact map[string]any
			if err := json.Unmarshal(old, &compact); err != nil {
				t.Fatal(err)
			}
			compact["schema_version"] = 2
			seal := strings.Repeat("5", 64)
			mode := test.mode
			if mode == "" {
				mode = "later"
			}
			compact["population"] = map[string]string{
				"mode":                   mode,
				"preregistration_sha256": strings.Repeat("1", 64),
				"stock_sha256":           strings.Repeat("2", 64),
				"sources_sha256":         strings.Repeat("3", 64),
				"exercise_sha256":        strings.Repeat("4", 64),
				"patched_ledger_sha256":  seal,
			}
			next, err := json.Marshal(compact)
			if err != nil {
				t.Fatal(err)
			}
			reading = []byte(strings.ReplaceAll(string(reading), fmt.Sprintf("%x", sha256.Sum256(old)),
				fmt.Sprintf("%x", sha256.Sum256(next))))
			if test.override != "" {
				seal = test.override
			}
			reading = fmt.Appendf(reading, "Patched ledger SHA-256 `%s`\n", seal)
			_, err = syntaxGradeCounts(next, reading)
			if (err != nil) != test.wantError {
				t.Fatalf("syntaxGradeCounts error = %v, want error %t", err, test.wantError)
			}
		})
	}
}
