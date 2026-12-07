package view_test

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type markdownDeltaInput struct {
	Path   string
	Source string
}

type markdownDeltaEndpoint struct {
	Signature string
	Line      int
	EndLine   int `json:"end_line"`
}

type markdownDeltaEntry struct {
	Kind     string
	Identity view.DeltaIdentity
	Before   *markdownDeltaEndpoint
	After    *markdownDeltaEndpoint
}

func TestMarkdownDeltaNativeDocuments(t *testing.T) {
	var cases []struct {
		Name          string
		Before, After markdownDeltaInput
		Want          struct {
			Path      string
			Partial   bool
			Entries   []markdownDeltaEntry
			Residuals []view.DeltaDocResidual
		}
		Regions map[string][]string
	}
	raw, err := os.ReadFile("testdata/delta/markdown_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	read := func(t *testing.T, input markdownDeltaInput) lang.Result {
		t.Helper()
		if input.Source == "" {
			return lang.Result{}
		}
		result, err := reader.Extract(t.Context(), lang.File{Path: input.Path, Src: []byte(input.Source)})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			before, after := read(t, tc.Before), read(t, tc.After)
			doc := view.Delta(tc.Want.Path, before, after, view.Sources{
				Before: []byte(tc.Before.Source), After: []byte(tc.After.Source),
			})
			if doc.Path != tc.Want.Path || doc.Partial != tc.Want.Partial || len(doc.Entries) != len(tc.Want.Entries) {
				t.Fatalf("delta header or entry count: %+v", doc)
			}
			for i, want := range tc.Want.Entries {
				actual := doc.Entries[i]
				endpoint := func(s *lang.Symbol) *markdownDeltaEndpoint {
					if s == nil {
						return nil
					}
					return &markdownDeltaEndpoint{s.Signature, s.Line, s.EndLine}
				}
				got := markdownDeltaEntry{actual.Kind, actual.Identity, endpoint(actual.Before), endpoint(actual.After)}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("entry %d: %+v, expected %+v", i, got, want)
				}
				var regions []string
				if actual.Kind == "changed" {
					if actual.Before.SignatureFingerprint != actual.After.SignatureFingerprint {
						regions = append(regions, "signature")
					}
					if actual.Before.BodyFingerprint != actual.After.BodyFingerprint {
						regions = append(regions, "body")
					}
				}
				if !reflect.DeepEqual(regions, tc.Regions[actual.Identity.Name]) {
					t.Errorf("changed regions %v, expected %v", regions, tc.Regions[actual.Identity.Name])
				}
			}
			if !reflect.DeepEqual(doc.Residuals, tc.Want.Residuals) {
				t.Errorf("residuals %+v, expected %+v", doc.Residuals, tc.Want.Residuals)
			}
		})
	}
}

func TestMarkdownDeltaMissingBodyRequiresSourceAttestation(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	src := []byte("# Section\nBody\n")
	result, err := reader.Extract(t.Context(), lang.File{Path: "sample.md", Src: src})
	if err != nil || len(result.Symbols) != 1 || result.Symbols[0].Node == nil {
		t.Fatalf("cannot prepare fixture: %+v, %v", result, err)
	}
	result.Symbols[0].BodyFingerprint = ""
	doc := view.Delta("sample.md", result, result, view.Sources{Before: src, After: src})
	want := []view.DeltaDocResidual{
		{Record: "<document>", Reason: "outside-exact-scope", Before: 1, After: 1},
		{Record: "symbol", Reason: "no-fingerprint", Before: 1, After: 1},
	}
	if len(doc.Entries) != 0 || !reflect.DeepEqual(doc.Residuals, want) {
		t.Fatalf("a missing body value needs written empty-body evidence: %+v", doc)
	}
}
