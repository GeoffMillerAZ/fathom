package extractor_test

import (
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// The wanted lines are the source positions protoc 37.1 gives this file's
// descriptors. The corpus reading is calibration/oracles/lang-library/lp2-188.
func TestProtoEndLinesAgreeWithDescriptors(t *testing.T) {
	src := `syntax = "proto3";
// é { wide comment before the declarations
message A {
  /* } */ string s = 1 [json_name = "}{"]; // }
  message B {
    enum C {
      Z = 0;
    }
  }
  string t = 2 [json_name = '}'];
}
service S {
  rpc One (A) returns (A);
  rpc Two (A) returns (A) {
    option deprecated = true; // {
  };
  rpc Three (A)
    returns (A) {}
}
import "google/protobuf/descriptor.proto";
extend google.protobuf.MessageOptions {
  string e = 50000;
}
`
	want := map[string][2]int{
		"A": {3, 11}, "A.B": {5, 9}, "A.B.C": {6, 8}, "S": {12, 19},
		"S.One": {13, 13}, "S.Two": {14, 16}, "S.Three": {17, 18},
		"google.protobuf.MessageOptions": {21, 23},
	}
	nodes, err := extractor.NewProtoExtractor().Extract("svc", "a.proto", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != len(want) {
		t.Fatalf("got %d symbols, want %d", len(nodes), len(want))
	}
	for _, n := range nodes {
		if got := [2]int{n.Line, n.EndLine}; got != want[n.Name] {
			t.Errorf("%s: lines %v, want %v", n.Name, got, want[n.Name])
		}
	}
}

func TestProtoEndLinesUnclosedStayUnknown(t *testing.T) {
	for _, src := range []string{
		"message A {\n  string s = 1;\n",
		"service S {\n  rpc One (A) returns (A) {\n",
		"message A {\n  /* }\n",
	} {
		nodes, err := extractor.NewProtoExtractor().Extract("svc", "a.proto", []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range nodes {
			if n.EndLine != 0 {
				t.Errorf("%q %s: end line %d, want unknown", src, n.Name, n.EndLine)
			}
		}
	}
}
