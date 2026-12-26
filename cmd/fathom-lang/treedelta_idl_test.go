package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// idlDelta is the change and unknown rows of one file on two sides.
func idlDelta(t *testing.T, name, old, next string) (changes, unknown []string) {
	t.Helper()
	roots := [2]string{t.TempDir(), t.TempDir()}
	write(t, roots[0], name, old)
	write(t, roots[1], name, next)
	out, stderr, code := runCmd(t, "treedelta", "-facts", roots[0], roots[1])
	var report struct {
		Facts treeFacts `json:"facts"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err, stderr, code)
	}
	changes, unknown = []string{}, []string{}
	for _, c := range report.Facts.Changes {
		changes = append(changes, strings.TrimPrefix(c.Entity, "a.")+" "+c.Key+" "+c.Change)
	}
	for _, u := range report.Facts.Unknown {
		unknown = append(unknown, strings.TrimPrefix(u.Entity, "a.")+" "+u.Template+" "+u.Reason)
	}
	return changes, unknown
}

func TestTreeDeltaIDL(t *testing.T) {
	proto := func(head, body string) string { return "syntax = \"proto3\";\n" + head + body }
	field := func(kind string) string { return "message Box {\n  " + kind + " item = 1;\n}\n" }
	api := func(property string) string {
		return "openapi: 3.0.0\ncomponents:\n  schemas:\n    Box:\n      properties:\n        item: " + property + "\n"
	}
	nested := "message Lid {}\nmessage Box {\n  Lid item = 1;\n}\n"
	shadow := "message Lid {}\nmessage Box {\n  message Lid {}\n  Lid item = 1;\n}\n"
	for _, c := range []struct {
		name, file, old, next string
		changes, unknown      []string
	}{
		{"package renamed", "a.proto", proto("package one.v1;\n", nested), proto("package two.v1;\n", nested),
			[]string{" idl.package changed"}, []string{}},
		{"package added", "a.proto", proto("", nested), proto("package two;\n", nested),
			[]string{" idl.package changed"}, []string{}},
		{"name resolves to a nested type", "a.proto", proto("", nested), proto("", shadow),
			[]string{"Box idl.fieldtype.item changed", "Box.Lid idl.type added"}, []string{}},
		{"shorter spelling of a local type", "a.proto", proto("package one.v1;\n", "message Lid {}\n"+field("one.v1.Lid")),
			proto("package one.v1;\n", "message Lid {}\n"+field(".one.v1.Lid")), []string{}, []string{}},
		{"same unread name", "a.proto", proto("import \"b.proto\";\n", field("far.Lid")),
			proto("import \"b.proto\";\n", field("far.Lid")+"message New {}\n"), []string{"New idl.type added"}, []string{}},
		{"same unread name, other imports", "a.proto", proto("import \"b.proto\";\n", field("Lid")),
			proto("import \"c.proto\";\n", field("Lid")), []string{},
			[]string{"Box idl.fieldtype.item type-name-unresolved"}},
		{"same unread name, other package", "a.proto", proto("package one;\n", field("Lid")),
			proto("package two;\n", field("Lid")), []string{" idl.package changed"},
			[]string{"Box idl.fieldtype.item type-name-unresolved"}},
		{"shorter spelling of an unread name", "a.proto", proto("", field("repeated far.wide.Lid")),
			proto("", field("repeated wide.Lid")), []string{}, []string{"Box idl.fieldtype.item type-name-unresolved"}},
		{"other unread name", "a.proto", proto("", field("far.Lid")), proto("", field("far.Cap")),
			[]string{"Box idl.fieldtype.item changed"}, []string{}},
		{"unread name made repeated", "a.proto", proto("", field("far.Lid")), proto("", field("repeated Lid")),
			[]string{"Box idl.fieldtype.item changed"}, []string{}},
		{"type no longer read", "a.yaml", api("{type: object}"), api("{type: object, properties: {x: {}}}"),
			[]string{}, []string{"Box idl.* idl-unread-new", "Box idl.fieldtype.item value-unread-new"}},
		{"unread marker added", "a.proto", proto("", field("int32")), proto("", field("int32")+"extend far.Lid {\n  int32 more = 100;\n}\n"),
			[]string{}, []string{"far.Lid idl.* idl-unread-new"}},
		{"unread marker dropped", "a.proto", proto("", field("int32")+"extend far.Lid {\n  int32 more = 100;\n}\n"), proto("", field("int32")),
			[]string{}, []string{"far.Lid idl.* idl-unread-old"}},
		{"absent on an unread side", "a.proto", proto("", field("int32")+"extend far.Lid {\n  int32 more = 100;\n}\n"),
			proto("", field("int64")+"message New {}\n"), []string{"Box idl.fieldtype.item changed", "New idl.type added"}, []string{"far.Lid idl.* idl-unread-old"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			changes, unknown := idlDelta(t, c.file, c.old, c.next)
			if !slices.Equal(changes, c.changes) || !slices.Equal(unknown, c.unknown) {
				t.Errorf("changes %q want %q\nunknown %q want %q", changes, c.changes, unknown, c.unknown)
			}
		})
	}
}

func TestUnreadSchemaHidesOnlyItsEntity(t *testing.T) {
	api := func(paths, schemas string) string {
		return "openapi: 3.0.0\npaths:\n" + paths + "components:\n  schemas:\n" + schemas
	}
	composed := "    A: {allOf: [], properties: {a: {type: string}}}\n"
	plain := func(fields string) string { return "    B: {properties: {" + fields + "}}\n" }
	const route = "  /r:\n    get: {}\n"
	proto := func(head, kind string) string {
		return "syntax = \"proto3\";\n" + head + "message Box {\n  " + kind + " item = 1;\n}\n"
	}
	local := proto("package p.v1;\n", "Lid") + "message Lid {}\n"
	imported := func(kind string) string { return proto("package p.v1;\nimport \"c.proto\";\n", kind) }
	for _, c := range []struct {
		name, file, old, next string
		changes, unknown      []string
	}{
		{"the rest is compared", "a.yaml", api(route, composed+plain("x: {type: string}")), api(route, composed+plain("x: {type: string}, y: {type: string}")+"    C: {}\n"),
			[]string{"B idl.field.y added", "B idl.fieldtype.y added", "C idl.type added"},
			[]string{"A idl.* idl-unread-new", "A idl.* idl-unread-old"}},
		{"a composed schema is added", "a.yaml", api(route, plain("")), api(route, composed+plain("")),
			[]string{"A idl.field.a added", "A idl.fieldtype.a added", "A idl.type added"}, []string{"A idl.* idl-unread-new"}},
		{"a field of an unread schema", "a.yaml", api(route, composed), api(route, "    A: {properties: {a: {type: string}, z: {type: string}}}\n"),
			[]string{}, []string{"A idl.* idl-unread-old", "A idl.field.a value-unread-old"}},
		{"an unread parent of schemas", "a.yaml", api(route, "    $ref: x\n"+plain("x: {type: string}")), api(route, plain("x: {type: string}, y: {type: string}")+"    C: {}\n"),
			[]string{"B idl.field.y added", "B idl.fieldtype.y added"},
			[]string{"C idl.* idl-unread-old", "components.schemas idl.* idl-unread-old"}},
		{"an unread path item", "a.yaml", api("  /r: {$ref: x}\n", plain("")), api(route+"  /s:\n    get: {}\n", plain("")),
			[]string{"GET /s idl.operation added"}, []string{"/r idl.* idl-unread-old", "GET /r idl.* idl-unread-old"}},
		{"a type beside a reference is dropped", "a.yaml", api(route, plain("x: {type: string, $ref: '#/c/E'}")), api(route, plain("x: {$ref: '#/c/E'}")),
			[]string{"B idl.fieldtype.x changed"}, []string{}},
		{"an unread type beside a reference is added", "a.yaml", api(route, plain("x: {$ref: '#/c/E'}")), api(route, plain("x: {type: odd, $ref: '#/c/E'}")),
			[]string{}, []string{"B idl.fieldtype.x value-unread-new"}},
		{"unread types beside a reference on both sides", "a.yaml", api(route, plain("x: {type: odd, $ref: '#/c/E'}")), api(route, plain("x: {type: other, $ref: '#/c/E'}")),
			[]string{}, []string{" idl.fieldtype.* type-unread"}},
		{"a renamed path parameter", "a.yaml", api("  /r/{a}:\n    get: {}\n", plain("")), api("  /r/{b}:\n    get: {}\n    put: {}\n", plain("")),
			[]string{"PUT /r/{b} idl.operation added"}, []string{}},
		{"the same full name", "a.proto", local, imported("p.v1.Lid"), []string{"Lid idl.type removed"}, []string{}},
		{"the name could be that type", "a.proto", local, imported("v1.Lid"),
			[]string{"Lid idl.type removed"}, []string{"Box idl.fieldtype.item type-name-unresolved"}},
		{"the name cannot be that type", "a.proto", local, imported("q.Lid"),
			[]string{"Box idl.fieldtype.item changed", "Lid idl.type removed"}, []string{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			changes, unknown := idlDelta(t, c.file, c.old, c.next)
			if !slices.Equal(changes, c.changes) || !slices.Equal(unknown, c.unknown) {
				t.Errorf("changes %q want %q\nunknown %q want %q", changes, c.changes, unknown, c.unknown)
			}
		})
	}
}
