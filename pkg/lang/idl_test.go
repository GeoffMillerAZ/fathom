package lang_test

import (
	"slices"
	"testing"
)

// A surface fact of a nested message or an rpc belongs to its symbol's key. An
// entity whose key two symbols share keeps its dotted name.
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
`
	res := extract(t, newReader(t), "a.proto", src)
	got := []string{}
	for _, f := range res.Facts {
		got = append(got, f.Entity+" "+f.Key)
	}
	want := []string{"a.M idl.type", "a.N idl.type", "a.N idl.field.a", "a.P idl.type", "P.Q idl.type",
		"a.R idl.type", "R.Q idl.type", "a.S idl.type", "a.Do idl.operation"}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("facts %q, want %q", got, want)
	}
	for i, f := range res.Facts {
		if f.Entity == "a.N" && res.Joins.FactEntity[i] < 0 {
			t.Fatalf("%s is not joined to a symbol", f.Key)
		}
	}
}
