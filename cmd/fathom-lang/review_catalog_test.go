package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
)

// LP2-50e: review -catalog forecasts replacement. The type is invented.
func TestReviewCatalogGolden(t *testing.T) {
	dir := t.TempDir()
	var archive bytes.Buffer
	w := zip.NewWriter(&archive)
	entry, err := w.Create("example-test-thing.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte(`{"typeName":"Example::Test::Thing","properties":{"Name":{"type":"string"},"Size":{"type":"string"}},` +
		`"createOnlyProperties":["/properties/Name"]}`)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	writeReviewTree(t, dir, map[string]string{"schemas.zip": archive.String()})
	imported, err := iac.ImportCatalog(iac.ImportRequest{Dir: filepath.Join(dir, "catalogs"),
		SchemaZip: filepath.Join(dir, "schemas.zip"), Region: "us-east-1"})
	if err != nil {
		t.Fatal(err)
	}
	old, now := filepath.Join(dir, "old"), filepath.Join(dir, "new")
	for tree, value := range map[string]string{old: "a", now: "b"} {
		if err := os.MkdirAll(tree, 0o755); err != nil {
			t.Fatal(err)
		}
		writeReviewTree(t, tree, map[string]string{"t.yaml": "AWSTemplateFormatVersion: '2010-09-09'\nResources:\n  A:\n" +
			"    Type: Example::Test::Thing\n    Properties:\n      Name: " + value + "\n      Size: " + value + "\n"})
	}

	var out, errw bytes.Buffer
	if code := run(context.Background(), []string{"review", "-catalog", imported.Path, old, now}, nil, &out, &errw); code != 0 {
		t.Fatalf("exit %d: %s", code, errw.String())
	}
	schema, err := os.ReadFile(filepath.Join("schemas", "review.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := schemaChecker(t, "review", schema)(out.Bytes()); err != nil {
		t.Errorf("output does not match the schema: %v", err)
	}
	var doc struct {
		Hazards struct {
			Replacements json.RawMessage `json:"replacements"`
		} `json:"hazards"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	if err := json.Indent(&got, doc.Hazards.Replacements, "", "  "); err != nil {
		t.Fatal(err)
	}
	got.WriteByte('\n')
	checkGolden(t, "review-replacements.json", got.Bytes())

	if code := run(context.Background(), []string{"review", "-sarif", "-catalog", imported.Path, old, now}, nil, &out, &errw); code != 2 {
		t.Errorf("-sarif with -catalog: exit %d", code)
	}
}
