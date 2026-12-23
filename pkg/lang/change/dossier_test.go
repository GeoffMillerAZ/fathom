package change

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
)

type dossierDoc struct {
	Sections []struct {
		Name     string          `json:"name"`
		Coverage coverage.Record `json:"coverage"`
		Unknown  string          `json:"unknown"`
		Read     []string        `json:"read"`
		Skipped  []struct {
			Path, Reason string
		} `json:"skipped"`
		NotApplicable []string        `json:"not_applicable"`
		Report        json.RawMessage `json:"report"`
	} `json:"sections"`
}

func composed(t *testing.T, files []DossierFile, inputs ...DossierInput) (dossierDoc, []byte) {
	t.Helper()
	out, err := ComposeDossier(json.RawMessage(`{"h":1}`), files, inputs)
	if err != nil {
		t.Fatal(err)
	}
	var doc dossierDoc
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return doc, out
}

func TestDossierAccountsForEveryTrackedFile(t *testing.T) {
	files := []DossierFile{{Path: "c"}, {Path: "a"}, {Path: "link", Skip: "symlink"}, {Path: "b"}, {Path: "d/e"}}
	report := []byte("{\n  \"x\": \"<\"\n}\n")
	doc, out := composed(t, files,
		DossierInput{Name: "one", Report: report,
			Skipped: map[string]string{"a": "binary", "untracked": "binary", "link": "other"}, NotApplicable: map[string]bool{"a": true, "b": true}},
		DossierInput{Name: "two", Unknown: "reader-failed"},
	)
	if !strings.Contains(string(out), strings.TrimSuffix(string(report), "\n")) {
		t.Errorf("report bytes changed: %s", out)
	}
	for _, s := range doc.Sections {
		got := append(slices.Clone(s.Read), s.NotApplicable...)
		for _, skip := range s.Skipped {
			got = append(got, skip.Path)
		}
		slices.Sort(got)
		if want := []string{"a", "b", "c", "d/e", "link"}; !slices.Equal(got, want) {
			t.Errorf("%s counts %v, want %v", s.Name, got, want)
		}
	}
	one, two := doc.Sections[0], doc.Sections[1]
	if !slices.Equal(one.Read, []string{"c", "d/e"}) || !slices.Equal(one.NotApplicable, []string{"b"}) || one.Skipped[1].Reason != "symlink" {
		t.Errorf("section one: %+v", one)
	}
	if two.Unknown != "reader-failed" || string(two.Report) != "null" || two.Coverage.State != coverage.Unvouched || len(two.Read) != 0 {
		t.Errorf("failed section: %+v", two)
	}
}

func TestComposeDossierCoverageIsTheMeet(t *testing.T) {
	record := func(c ...coverage.Code) coverage.Record {
		return coverage.Record{Scope: coverage.ScopeFile, Family: "import", State: coverage.Vouched, Grounds: c}
	}
	doc, _ := composed(t, []DossierFile{{Path: "a"}},
		DossierInput{Name: "whole", Report: []byte("{}")},
		DossierInput{Name: "part", Report: []byte("{}"), Coverage: []coverage.Record{record(), record(coverage.CodeSyntaxError)}},
		DossierInput{Name: "skip", Report: []byte("{}"), Skipped: map[string]string{"a": "binary"}},
	)
	for i, want := range []coverage.State{coverage.Vouched, coverage.Partial, coverage.Unvouched} {
		if got := doc.Sections[i].Coverage; got.State != want || got.Scope != coverage.ScopeTree {
			t.Errorf("section %d: %+v, want %s", i, got, want)
		}
	}
}

func TestComposeDossierRefusesAnOversizeOrInvalidSection(t *testing.T) {
	big := []byte(`"` + strings.Repeat("a", dossierSectionBytes) + `"`)
	doc, _ := composed(t, []DossierFile{{Path: "a"}},
		DossierInput{Name: "big", Report: big}, DossierInput{Name: "bad", Report: []byte("{")})
	if doc.Sections[0].Unknown != "section-byte-limit" || doc.Sections[1].Unknown != "report-not-json" {
		t.Errorf("unknowns: %q %q", doc.Sections[0].Unknown, doc.Sections[1].Unknown)
	}
}
