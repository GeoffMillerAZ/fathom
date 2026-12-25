package extractor

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func openAPILines(t *testing.T, src string) []string {
	t.Helper()
	x, err := NewDocDialectExtractor("openapi")
	if err != nil {
		t.Fatal(err)
	}
	got, err := x.ExtractDoc("s", "openapi.yaml", []byte(src))
	if err != nil || got.Incomplete != "" {
		t.Fatalf("err %v incomplete %q", err, got.Incomplete)
	}
	lines := []string{}
	for _, f := range got.Facts {
		if strings.HasPrefix(f.Key, idlFieldType) {
			continue
		}
		lines = append(lines, f.Entity+" "+f.Key+" "+f.Value)
	}
	slices.Sort(lines)
	return lines
}

// A reference that is not followed, or a shape that is not read, is unread on
// its owner and never a field, type or operation.
func TestOpenAPISurfaceUnreadShapes(t *testing.T) {
	for name, c := range map[string]struct {
		body string
		want []string
	}{
		"properties ref": {"components:\n  schemas:\n    A:\n      properties: {$ref: x.yaml}\n",
			[]string{"A idl.type schema", "A idl.unread reference"}},
		"property named ref": {"components:\n  schemas:\n    A:\n      properties:\n        $ref: {type: string}\n",
			[]string{"A idl.field.$ref optional", "A idl.type schema"}},
		"properties form": {"components:\n  schemas:\n    A:\n      properties: [a]\n",
			[]string{"A idl.type schema", "A idl.unread form"}},
		"schemas ref": {"components:\n  schemas: {$ref: x.yaml}\n",
			[]string{"components.schemas idl.unread reference"}},
		"definitions ref": {"definitions: {$ref: x.yaml}\n",
			[]string{"definitions idl.unread reference"}},
		"components ref": {"components: {$ref: x.yaml}\n",
			[]string{"components idl.unread reference"}},
		"paths ref": {"paths: {$ref: x.yaml}\n",
			[]string{"paths idl.unread reference"}},
		"webhooks form": {"webhooks: [a]\n",
			[]string{"webhooks idl.unread form"}},
		"callbacks": {"paths:\n  /a:\n    get:\n      callbacks:\n        done:\n          '{$request.body#/url}':\n            post: {}\n",
			[]string{"GET /a idl.operation declared", "GET /a idl.unread nested"}},
		"component callbacks and path items": {"components:\n  callbacks:\n    C: {x: {post: {}}}\n  pathItems:\n    P: {get: {}}\n",
			[]string{"C idl.unread nested", "P idl.unread nested"}},
		"query and additional": {"paths:\n  /a:\n    query: {}\n  /b:\n    additionalOperations:\n      COPY: {}\n",
			[]string{"/a idl.unread form", "/b idl.unread form"}},
	} {
		if got := openAPILines(t, "openapi: 3.2.0\n"+c.body); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: facts %q, want %q", name, got, c.want)
		}
	}
}

// A group in an extend block declares a message, so it is listed.
func TestProtoSurfaceExtendGroup(t *testing.T) {
	src := `syntax = "proto2";
extend M {
  optional group G = 1 { optional int32 a = 2; }
}
`
	got, err := NewProtoExtractor().ExtractDoorDoc("s", "a.proto", []byte(src))
	if err != nil || got.Incomplete != "" {
		t.Fatalf("err %v incomplete %q", err, got.Incomplete)
	}
	want := []string{"2 M idl.unread extension", "3 G idl.type message", "3 G idl.field.a optional"}
	if lines := idlLines(got.Facts); !reflect.DeepEqual(lines, want) {
		t.Fatalf("facts %q, want %q", lines, want)
	}
}
