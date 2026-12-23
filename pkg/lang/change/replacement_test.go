package change_test

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/change"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// The resource type and its schema are invented.
const inventedSchema = `{"typeName": "Example::Test::Thing",
"properties": {"Name": {"type": "string"}, "Zone": {"type": "string"}, "Size": {"type": "string"},
 "Tags": {"type": "array", "items": {"type": "string"}},
 "Box": {"type": "object", "properties": {"Id": {"type": "string"}, "Note": {"type": "string"}}}},
"createOnlyProperties": ["/properties/Name", "/properties/Box/Id"],
"conditionalCreateOnlyProperties": ["/properties/Zone"]}`

func TestForecastReplacements(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "schemas.zip")
	file, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(file)
	entry, err := w.Create("example-test-thing.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte(inventedSchema)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	catalog := pinnedCatalog(t, archive)
	reader := hazardReader(t)

	template := func(id, typ, properties string) string {
		return "AWSTemplateFormatVersion: '2010-09-09'\nResources:\n  " + id + ":\n    Type: " + typ +
			"\n    Properties:\n" + properties
	}
	const thing = "Example::Test::Thing"
	one := func(line string) string { return template("A", thing, "      "+line+"\n") }
	lookup := func(mapped, env, size string) string {
		return "AWSTemplateFormatVersion: '2010-09-09'\nMappings:\n  M:\n    k:\n      v: " + mapped +
			"\nConditions:\n  C: !Equals [!Ref E, " + env + "]\nResources:\n  A:\n    Type: " + thing +
			"\n    Properties:\n      Name: !FindInMap [M, k, v]\n      Zone: !If [C, a, b]\n      Size: " + size + "\n"
	}
	long := func(mapped string) string {
		return "AWSTemplateFormatVersion: '2010-09-09'\nMappings:\n  M:\n    k:\n      v: " + mapped +
			"\nResources:\n  A:\n    Type: " + thing + "\n    Properties:\n      Name:\n        Fn::FindInMap: [M, k, v]\n"
	}
	// B reads A, C reads B, and D reads only a parameter.
	chain := func(name string) string {
		return template("A", thing, "      Name: "+name+"\n") +
			"  B:\n    Type: " + thing + "\n    Properties:\n      Size: !Ref A\n" +
			"  C:\n    Type: " + thing + "\n    Properties:\n      Zone: !GetAtt B.Arn\n" +
			"  D:\n    Type: " + thing + "\n    Properties:\n      Size: !Ref P\n"
	}
	for _, c := range []struct {
		name, old, new string
		bare           bool // no catalog
		want           []string
	}{
		{name: "create-only", old: one("Name: a"), new: one("Name: b"), want: []string{"A Name replaces createOnlyProperties "}},
		{name: "conditional", old: one("Zone: a"), new: one("Zone: b"), want: []string{"A Zone may-replace conditionalCreateOnlyProperties "}},
		{name: "neither list", old: one("Size: a"), new: one("Size: b"), want: []string{"A Size in-place properties "}},
		{name: "added", old: one("Size: a"), new: one("Size: a\n      Name: b"), want: []string{"A Name replaces createOnlyProperties "}},
		{name: "removed", old: one("Size: a\n      Name: b"), new: one("Size: a"), want: []string{"A Name replaces createOnlyProperties "}},
		{name: "nested", old: one("Box: {Id: a}"), new: one("Box: {Id: b}"), want: []string{"A Box replaces createOnlyProperties "}},
		{name: "intrinsic", old: one("Name: a"), new: one("Name: !Ref P"), want: []string{"A Name unknown  intrinsic"}},
		{name: "list order", old: one("Tags: [a, b]"), new: one("Tags: [b, a]"), want: []string{"A Tags unknown  order-changed"}},
		{name: "no catalog", old: one("Size: a"), new: one("Size: b"), bare: true, want: []string{"A Size unknown  no-catalog"}},
		{name: "property", old: one("Other: a"), new: one("Other: b"), want: []string{"A Other unknown  property-not-in-schema"}},
		{name: "type", old: template("A", "Example::Test::Gone", "      Size: a\n"),
			new: template("A", "Example::Test::Gone", "      Size: b\n"), want: []string{"A Size unknown  type-not-in-catalog"}},
		{name: "transform", old: template("A", "AWS::Serverless::Invented", "      Size: a\n"),
			new: template("A", "AWS::Serverless::Invented", "      Size: b\n"), want: []string{"A Size unknown  transform-type"}},
		{name: "carried over", old: chain("a"), new: chain("b"), want: []string{"A Name replaces createOnlyProperties ",
			"B Size unknown  referenced-replacement-not-read", "C Zone unknown  referenced-replacement-not-read"}},
		{name: "intrinsic text", old: one("Name: !Join ['\n\n        ', [a, !Ref P]]"), new: one("Name: !Join ['', [a, !Ref P]]"),
			want: []string{"A Name unknown  intrinsic-text-changed"}},
		// A value read through a mapping or a condition changes with the table, not with the property.
		{name: "mapping", old: lookup("a", "prod", "a"), new: lookup("b", "prod", "a"),
			want: []string{"A Name unknown  lookup-table-changed", "A Zone unknown  lookup-table-changed"}},
		{name: "condition", old: lookup("a", "prod", "a"), new: lookup("a", "dev", "a"),
			want: []string{"A Name unknown  lookup-table-changed", "A Zone unknown  lookup-table-changed"}},
		{name: "mapping block value", old: lookup("|\n        a\n        b", "prod", "a"), new: lookup("|\n        a\n        c", "prod", "a"),
			want: []string{"A Name unknown  lookup-table-changed", "A Zone unknown  lookup-table-changed"}},
		{name: "long form lookup", old: long("a"), new: long("b"), want: []string{"A Name unknown  lookup-table-changed"}},
		{name: "tables unchanged", old: lookup("a", "prod", "a"), new: lookup("a", "prod", "b"),
			want: []string{"A Size in-place properties "}},
		{name: "boolean spelling", old: one("Size: True"), new: one("Size: true"), want: []string{"A Size unknown  spelling-only"}},
		{name: "boolean value", old: one("Size: True"), new: one("Size: false"), want: []string{"A Size in-place properties "}},
		{name: "quoted spelling", old: one("Size: 'True'"), new: one("Size: 'true'"), want: []string{"A Size in-place properties "}},
		{name: "logical id", old: one("Name: a"), new: template("B", thing, "      Name: a\n"), want: []string{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := view.ReviewInput{Delta: view.DeltaResult{Complete: true}, Files: []view.ReviewFile{{Path: "t.yaml",
				Old: templateRead(t, reader, "t.yaml", []byte(c.old)),
				New: templateRead(t, reader, "t.yaml", []byte(c.new))}}}
			h := change.ReadHazards(in, catalog)
			if c.bare {
				h = change.ReadHazards(in)
			}
			got := []string{}
			for _, r := range h.Replacements {
				got = append(got, fmt.Sprintf("%s %s %s %s %s", r.Resource, r.Property, r.Forecast, r.Field, r.Reason))
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}
