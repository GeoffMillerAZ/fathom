package export_test

import (
	"compress/gzip"
	"encoding/json"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/export"
)

type nativePair struct {
	Package string `json:"package"`
	File    string `json:"file"`
}

// TestImportEvidenceAgreesWithNativeListings groups the recorded import rows and compares each package and file
// pair with the pairs the native tools gave for the same files.
func TestImportEvidenceAgreesWithNativeListings(t *testing.T) {
	f, err := os.Open("../../../calibration/oracles/lang-library/lp2-65b/record.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var subjects []struct {
		Subject   string   `json:"subject"`
		Ecosystem string   `json:"ecosystem"`
		Read      []string `json:"read"`
		Rows      []struct {
			Path string `json:"path"`
			Line int    `json:"line"`
			URL  string `json:"url"`
		} `json:"rows"`
		Native []nativePair `json:"native"`
	}
	if err := json.NewDecoder(zr).Decode(&subjects); err != nil {
		t.Fatal(err)
	}
	agreed, native := map[string]int{}, map[string]int{}
	for _, s := range subjects {
		rows := make([]export.Import, 0, len(s.Rows))
		for _, r := range s.Rows {
			rows = append(rows, export.Import{Path: r.Path, Line: r.Line, URL: r.URL})
		}
		listed := map[nativePair]bool{}
		for _, p := range s.Native {
			listed[p] = true
		}
		native[s.Ecosystem] += len(listed)
		graded := map[nativePair]bool{}
		for _, c := range export.BuildCycloneDX(export.Input{Imports: rows}).Components {
			_, rest, _ := strings.Cut(c.PURL, "/")
			name, version, _ := strings.Cut(rest, "@")
			name, _ = url.PathUnescape(name)
			version, _ = url.PathUnescape(version)
			for _, o := range c.Evidence.Occurrences {
				if _, read := slices.BinarySearch(s.Read, o.Location); read {
					graded[nativePair{name + "@" + version, o.Location}] = true
				}
			}
		}
		for p := range graded {
			if !listed[p] {
				t.Errorf("%s: %s at %s is not in the native listing", s.Subject, p.Package, p.File)
				continue
			}
			agreed[s.Ecosystem]++
		}
	}
	for _, ecosystem := range []string{"go", "npm"} {
		if agreed[ecosystem] < 50 {
			t.Errorf("%s: %d agreed pairs, want at least 50", ecosystem, agreed[ecosystem])
		}
		t.Logf("%s: precision 1.000 on %d pairs, recall %d of %d", ecosystem, agreed[ecosystem], agreed[ecosystem], native[ecosystem])
	}
}
