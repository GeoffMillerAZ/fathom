package export_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/export"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestAddCryptoComponents(t *testing.T) {
	read := export.CryptoRead{
		Packages: []string{"crypto/rsa", "hashlib"},
		Sites: []export.CryptoSite{
			{Path: "b.go", Line: 4, Column: 2, Class: "literal", Algorithm: "rsa", KeySize: 2048},
			{Path: "a.go", Line: 9, Column: 20, Class: "literal", Algorithm: "sha256"},
			{Path: "a.go", Line: 9, Column: 2, Class: "literal", Algorithm: "sha256"},
			{Path: "a.go", Line: 9, Column: 2, Class: "literal", Algorithm: "sha256"},
			{Path: "a.go", Line: 3, Column: 1, Class: "literal", Algorithm: "rsa", KeySize: 4096},
			{Path: "a.go", Line: 5, Column: 1, Class: "computed", Algorithm: "rsa"},
			{Path: "c.py", Line: 1, Column: 1, Class: "computed"},
			{Path: "c.py", Line: 2, Column: 1, Class: "withheld"},
			{Path: "c.py", Line: 3, Column: 1, Class: "unresolved"},
			{Path: credentialLiteral + ".py", Line: 1, Column: 1, Class: "literal", Algorithm: "md5"},
		},
		Skipped: []export.CoverageStop{{Path: "d.go", Reason: "file-byte-limit"}},
	}
	bom := export.BuildCycloneDX(export.Input{Provenance: `{}`, Crypto: &read})

	got := map[string][]string{}
	for _, c := range bom.Components {
		if c.Type != "cryptographic-asset" || c.Crypto == nil || c.Crypto.AssetType != "algorithm" {
			t.Fatalf("component = %+v", c)
		}
		key := c.Name
		if p := c.Crypto.Algorithm; p != nil {
			key += "/" + p.ParameterSetIdentifier
		}
		for _, o := range c.Evidence.Occurrences {
			data, _ := json.Marshal(o)
			got[key] = append(got[key], string(data))
		}
	}
	want := map[string][]string{
		"rsa":      {`{"location":"a.go","line":5,"offset":1}`},
		"rsa/2048": {`{"location":"b.go","line":4,"offset":2}`},
		"rsa/4096": {`{"location":"a.go","line":3,"offset":1}`},
		"sha256":   {`{"location":"a.go","line":9,"offset":2}`, `{"location":"a.go","line":9,"offset":20}`},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("components = %v, want %v", got, want)
	}

	if bom.Compositions[0].Aggregate != "incomplete" {
		t.Fatalf("composition = %+v", bom.Compositions)
	}
	var props []string
	for _, p := range bom.Metadata.Properties {
		if strings.HasPrefix(p.Name, "fathom:crypto") || p.Name == "fathom:coverage-stop" {
			props = append(props, p.Name+" "+p.Value)
		}
	}
	wantProps := []string{
		`fathom:coverage-stop {"path":"d.go","reason":"crypto-file-byte-limit"}`,
		`fathom:crypto-packages ["crypto/rsa","hashlib"]`,
		`fathom:crypto-scope calls of the packages in fathom:crypto-packages only. Other cryptography is not read. ` +
			`No strength or quantum-safety verdict.`,
		`fathom:crypto-unknown {"reason":"algorithm-computed","count":1}`,
		`fathom:crypto-unknown {"reason":"algorithm-unresolved","count":1}`,
		`fathom:crypto-unknown {"reason":"algorithm-withheld","count":1}`,
		`fathom:crypto-unknown {"reason":"credential-shaped-evidence","count":1}`,
		`fathom:crypto-unknown {"reason":"key-size-computed","count":1}`,
	}
	if !reflect.DeepEqual(props, wantProps) {
		t.Fatalf("properties = %q, want %q", props, wantProps)
	}
	if last := bom.Metadata.Properties[len(bom.Metadata.Properties)-1].Name; last != "fathom:provenance" {
		t.Fatalf("last property = %s", last)
	}
	var out bytes.Buffer
	if err := export.WriteCycloneDX(&out, export.Input{Crypto: &read}); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out.Bytes(), []byte(credentialLiteral)) || bytes.Contains(out.Bytes(), []byte("SecurityLevel")) {
		t.Fatalf("output carries a credential shape or a verdict:\n%s", out.String())
	}
}

// cryptoRecord is calibration/oracles/lang-library/lp2-65d/record.json, written by run.py: the sites go/types,
// scip-python and ast find in the crypto fixtures, and the grade of each LP2-54f subject's document.
type cryptoRecord struct {
	FixtureSites []struct {
		Path      string `json:"path"`
		Line      int    `json:"line"`
		Column    int    `json:"column"`
		Algorithm string `json:"algorithm"`
		KeySize   int    `json:"key_size"`
	} `json:"fixture_sites"`
	Subjects []struct {
		Subject      string   `json:"subject"`
		NativeNamed  int      `json:"native_named"`
		Judged       int      `json:"judged"`
		Missing      int      `json:"missing"`
		Extra        int      `json:"extra"`
		Algorithms   []string `json:"algorithms"`
		SchemaErrors int      `json:"schema_errors"`
		RerunEqual   bool     `json:"rerun_equal"`
		PlainEqual   bool     `json:"plain_equal"`
	} `json:"subjects"`
}

// TestCryptoComponentsMatchNativeRecord holds the occurrences of the document to the native sites of the
// fixtures, and the recorded subject grades to the row's bar.
func TestCryptoComponentsMatchNativeRecord(t *testing.T) {
	raw, err := os.ReadFile("../../../calibration/oracles/lang-library/lp2-65d/record.json")
	if err != nil {
		t.Fatal(err)
	}
	var record cryptoRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}

	got, err := view.ReadCallKeys(context.Background(), os.DirFS("../view/testdata/crypto"), "crypto", view.TreeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	read := export.CryptoRead{Packages: got.Packages}
	for _, s := range got.Sites {
		read.Sites = append(read.Sites, export.CryptoSite{Path: s.Path, Line: int(s.Range.Line),
			Column: int(s.Range.Col), Class: s.Class, Algorithm: s.Algorithm, KeySize: s.KeySize})
	}
	bom := export.BuildCycloneDX(export.Input{Crypto: &read})
	var occurrences, native []string
	for _, c := range bom.Components {
		size := "0"
		if p := c.Crypto.Algorithm; p != nil {
			size = p.ParameterSetIdentifier
		}
		for _, o := range c.Evidence.Occurrences {
			occurrences = append(occurrences, fmt.Sprintf("%s:%d:%d %s %s", o.Location, o.Line, *o.Offset, c.Name, size))
		}
	}
	for _, s := range record.FixtureSites {
		if s.Algorithm != "" {
			native = append(native, fmt.Sprintf("%s:%d:%d %s %d", s.Path, s.Line, s.Column, s.Algorithm, s.KeySize))
		}
	}
	slices.Sort(occurrences)
	slices.Sort(native)
	if len(native) == 0 || !slices.Equal(occurrences, native) {
		t.Fatalf("occurrences = %q, native = %q", occurrences, native)
	}

	sites, algorithms := 0, map[string]bool{}
	for _, s := range record.Subjects {
		if s.Missing != 0 || s.Extra != 0 || s.SchemaErrors != 0 || !s.RerunEqual || !s.PlainEqual ||
			s.Judged != s.NativeNamed {
			t.Errorf("%s: %+v", s.Subject, s)
		}
		sites += s.Judged
		for _, a := range s.Algorithms {
			algorithms[a] = true
		}
	}
	if len(record.Subjects) != 4 || sites < 100 || len(algorithms) < 10 {
		t.Fatalf("%d subjects, %d sites, %d algorithms", len(record.Subjects), sites, len(algorithms))
	}
}
