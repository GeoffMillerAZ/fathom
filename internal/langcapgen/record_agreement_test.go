package langcapgen

import (
	"strings"
	"testing"
)

func TestRecordAgreementFilesEvidence(t *testing.T) {
	const reading = "docs/bench/readings/library-excellence/records.md"
	const pattern = `(?m)^records (?P<matched>[0-9]+) of (?P<selected>[0-9]+), rejects (?P<native_rejected>[0-9]+), outside (?P<outside_dispatch>[0-9]+)$`
	const valid = "records 75 of 86, rejects 2, outside 9"
	makeRule := func(capability string) rule {
		return rule{
			fact: fact{
				Name: capability, State: "partial", Reason: "Compared records.", Scope: "Pinned files.",
				Evidence: []citation{{Path: reading}},
			},
			Dialects: []string{"dockerfile"}, Reading: "record_agreement_files", CountMatch: pattern,
		}
	}
	source := func(text string) readSource {
		return func(string) ([]byte, error) { return []byte(text), nil }
	}
	for _, capability := range []string{"inputs", "links", "refline", "unresolved", "resources", "docspan"} {
		t.Run(capability, func(t *testing.T) {
			got, err := resolve(source(valid), makeRule(capability))
			if err != nil {
				t.Fatal(err)
			}
			c := got.Coverage
			if c == nil || c.Measure != "record_agreement_files" || c.Numerator != 75 || c.Denominator != 86 ||
				c.Share != float64(75)/86 || got.State != "partial" {
				t.Fatalf("coverage = %+v, state = %q", c, got.State)
			}
			for _, descriptor := range []string{"Uncompared files (11)", "2 native parser rejections", "9 outside dialect dispatch"} {
				if !strings.Contains(got.Reason, descriptor) {
					t.Errorf("reason %q does not disclose %q", got.Reason, descriptor)
				}
			}
		})
	}

	for _, capability := range []string{"deps", "span", "check", "read", "signature", "module"} {
		if _, err := resolve(source(valid), makeRule(capability)); err == nil {
			t.Errorf("record agreement was accepted for %s", capability)
		}
	}
	for _, text := range []string{
		"records 75 of 86, rejects 2, outside 10",
		"records 0 of 86, rejects 2, outside 9",
		"records 86 of 86, rejects 0, outside 0",
		valid + "\n" + valid,
	} {
		if _, err := resolve(source(text), makeRule("inputs")); err == nil {
			t.Errorf("invalid partial reading accepted: %q", text)
		}
	}
	proven := makeRule("inputs")
	proven.State = "proven"
	if _, err := resolve(source(valid), proven); err == nil {
		t.Error("proven cell accepted partial record agreement")
	}
	if _, err := resolve(source("records 86 of 86, rejects 0, outside 0"), proven); err != nil {
		t.Fatalf("complete record agreement refused: %v", err)
	}

	noReason := makeRule("inputs")
	noReason.Reason = ""
	if _, err := resolve(source(valid), noReason); err == nil {
		t.Error("generated exclusions replaced the required authored reason")
	}
	wrong := makeRule("inputs")
	wrong.CountMatch = strings.Replace(wrong.CountMatch, "outside_dispatch", "not_an_exclusion", 1)
	if _, err := resolve(source(valid), wrong); err == nil {
		t.Error("unnamed exclusion was accepted")
	}
}

// A8: the uncompared count is selected minus matched, not rejects plus
// outside dispatch; a row with no rejects and no outside dispatch still has
// selected files without exact agreement.
func TestRecordAgreementUncomparedCountIsSelectedMinusMatched(t *testing.T) {
	const pattern = `(?m)^\| X \| (?P<selected>[0-9]+) \| (?P<matched>[0-9]+) \| (?P<native_rejected>[0-9]+) \| (?P<outside_dispatch>[0-9]+) \|$`
	r := rule{
		fact: fact{
			Name: "refline", State: "partial", Reason: "Compared records.", Scope: "Pinned files.",
			Evidence: []citation{{Path: "docs/bench/readings/library-excellence/records.md"}},
		},
		Dialects: []string{"python"}, Reading: "record_agreement_files", CountMatch: pattern,
	}
	got, err := resolve(func(string) ([]byte, error) { return []byte("| X | 10 | 7 | 0 | 0 |"), nil }, r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Reason, "Uncompared files (3)") {
		t.Fatalf("reason %q does not state the 3 uncompared files", got.Reason)
	}
}
