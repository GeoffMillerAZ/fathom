package extractor

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// idlLines leaves out the declared field types. TestIDLFieldTypeChangeIsReported
// holds those.
func idlLines(facts []DocFact) []string {
	out := []string{}
	for _, f := range facts {
		if strings.HasPrefix(f.Key, idlFieldType) {
			continue
		}
		out = append(out, fmt.Sprintf("%d %s %s %s", f.Line, f.Entity, f.Key, f.Value))
	}
	return out
}

func TestProtoSurfaceFacts(t *testing.T) {
	src := `syntax = "proto2";
package p;
message Outer {
  required string a = 1;
  optional int32 b = 2 [default = 7];
  repeated Inner c = 3;
  map<string, Inner> d = 4;
  oneof pick { string e = 5; }
  message Inner { string f = 1 [features.field_presence = LEGACY_REQUIRED]; }
  enum Color { RED = 0; }
  optional group G = 6 { required int32 g = 1; }
}
extend Outer { optional int32 h = 100; }
service S {
  rpc Get (Outer) returns (Outer);
}
`
	got, err := NewProtoExtractor().ExtractDoorDoc("s", "a.proto", []byte(src))
	if err != nil || got.Incomplete != "" {
		t.Fatalf("err %v incomplete %q", err, got.Incomplete)
	}
	want := []string{
		"2  idl.package p",
		"3 Outer idl.type message",
		"4 Outer idl.field.a required",
		"5 Outer idl.field.b optional",
		"6 Outer idl.field.c optional",
		"7 Outer idl.field.d optional",
		"8 Outer idl.field.e optional",
		"9 Outer.Inner idl.type message",
		"9 Outer.Inner idl.field.f required",
		"10 Outer.Color idl.type enum",
		"11 Outer idl.field.g optional",
		"11 Outer.G idl.type message",
		"11 Outer.G idl.field.g required",
		"13 Outer idl.unread extension",
		"14 S idl.type service",
		"15 S.Get idl.operation declared",
	}
	if lines := idlLines(got.Facts); !reflect.DeepEqual(lines, want) {
		t.Fatalf("facts:\n%q\nwant:\n%q", lines, want)
	}
}

func TestOpenAPISurfaceFacts(t *testing.T) {
	x, err := NewDocDialectExtractor("openapi")
	if err != nil {
		t.Fatal(err)
	}
	src := `openapi: 3.0.0
info: {title: t, version: "1"}
paths:
  /a:
    get:
      responses:
        "200":
          content: {application/json: {schema: {type: object, properties: {x: {}}}}}
    post: {}
  /b:
    $ref: "other.yaml#/b"
components:
  schemas:
    A:
      required: [id]
      properties:
        id: {type: string, default: zz}
        inner: {type: object, properties: {y: {}}}
    B:
      allOf: [{$ref: "#/components/schemas/A"}]
      required: [n]
      properties:
        n: {}
        m: {}
    C:
      required: true
      properties:
        k: {}
    D: true
`
	got, err := x.ExtractDoc("s", "api.yaml", []byte(src))
	if err != nil || got.Incomplete != "" {
		t.Fatalf("err %v incomplete %q", err, got.Incomplete)
	}
	want := []string{
		"5 GET /a idl.operation declared",
		"5 GET /a idl.unread inline",
		"9 POST /a idl.operation declared",
		"10 /b idl.unread reference",
		"14 A idl.type schema",
		"17 A idl.field.id required",
		"18 A idl.field.inner optional",
		"18 A idl.unread nested",
		"19 B idl.type schema",
		"20 B idl.unread composition",
		"23 B idl.field.n required",
		"24 B idl.field.m unknown",
		"25 C idl.type schema",
		"26 C idl.unread form",
		"28 C idl.field.k unknown",
		"29 D idl.type schema",
		"29 D idl.unread form",
	}
	if lines := idlLines(got.Facts); !reflect.DeepEqual(lines, want) {
		t.Fatalf("facts:\n%q\nwant:\n%q", lines, want)
	}
}

// A presence default on the file or a message is not one protoc accepts, so
// the fields under it are unknown, never optional.
func TestProtoSurfaceInheritedPresence(t *testing.T) {
	for name, src := range map[string]string{
		"file": `edition = "2023";
option features.field_presence = LEGACY_REQUIRED;
message M {
  string a = 1;
}
`,
		"message": `edition = "2023";

message M {
  option features.field_presence = LEGACY_REQUIRED;
  string a = 1;
}
`,
	} {
		got, err := NewProtoExtractor().ExtractDoorDoc("s", "a.proto", []byte(src))
		if err != nil || got.Incomplete != "" {
			t.Fatalf("%s: err %v incomplete %q", name, err, got.Incomplete)
		}
		field := map[string]string{"file": "4", "message": "5"}[name]
		want := []string{"3 M idl.type message", "3 M idl.unread form", field + " M idl.field.a unknown"}
		if lines := idlLines(got.Facts); !reflect.DeepEqual(lines, want) {
			t.Fatalf("%s: facts %q, want %q", name, lines, want)
		}
	}
}
