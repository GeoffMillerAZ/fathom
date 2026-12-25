package extractor_test

import (
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// The wanted names are the full names, without the package prefix, of the
// descriptors protoc builds for this file. An extend block is no declaration and
// keeps its written name.
func TestProtoNestedNamesAgreeWithDescriptors(t *testing.T) {
	src := `syntax = "proto2";
package n;
message A {
  message I {
    enum E { E0 = 0; }
  }
  oneof o {
    group G = 1 {
      message I {}
    }
  }
  extend B { optional group H = 100 { enum E { H0 = 0; } } }
}
message B {
  extensions 100 to 200;
  message I {
    enum E { E1 = 0; }
  }
}
enum E { E2 = 0; }
service S { rpc Get(A) returns (B); }
service T { rpc Get(A) returns (B); }
`
	want := []string{"A", "A.I", "A.I.E", "A.G.I", "B", "A.H.E", "B", "B.I", "B.I.E", "E", "S", "S.Get", "T", "T.Get"}
	nodes, err := extractor.NewProtoExtractor().Extract("svc", "n.proto", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, len(nodes))
	for i, n := range nodes {
		got[i] = n.Name
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("names = %q, want %q", got, want)
	}
}
