package main

import (
	"encoding/json"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestProtoDiff(t *testing.T) {
	file := func(label descriptorpb.FieldDescriptorProto_Label, rpcs ...string) *descriptorpb.FileDescriptorProto {
		s := &descriptorpb.ServiceDescriptorProto{Name: proto.String("S")}
		for _, r := range rpcs {
			s.Method = append(s.Method, &descriptorpb.MethodDescriptorProto{Name: proto.String(r)})
		}
		return &descriptorpb.FileDescriptorProto{Package: proto.String("p"), Service: []*descriptorpb.ServiceDescriptorProto{s},
			MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{{
				Name: proto.String("a"), Label: label.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum()}}}}}
	}
	got := diff(protoSurface(file(descriptorpb.FieldDescriptorProto_LABEL_REQUIRED, "A")),
		protoSurface(file(descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL, "B")))
	want := []string{"required-ness M idl.field.a changed", "operation S.A idl.operation removed", "operation S.B idl.operation added"}
	check(t, got, want)
}

func TestOpenAPIDiff(t *testing.T) {
	var full map[string]any
	if err := json.Unmarshal([]byte(`{"paths":{"added":["/n"]},"components":{"schemas":{"added":["T"],"modified":{"S":{
		"required":{"added":["a","gone"]},"properties":{"added":["b"],"modified":{
		"a":{"description":{"from":"x","to":"y"}},"c":{"items":{"title":{"from":"#A","to":"#B"}}},
		"d":{"format":{"from":"","to":"uuid"}}}}}}}}}`), &full); err != nil {
		t.Fatal(err)
	}
	old := map[string]any{"components": map[string]any{"schemas": map[string]any{"S": map[string]any{"properties": map[string]any{"a": 1}}}}}
	next := map[string]any{"paths": map[string]any{"/n": map[string]any{"get": map[string]any{}, "summary": "s"}},
		"components": map[string]any{"schemas": map[string]any{"T": map[string]any{"properties": map[string]any{"z": 1}},
			"S": map[string]any{"properties": map[string]any{"a": 1}}}}}
	check(t, openAPIChanges(full, old, next), []string{
		"type T idl.type added", "field T idl.field.z added", "field S idl.field.b added",
		"required-ness S idl.field.a changed", "field S idl.fieldtype.c changed", "operation GET /n idl.operation added"})
}

func check(t *testing.T, got []change, want []string) {
	t.Helper()
	have := map[string]bool{}
	for _, c := range got {
		have[c.Category+" "+c.Entity+" "+c.Keys[0]+" "+c.Change] = true
	}
	for _, w := range want {
		if !have[w] {
			t.Errorf("missing %q in %v", w, have)
		}
	}
	if len(got) != len(want) {
		t.Errorf("got %d changes, want %d: %v", len(got), len(want), have)
	}
}

// A new package prefix is one native change. The changes that are only the
// prefix are marked, and the package row of the delta accounts for them.
func TestPackageRule(t *testing.T) {
	file := func(pkg string, kind descriptorpb.FieldDescriptorProto_Type) *descriptorpb.FileDescriptorProto {
		return &descriptorpb.FileDescriptorProto{Package: proto.String(pkg), MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("N")},
			{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{
				{Name: proto.String("n"), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String("." + pkg + ".N")},
				{Name: proto.String("a"), Type: kind.Enum()}}}}}
	}
	native := protoChanges(file("p", descriptorpb.FieldDescriptorProto_TYPE_INT32), file("q.r", descriptorpb.FieldDescriptorProto_TYPE_INT64))
	rows := []row{{Key: "idl.package", Change: "changed"}, {Entity: "s.M", Key: "idl.fieldtype.a", Change: "changed"}}
	if v := compare(native, rows, nil, "s"); v.Missed != 0 || len(v.Wrong) != 0 {
		t.Errorf("with the package row: %+v", v)
	}
	if v := compare(native, rows[1:], nil, "s"); v.Missed == 0 {
		t.Errorf("without the package row nothing accounts for the prefix: %+v", v)
	}
	if v := compare(protoChanges(file("p", 5), file("p", 5)), rows[:1], nil, "s"); len(v.Wrong) != 1 {
		t.Errorf("a package row on an equal package is wrong: %+v", v)
	}
}

func TestCompare(t *testing.T) {
	native := []change{{"field", "M", []string{"idl.field.a", "idl.fieldtype.a"}, "added", false},
		{"field", "M", []string{"idl.fieldtype.b"}, "changed", false}, {"type", "N", []string{"idl.type"}, "added", false}}
	got := compare(native, []row{{Entity: "f.M", Key: "idl.field.a", Change: "added"}, {Entity: "f.M", Key: "idl.field.x", Change: "added"}},
		[]row{{Template: "idl.fieldtype.*"}}, "f")
	if got.Found != 0 || got.Unknown != 2 || got.Missed != 1 || len(got.Wrong) != 1 {
		t.Errorf("%+v", got)
	}
}
