package extractor

import (
	"slices"
	"strings"
	"testing"
)

func fieldTypes(res DocResult) []string {
	out := []string{}
	for _, f := range res.Facts {
		if name, ok := strings.CutPrefix(f.Key, idlFieldType); ok {
			out = append(out, f.Entity+" "+name+" "+f.Value)
		}
	}
	slices.Sort(out)
	return out
}

func TestIDLFieldTypeChangeIsReported(t *testing.T) {
	openapi, err := NewDocDialectExtractor("openapi")
	if err != nil {
		t.Fatal(err)
	}
	proto := `syntax = "proto2";
message M {
  optional string id = 1;
  repeated .a.B many = 2;
  map<string, int32> tags = 3;
  oneof pick { bytes raw = 4; }
  repeated group G = 5 {}
}
`
	yaml := `openapi: 3.1.0
info: {title: t, version: "1"}
components:
  schemas:
    A:
      properties:
        type: {type: string}
        when: {type: string, format: date-time, example: canary}
        odd: {type: string, format: canary, enum: [canary], default: canary}
        wide: {type: integer, format: int64}
        either: {type: [string, "null"]}
        bare: {type: [string, null]}
        list: {type: array, items: {$ref: "#/components/schemas/B"}}
        anys: {type: array, items: {}}
        ref: {$ref: "#/components/schemas/B"}
        link: {$ref: "https://h.invalid/x?canary=1"}
        all: {allOf: [{type: string}]}
        inline: {type: object, properties: {x: {type: string}}}
        dict: {type: object, additionalProperties: {type: string}}
        free: {type: object}
        word: {type: canary}
        none: {}
        loop: &l {type: array, items: *l}
`
	for _, c := range []struct {
		file, src string
		extract   func(string, string, []byte) (DocResult, error)
		want      []string
	}{
		{"a.proto", proto, NewProtoExtractor().ExtractDoorDoc, []string{
			"M g repeated group", "M id string", "M many repeated unresolved .a.B", "M raw bytes", "M tags map<string,int32>"}},
		{"a.yaml", yaml, openapi.ExtractDoc, []string{
			"A all unknown", "A anys array<unknown>", "A bare null|string", "A dict unknown", "A either null|string",
			"A free object", "A inline unknown", "A link unknown", "A list array<#B>", "A none unknown",
			"A odd string", "A ref #B", "A type string", "A when string:date-time", "A wide integer:int64",
			"A word unknown"}},
	} {
		res, err := c.extract("s", c.file, []byte(c.src))
		if err != nil {
			t.Fatal(err)
		}
		got := fieldTypes(res)
		// The circular alias ends in unknown at the depth bound.
		got = slices.DeleteFunc(got, func(s string) bool {
			return strings.HasPrefix(s, "A loop ") && strings.Contains(s, "<unknown>")
		})
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.file, got, c.want)
		}
	}
}
