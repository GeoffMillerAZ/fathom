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
			[]string{}, []string{" idl.* idl-unread-new", "Box idl.fieldtype.item value-unread-new"}},
		{"unread marker added", "a.proto", proto("", field("int32")), proto("", field("int32")+"extend far.Lid {\n  int32 more = 100;\n}\n"),
			[]string{}, []string{" idl.* idl-unread-new"}},
		{"unread marker dropped", "a.proto", proto("", field("int32")+"extend far.Lid {\n  int32 more = 100;\n}\n"), proto("", field("int32")),
			[]string{}, []string{" idl.* idl-unread-old"}},
		{"absent on an unread side", "a.proto", proto("", field("int32")+"extend far.Lid {\n  int32 more = 100;\n}\n"),
			proto("", field("int64")+"message New {}\n"), []string{"Box idl.fieldtype.item changed"}, []string{" idl.* idl-unread-old"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			changes, unknown := idlDelta(t, c.file, c.old, c.next)
			if !slices.Equal(changes, c.changes) || !slices.Equal(unknown, c.unknown) {
				t.Errorf("changes %q want %q\nunknown %q want %q", changes, c.changes, unknown, c.unknown)
			}
		})
	}
}
