package langcapgen

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const syntaxTableHeader = "| Dialect | Native parser | Accepted originals | False alarms | Raw detected / rejected mutants | Uncovered | State |"

type syntaxGradeReceipt struct {
	SchemaVersion   int                 `json:"schema_version"`
	AggregateSHA256 string              `json:"aggregate_sha256"`
	Dialects        map[string][]string `json:"dialects"`
}

type syntaxCounts struct {
	cases, inapplicable, accepted, rejectedOriginals int
	falseAlarms, rejected, reported, uncovered       int
}

func (n syntaxCounts) state() string {
	switch {
	case n.rejected == 0:
		return "unmeasured"
	case n.falseAlarms > n.accepted/100:
		return "ceiling"
	case n.accepted >= 200 && n.rejected >= 500 && n.falseAlarms == 0 && n.uncovered == 0 &&
		n.reported >= n.rejected-n.rejected/10:
		return "proven"
	default:
		return "partial"
	}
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
	if grades.SchemaVersion != 1 || grades.AggregateSHA256 != aggregate || len(grades.Dialects) == 0 {
		return nil, fmt.Errorf("invalid syntax grade receipt or full-receipt digest")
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

func verifySyntaxReading(reading []byte, counts map[string]syntaxCounts) error {
	lines := strings.Split(string(reading), "\n")
	header := slices.Index(lines, syntaxTableHeader)
	if header < 0 || header+2 >= len(lines) || slices.Contains(lines[header+1:], syntaxTableHeader) {
		return fmt.Errorf("expected exactly one published syntax cell table")
	}
	seen := make(map[string]bool, len(counts))
	for _, line := range lines[header+2:] {
		if !strings.HasPrefix(line, "|") {
			break
		}
		columns := strings.Split(strings.Trim(line, "|"), "|")
		if len(columns) != 7 {
			return fmt.Errorf("invalid published syntax cell row")
		}
		for i := range columns {
			columns[i] = strings.TrimSpace(columns[i])
		}
		dialect := columns[0]
		n, exists := counts[dialect]
		expected := []string{fmt.Sprint(n.accepted), fmt.Sprint(n.falseAlarms),
			fmt.Sprintf("%d / %d", n.reported, n.rejected), fmt.Sprint(n.uncovered), n.state()}
		if !exists || seen[dialect] || !slices.Equal(columns[2:], expected) {
			return fmt.Errorf("%s: published syntax cell counts differ from the receipts", dialect)
		}
		seen[dialect] = true
	}
	if len(seen) != len(counts) {
		return fmt.Errorf("published syntax cell table omits receipt cohorts")
	}
	var cases, noSite, accepted, rejectedOriginals, rejected int
	for _, n := range counts {
		cases += n.cases
		noSite += n.inapplicable
		accepted += n.accepted
		rejectedOriginals += n.rejectedOriginals
		rejected += n.rejected
	}
	const populationPrefix = "Replay population: "
	want := populationPrefix + fmt.Sprintf("%d cases, %d applicable, %d with no edit site, "+
		"%d accepted originals, %d rejected originals, %d rejected mutants.",
		cases, cases-noSite, noSite, accepted, rejectedOriginals, rejected)
	var populations []string
	for _, line := range lines {
		if strings.HasPrefix(line, populationPrefix) {
			populations = append(populations, line)
		}
	}
	if !slices.Equal(populations, []string{want}) {
		return fmt.Errorf("published replay population differs from the receipts")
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
	state := n.state()
	reason += fmt.Sprintf(" Native-accepted originals: %d, false alarms: %d. Uncovered cases: %d.", n.accepted, n.falseAlarms, n.uncovered)
	if state == "ceiling" {
		return nil, state, "grammar-false-alarms: " + reason, nil
	}
	if n.accepted < 200 || n.rejected < 500 {
		reason += " Native sample below minimum (200 native-accepted originals and 500 native-rejected mutants)."
	}
	return &coverage{"syntax_check", n.reported, n.rejected, float64(n.reported) / float64(n.rejected), ""}, state, reason, nil
}
