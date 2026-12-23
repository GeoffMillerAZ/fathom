package iac_test

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
)

func importSchema(t *testing.T, schema string) (*iac.Catalog, string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.CreateHeader(&zip.FileHeader{Name: "w.json", Method: zip.Deflate, Modified: time.Date(2026, 10, 30, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(schema)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "schemas.zip")
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := iac.ImportCatalog(iac.ImportRequest{Dir: t.TempDir(), SchemaZip: p, Region: "us-east-1"})
	if err != nil {
		t.Fatal(err)
	}
	c, err := iac.OpenCatalog(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	return c, c.Versions()[0]
}

// Two catalogs that both carry replacement facts: a class that differs is a change, an equal class is not, and a
// side that states none reads unknown.
func TestDiffCatalogReplacement(t *testing.T) {
	const head = `{"typeName":"Example::Widget::Thing","additionalProperties":false,"properties":{
	  "Down":{"type":"string"},"Gained":{"type":"string"},"Lost":{"type":"string"},"Same":{"type":"string"},"Up":{"type":"string"}},`
	a, av := importSchema(t, head+`"createOnlyProperties":["/properties/Down","/properties/Lost","/properties/Same"],
	  "conditionalCreateOnlyProperties":["/properties/Up"]}`)
	b, bv := importSchema(t, head+`"createOnlyProperties":["/properties/Gained","/properties/Same","/properties/Up"],
	  "conditionalCreateOnlyProperties":["/properties/Down"]}`)
	d, err := iac.DiffCatalog(a, av, b, bv)
	if err != nil {
		t.Fatal(err)
	}
	type row struct{ path, change, from, to string }
	var got []row
	for _, r := range d.Attributes {
		if len(r.Changes) != 1 {
			t.Fatalf("%s: changes %v", r.Path, r.Changes)
		}
		got = append(got, row{r.Path, r.Changes[0], r.ReplacementFrom, r.ReplacementTo})
	}
	want := []row{
		{"Down", iac.ChangeReplacement, "replace", "conditional"},
		{"Gained", iac.ChangeReplacementUnknown, "unknown", "replace"},
		{"Lost", iac.ChangeReplacementUnknown, "replace", "unknown"},
		{"Up", iac.ChangeReplacement, "conditional", "replace"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("rows\n got %v\nwant %v", got, want)
	}
}
