package export_test

import (
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/export"
)

const compatOld = `{"type":"object","x-tier":"provisional",
"properties":{"a":{"type":"string"},"b":{"$ref":"#/$defs/B"},"c":{"oneOf":[{"const":"x"},{"const":"y"}]}},
"$defs":{"B":{"type":"object","properties":{"k":{"enum":["p","q"]},"next":{"$ref":"#/$defs/B"}}}}}`

func compatFS(doc string) fstest.MapFS {
	return fstest.MapFS{"s.schema.json": {Data: []byte(doc)}}
}

func TestCompareSchemas(t *testing.T) {
	for _, tc := range []struct {
		name, old, new string
		want           []export.SchemaBreak
	}{
		{"equal", compatOld, compatOld, []export.SchemaBreak{}},
		{"grown", `{"properties":{"a":{"enum":[1]}}}`, `{"properties":{"a":{"enum":[2,1]},"z":{}}}`, []export.SchemaBreak{}},
		{"removed key", `{"properties":{"a":{},"b":{}}}`, `{"properties":{"a":{}}}`,
			[]export.SchemaBreak{{"s", "#/properties/b", "removed-key"}}},
		{"retyped key", `{"properties":{"a":{"type":"string"}}}`, `{"properties":{"a":{"type":"integer"}}}`,
			[]export.SchemaBreak{{"s", "#/properties/a", "retyped"}}},
		{"removed enum member through a recursive ref", compatOld,
			`{"type":"object","properties":{"a":{"type":"string"},"b":{"$ref":"#/$defs/C"},"c":{"enum":["x","y"],"type":"string"}},
			"$defs":{"C":{"type":"object","properties":{"k":{"enum":["p"]},"next":{"$ref":"#/$defs/C"}}}}}`,
			[]export.SchemaBreak{{"s", "#/$defs/B/properties/k", "shrunk-closed-set"}}},
		{"removed closed branch", `{"oneOf":[{"const":"x"},{"const":"y"}]}`, `{"oneOf":[{"const":"x"}]}`,
			[]export.SchemaBreak{{"s", "#", "shrunk-closed-set"}}},
		{"second use inlined", `{"properties":{"x":{"$ref":"#/$defs/B"},"y":{"$ref":"#/$defs/B"}},"$defs":{"B":{"properties":{"k":{}}}}}`,
			`{"properties":{"x":{"properties":{"k":{}}},"y":{"properties":{}}}}`,
			[]export.SchemaBreak{{"s", "#/$defs/B/properties/k", "removed-key"}}},
		{"key beside a second ref", `{"properties":{"x":{"$ref":"#/$defs/B"},"y":{"$ref":"#/$defs/B","properties":{"e":{}}}},"$defs":{"B":{"type":"object"}}}`,
			`{"properties":{"x":{"$ref":"#/$defs/B"},"y":{"$ref":"#/$defs/B"}},"$defs":{"B":{"type":"object"}}}`,
			[]export.SchemaBreak{{"s", "#/properties/y/properties/e", "removed-key"}}},
		{"recursion through items", `{"$ref":"#/$defs/L","$defs":{"L":{"items":{"$ref":"#/$defs/L"}}}}`,
			`{"items":{}}`, []export.SchemaBreak{{"s", "#/$defs/L", "retyped"}}},
	} {
		got, err := export.CompareSchemas(compatFS(tc.old), compatFS(tc.new))
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %+v err %v, want %+v", tc.name, got, err, tc.want)
		}
	}
}

func TestCompareSchemasMissingFileBreaks(t *testing.T) {
	got, err := export.CompareSchemas(compatFS(`{}`), fstest.MapFS{})
	want := []export.SchemaBreak{{"s", "#", "removed-schema"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v err %v, want %+v", got, err, want)
	}
}

func TestCompareSchemasUnreadFails(t *testing.T) {
	ok := compatFS(`{}`)
	for name, pair := range map[string][2]fstest.MapFS{
		"empty copy":     {{}, ok},
		"unparsed copy":  {compatFS(`{`), ok},
		"unparsed now":   {ok, compatFS(`{`)},
		"trailing bytes": {compatFS(`{} {}`), ok},
		"dangling ref":   {compatFS(`{"$ref":"#/$defs/no"}`), ok},
		"outside ref":    {ok, compatFS(`{"$ref":"other.json"}`)},
	} {
		if got, err := export.CompareSchemas(pair[0], pair[1]); err == nil {
			t.Errorf("%s: passed with %+v", name, got)
		}
	}
}
