package langcapgen

import "testing"

func TestFingerprintEligibilityUsesMeasuredSymbolCounts(t *testing.T) {
	const pattern = `(?m)^\| (?P<emitted>[0-9,]+) \| (?P<eligible>[0-9,]+) \|$`
	counts, err := fingerprintEligibleSymbolsCoverage([]byte("| 25,766 | 17,099 |\n"), pattern)
	if err != nil {
		t.Fatal(err)
	}
	if counts.Measure != "fingerprint_eligible_symbols" || counts.Numerator != 17099 ||
		counts.Denominator != 25766 || counts.Share != float64(17099)/25766 {
		t.Fatalf("unexpected eligibility coverage %+v", counts)
	}

	for _, reading := range []string{"", "| 10 | 11 |", "| 10 | 0 |", "| 10 | 9 |\n| 10 | 9 |"} {
		if _, err := fingerprintEligibleSymbolsCoverage([]byte(reading), pattern); err == nil {
			t.Fatalf("accepted inconsistent or ambiguous eligibility counts %q", reading)
		}
	}
}
