package langcapgen

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// The published syntax table sits between two marker lines. The text between
// them is the table the receipts produce, byte for byte, and nothing is read
// back out of it (F160-R3(C)).
const (
	syntaxTableBegin  = "<!-- lx3-syntax-table:begin -->\n"
	syntaxTableEnd    = "<!-- lx3-syntax-table:end -->"
	syntaxTableHeader = "| Dialect | Accepted originals | False alarms | Accepted mutants with an error | Raw detected / rejected mutants | Uncovered | State |"
	syntaxTableRule   = "|---|---:|---:|---:|---:|---:|---|"
)

type syntaxGradeReceipt struct {
	SchemaVersion   int                 `json:"schema_version"`
	AggregateSHA256 string              `json:"aggregate_sha256"`
	Dialects        map[string][]string `json:"dialects"`
	Population      map[string]string   `json:"population,omitempty"`
}

type syntaxCounts struct {
	cases, inapplicable, accepted, rejectedOriginals int
	falseAlarms, acceptedMutantErrors                int
	rejected, reported, uncovered                    int
}

func (n syntaxCounts) state() string {
	switch {
	case n.rejected == 0:
		return "unmeasured"
	case n.falseAlarms > n.accepted/100:
		return "ceiling"
	case n.acceptedMutantErrors == 0 && n.meetsProvenCoverage():
		return "proven"
	default:
		return "partial"
	}
}

// publishSyntaxCheck holds Python's proven claim until LX-3u accepts the
// later population. The raw grade and counts still describe the receipt.
func publishSyntaxCheck(dialect string, n syntaxCounts) (state, holdReason string) {
	state = n.state()
	if dialect == "python" {
		if state == "proven" {
			state = "partial"
		}
		holdReason = " Waiting for a later population."
	}
	if dialect == "gitlab-ci" && state == "proven" {
		state, holdReason = "partial", " Held at partial: the published reading predates the repair of two false alarms against libyaml."
	}
	return state, holdReason
}

// meetsProvenCoverage isolates the population, coverage and original-alarm
// conditions so the reason can name an accepted mutant that blocks proven.
func (n syntaxCounts) meetsProvenCoverage() bool {
	return n.accepted >= 200 && n.rejected >= 500 && n.falseAlarms == 0 && n.uncovered == 0 &&
		n.reported >= n.rejected-n.rejected/10
}

// Each applicable case records original or mutant, native acceptance,
// rejection or unknown, then a clear, diagnosed or unobserved raw read.
func countSyntaxCases(batches []string) (syntaxCounts, error) {
	var counts syntaxCounts
	for _, batch := range batches {
		if len(batch) == 0 || len(batch)%3 != 0 {
			return syntaxCounts{}, fmt.Errorf("invalid syntax receipt batch")
		}
		for i := 0; i < len(batch); i += 3 {
			kind, native, raw := batch[i], batch[i+1], batch[i+2]
			counts.cases++
			if batch[i:i+3] == "---" {
				counts.inapplicable++
				continue
			}
			if (kind != 'o' && kind != 'm') || (native != 'a' && native != 'r' && native != 'u') ||
				(raw != 'c' && raw != 'd' && raw != 'u') {
				return syntaxCounts{}, fmt.Errorf("invalid syntax receipt case")
			}
			if native == 'u' || raw == 'u' {
				counts.uncovered++
			}
			switch {
			case kind == 'o' && native == 'a':
				counts.accepted++
				if raw == 'd' {
					counts.falseAlarms++
				}
			case kind == 'o' && native == 'r':
				counts.rejectedOriginals++
			case kind == 'm' && native == 'a' && raw == 'd':
				counts.acceptedMutantErrors++
			case kind == 'm' && native == 'r':
				counts.rejected++
				if raw == 'd' {
					counts.reported++
				}
			}
		}
	}
	if counts.cases == 0 {
		return syntaxCounts{}, fmt.Errorf("empty syntax receipt cohort")
	}
	return counts, nil
}

func syntaxReadingDigest(reading []byte, label string) (string, error) {
	pattern := regexp.MustCompile(regexp.QuoteMeta(label) + " SHA-256 `([0-9a-f]{64})`")
	matches := pattern.FindAllSubmatch(reading, -1)
	if len(matches) != 1 {
		return "", fmt.Errorf("expected exactly one published %s digest", label)
	}
	return string(matches[0][1]), nil
}

// validateSyntaxPopulation keeps the historical receipts readable and
// requires a published ledger seal for the later Python-only population.
func validateSyntaxPopulation(grades syntaxGradeReceipt, reading []byte) error {
	switch grades.SchemaVersion {
	case 1:
		if grades.Population != nil {
			return fmt.Errorf("v1 syntax receipt has a population binding")
		}
		return nil
	case 2:
		if _, ok := grades.Dialects["python"]; !ok || len(grades.Dialects) != 1 {
			return fmt.Errorf("later syntax population must be Python alone")
		}
	default:
		return fmt.Errorf("unknown syntax receipt version %d", grades.SchemaVersion)
	}
	names := [...]string{"preregistration_sha256", "stock_sha256", "sources_sha256", "exercise_sha256", "patched_ledger_sha256"}
	if len(grades.Population) != len(names)+1 {
		return fmt.Errorf("incomplete later syntax population binding")
	}
	if grades.Population["mode"] != "later" {
		return fmt.Errorf("only the later population may be published")
	}
	hex := regexp.MustCompile("^[0-9a-f]{64}$")
	for _, name := range names {
		if !hex.MatchString(grades.Population[name]) {
			return fmt.Errorf("invalid later syntax population field %s", name)
		}
	}
	seal, err := syntaxReadingDigest(reading, "Patched ledger")
	if err != nil {
		return err
	}
	if seal != grades.Population["patched_ledger_sha256"] {
		return fmt.Errorf("published patched ledger differs from the later syntax population")
	}
	return nil
}

func syntaxGradeCounts(receipt, reading []byte) (map[string]syntaxCounts, error) {
	digest, err := syntaxReadingDigest(reading, "Count receipt")
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(receipt)) != digest {
		return nil, fmt.Errorf("syntax count receipt digest differs")
	}
	aggregate, err := syntaxReadingDigest(reading, "Per-case receipt")
	if err != nil {
		return nil, err
	}
	var grades syntaxGradeReceipt
	if err := json.Unmarshal(receipt, &grades); err != nil {
		return nil, err
	}
	if grades.AggregateSHA256 != aggregate || len(grades.Dialects) == 0 {
		return nil, fmt.Errorf("invalid syntax grade receipt or full-receipt digest")
	}
	if err := validateSyntaxPopulation(grades, reading); err != nil {
		return nil, err
	}
	counts := make(map[string]syntaxCounts, len(grades.Dialects))
	for dialect, batches := range grades.Dialects {
		n, err := countSyntaxCases(batches)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", dialect, err)
		}
		counts[dialect] = n
	}
	if err := verifySyntaxReading(reading, counts); err != nil {
		return nil, err
	}
	return counts, nil
}

// renderSyntaxTable is the whole published table from the receipt counts alone:
// the population line, a blank line, the header and rule, and one row per
// dialect in name order. The Python verifier renders the same text.
func renderSyntaxTable(counts map[string]syntaxCounts) string {
	var cases, noSite, accepted, rejectedOriginals, rejected int
	dialects := make([]string, 0, len(counts))
	for dialect, n := range counts {
		dialects = append(dialects, dialect)
		cases += n.cases
		noSite += n.inapplicable
		accepted += n.accepted
		rejectedOriginals += n.rejectedOriginals
		rejected += n.rejected
	}
	slices.Sort(dialects)
	var b strings.Builder
	fmt.Fprintf(&b, "Replay population: %d cases, %d applicable, %d with no edit site, "+
		"%d accepted originals, %d rejected originals, %d rejected mutants.\n\n%s\n%s\n",
		cases, cases-noSite, noSite, accepted, rejectedOriginals, rejected, syntaxTableHeader, syntaxTableRule)
	for _, dialect := range dialects {
		n := counts[dialect]
		state, _ := publishSyntaxCheck(dialect, n)
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %d / %d | %d | %s |\n",
			dialect, n.accepted, n.falseAlarms, n.acceptedMutantErrors, n.reported, n.rejected, n.uncovered, state)
	}
	return b.String()
}

// verifySyntaxReading compares the reading's text between its two marker lines
// with the table the receipts produce. Text that looks like a table row or a
// population line outside the markers fails too, so a row appended past the
// block, with or without its leading pipe, is not published.
func verifySyntaxReading(reading []byte, counts map[string]syntaxCounts) error {
	const refusal = "published syntax table"
	lines := strings.Split(string(reading), "\n")
	begin, end := -1, -1
	markers := 0
	for i, line := range lines {
		if strings.Contains(line, "lx3-syntax-table") {
			markers++
		}
		switch line {
		case strings.TrimSuffix(syntaxTableBegin, "\n"):
			if begin >= 0 {
				return fmt.Errorf("%s: expected one begin marker line", refusal)
			}
			begin = i
		case syntaxTableEnd:
			if end >= 0 {
				return fmt.Errorf("%s: expected one end marker line", refusal)
			}
			end = i
		}
	}
	if begin < 0 || end < 0 || begin >= end || markers != 2 {
		return fmt.Errorf("%s: expected one table between its two marker lines", refusal)
	}
	for i, line := range lines {
		if i >= begin && i <= end {
			continue
		}
		if strings.HasPrefix(strings.TrimLeft(line, " \t"), "|") || strings.Count(line, "|") >= 3 ||
			strings.HasPrefix(strings.TrimLeft(line, " \t"), "Replay population:") {
			return fmt.Errorf("%s: table text outside its marker lines", refusal)
		}
	}
	if got := strings.Join(lines[begin+1:end], "\n") + "\n"; got != renderSyntaxTable(counts) {
		return fmt.Errorf("%s differs from the table the receipts produce", refusal)
	}
	return nil
}

// Rejected mutants are the coverage population. The separate false-alarm
// and uncovered-case counts can make even full detection partial.
func resolveSyntaxCheck(reading, receipt []byte, dialects []string, reason string) (*coverage, string, string, error) {
	if len(dialects) != 1 {
		return nil, "", "", fmt.Errorf("syntax check requires one dialect")
	}
	counts, err := syntaxGradeCounts(receipt, reading)
	if err != nil {
		return nil, "", "", err
	}
	n, exists := counts[dialects[0]]
	if !exists || n.rejected == 0 {
		return nil, "", "", fmt.Errorf("measured syntax check needs native-rejected mutants")
	}
	state, holdReason := publishSyntaxCheck(dialects[0], n)
	reason += holdReason
	reason += fmt.Sprintf(" Native-accepted originals: %d, false alarms: %d. Uncovered cases: %d.", n.accepted, n.falseAlarms, n.uncovered)
	if state == "ceiling" {
		return nil, state, "grammar-false-alarms: " + reason, nil
	}
	if n.acceptedMutantErrors > 0 && n.meetsProvenCoverage() {
		reason += fmt.Sprintf(" Accepted mutants with an error: %d.", n.acceptedMutantErrors)
	}
	if n.accepted < 200 || n.rejected < 500 {
		reason += " Native sample below minimum (200 native-accepted originals and 500 native-rejected mutants)."
	}
	return &coverage{"syntax_check", n.reported, n.rejected, float64(n.reported) / float64(n.rejected), ""}, state, reason, nil
}
