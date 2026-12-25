package lang_test

import (
	"slices"
	"strings"
	"testing"
)

// A surface fact of a nested message or an rpc belongs to its symbol's key,
// which carries the enclosing names.
func TestProtoIDLFactsNameSymbolKeys(t *testing.T) {
	src := `syntax = "proto3";
message M {
  message N {
    string a = 1;
  }
}
message P { message Q {} }
message R { message Q {} }
service S {
  rpc Do(M) returns (M);
}
message I {} message T { message I {} }
`
	res := extract(t, newReader(t), "a.proto", src)
	got := []string{}
	for _, f := range res.Facts {
		got = append(got, f.Entity+" "+f.Key)
	}
	want := []string{"a.M idl.type", "a.M.N idl.type", "a.M.N idl.field.a", "a.M.N idl.fieldtype.a", "a.P idl.type", "a.P.Q idl.type",
		"a.R idl.type", "a.R.Q idl.type", "a.S idl.type", "a.S.Do idl.operation", "a.I idl.type", "a.T idl.type", "a.T.I idl.type"}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("facts %q, want %q", got, want)
	}
	for i, f := range res.Facts {
		if f.Entity == "a.M.N" && res.Joins.FactEntity[i] < 0 {
			t.Fatalf("%s is not joined to a symbol", f.Key)
		}
	}
}

// The public reader carries the declared type, so a type change alone changes
// a fact while required-ness stays.
func TestIDLFieldTypeChangeIsReported(t *testing.T) {
	for _, c := range []struct{ file, src, old, new string }{
		{"a.proto", "syntax = \"proto3\";\nmessage M {\n  TYPE id = 1;\n}\n", "string", "int64"},
		{"a.yaml", "openapi: 3.0.0\ncomponents:\n  schemas:\n    M:\n      properties:\n        id: {type: TYPE}\n", "string", "integer"},
	} {
		for _, kind := range []string{c.old, c.new} {
			got := []string{}
			for _, f := range extract(t, newReader(t), c.file, strings.Replace(c.src, "TYPE", kind, 1)).Facts {
				if strings.HasPrefix(f.Key, "idl.field") {
					got = append(got, f.Key+" "+f.Value)
				}
			}
			slices.Sort(got)
			if want := []string{"idl.field.id optional", "idl.fieldtype.id " + kind}; !slices.Equal(got, want) {
				t.Errorf("%s: facts %q, want %q", c.file, got, want)
			}
		}
	}
}
