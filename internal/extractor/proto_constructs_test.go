package extractor

import (
	"bytes"
	"reflect"
	"slices"
	"testing"
)

// Constructs that buf builds and the parser refuses (LP2-140). Each case keeps
// a message, field or operation next to the construct, at its written line.
func TestProtobufConstructsTheParserRefuses(t *testing.T) {
	cases := []struct {
		name, src string
		want      []string
	}{
		{"option import", "edition = \"2024\";\nimport option \"a.proto\";\nmessage M {\n  int32 a = 1;\n}\n",
			[]string{"2  idl.import a.proto", "3 M idl.type message", "4 M idl.field.a optional"}},
		{"symbol visibility", "edition = \"2024\";\nlocal message M {\n  export enum E { Z = 0; }\n  local message N { int32 n = 1; }\n}\nexport message O {}\n",
			[]string{"2 M idl.type message", "3 M.E idl.type enum", "4 M.N idl.type message", "4 M.N idl.field.n optional", "6 O idl.type message"}},
		{"comment in an extensions statement", "syntax = \"proto2\";\nmessage M {\n  extensions 3\n  // [a = {\n  // }]\n  ;\n  optional int32 a = 1;\n  extensions 5 to 9 [declaration = { number: 5; full_name: \";}\" }]; optional int32 b = 2;\n}\n",
			[]string{"2 M idl.type message", "7 M idl.field.a optional", "8 M idl.field.b optional"}},
		{"words that are names", "syntax = \"proto3\";\nmessage local {\n  local message = 1;\n  export enum = 2;\n}\nservice S {\n  rpc Get (local) returns (local);\n}\n",
			[]string{"2 local idl.type message", "3 local idl.field.message optional", "4 local idl.field.enum optional", "6 S idl.type service", "7 S.Get idl.operation declared"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := NewProtoExtractor().ExtractDoorDoc("s", "a.proto", []byte(c.src))
			if err != nil || got.Incomplete != "" {
				t.Fatalf("err %v incomplete %q", err, got.Incomplete)
			}
			if lines := idlLines(got.Facts); !reflect.DeepEqual(lines, c.want) {
				t.Fatalf("facts:\n%q\nwant:\n%q", lines, c.want)
			}
		})
	}
}

// A file the parser still cannot read says so for the whole file, and the
// symbol reader agrees that it was not read whole.
func TestProtoUnreadFileIsStated(t *testing.T) {
	for name, src := range map[string]string{
		"parse error":  "syntax = \"proto3\";\nmessage M { int32 a = 1; }\n???\n",
		"open bracket": "message M {\n",
	} {
		t.Run(name, func(t *testing.T) {
			got, err := NewProtoExtractor().ExtractDoorDoc("s", "a.proto", []byte(src))
			_, why, _ := NewProtoExtractor().ExtractReport("s", "a.proto", []byte(src))
			if err != nil || why == "" || got.Incomplete != why {
				t.Fatalf("err %v incomplete %q, reader %q", err, got.Incomplete, why)
			}
			if lines := idlLines(got.Facts); !slices.Equal(lines, []string{"1  idl.unread form"}) {
				t.Fatalf("facts %q", lines)
			}
		})
	}
}

func TestBlankProtoConstructsKeepsPositionsStringsAndComments(t *testing.T) {
	untouched := "// local message A {}\n/* import option \"x\"; extensions 1; */\noption a = \"local message B\";\noption b = ';export enum C';\n"
	if got := blankProtoConstructs([]byte(untouched)); string(got) != untouched {
		t.Fatalf("changed %q", got)
	}
	src := []byte("local message M {\r\n  extensions 1 // x\n  ;\n}\n")
	want := []byte("      message M {\r\n                   \n   \n}\n")
	in := bytes.Clone(src)
	if got := blankProtoConstructs(src); !bytes.Equal(got, want) || !bytes.Equal(src, in) {
		t.Fatalf("got %q, source %q", got, src)
	}
}
