package extractor

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestJSONKeyRanges(t *testing.T) {
	type span struct {
		Name      string
		Line, End int
	}
	for _, tc := range []struct {
		name, path, src string
		want            []span
		broken          bool
	}{
		{name: "nested object value", path: "a.json", src: "{\n \"b\": {\n  \"c\": [\n 1\n ]\n },\n \"a\": 1\n}\n", want: []span{{"a", 7, 7}, {"b", 2, 6}}},
		{name: "one line", path: "a.json", src: `{"a":1,"b":{}}`, want: []span{{"a", 1, 1}, {"b", 1, 1}}},
		{name: "value below key", path: "a.json", src: "{\n\"a\"\n:\n\"x\"\n}", want: []span{{"a", 2, 4}}},
		{name: "escaped key", path: "a.json", src: "{\n\n \"q\\\"\\u0041\": true\n}", want: []span{{"q\"A", 3, 3}}},
		{name: "comments and trailing commas", path: "x/tsconfig.base.json", src: "// head\n{\n /* a\n b */\n \"a\": {\"x\": 1,}, // tail\n \"b\": [\n 2,\n ], /* c */\n}\n// end\n", want: []span{{"a", 5, 5}, {"b", 6, 8}}},
		{name: "jsconfig", path: "jsconfig.json", src: "{ // c\n\"a\": 1}", want: []span{{"a", 2, 2}}},
		{name: "devcontainer", path: ".devcontainer/devcontainer.json", src: "{ // c\n\"a\": 1,}", want: []span{{"a", 2, 2}}},
		{name: "comment in another name", path: "data.json", src: "{ // c\n\"a\": 1}", broken: true},
		{name: "unfinished comment", path: "tsconfig.json", src: "{\"a\": 1}\n/* open", broken: true},
		{name: "duplicate key", path: "a.json", src: "{\n\"a\": 1,\n\"b\": 2,\n\"a\": 3\n}", want: []span{{"a", 2, 0}, {"b", 3, 3}}},
		{name: "array root", path: "tsconfig.json", src: "[\n{\"a\": 1}\n]", broken: true},
		{name: "scalar root", path: "a.json", src: "3\n", broken: true},
		{name: "null root", path: "a.json", src: " null\n", broken: true},
		{name: "empty object", path: "a.json", src: "{}\n"},
		{name: "CRLF", path: "tsconfig.json", src: "{\r\n // c\r\n \"a\": {\r\n },\r\n}\r\n", want: []span{{"a", 3, 4}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nodes, why, err := NewJSONExtractor().ExtractReport("svc", tc.path, []byte(tc.src))
			if err != nil || (why != "") != tc.broken {
				t.Fatalf("why %q, err %v", why, err)
			}
			var got []span
			for _, n := range nodes {
				got = append(got, span{n.Name, n.Line, n.EndLine})
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// testdata/jsonranges/typescript.jsonl is what
// calibration/oracles/lang-library/lp2-174/positions.cjs printed for the two
// hand-written files beside it, with TypeScript 5.9.3.
func TestJSONKeyRangesAgreeWithTypeScript(t *testing.T) {
	recorded, err := os.ReadFile("testdata/jsonranges/typescript.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(recorded))
	files := 0
	for dec.More() {
		var file struct {
			Path string   `json:"path"`
			Keys [][3]any `json:"keys"`
		}
		if err := dec.Decode(&file); err != nil {
			t.Fatal(err)
		}
		files++
		src, err := os.ReadFile("testdata/jsonranges/" + file.Path)
		if err != nil {
			t.Fatal(err)
		}
		nodes, why, err := NewJSONExtractor().ExtractReport("svc", file.Path, src)
		if err != nil || why != "" {
			t.Fatalf("%s: why %q, err %v", file.Path, why, err)
		}
		want := map[string][2]int{}
		for _, k := range file.Keys {
			want[k[0].(string)] = [2]int{int(k[1].(float64)), int(k[2].(float64))}
		}
		got := map[string][2]int{}
		for _, n := range nodes {
			got[n.Name] = [2]int{n.Line, n.EndLine}
		}
		if len(want) == 0 || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v, TypeScript %v", file.Path, got, want)
		}
	}
	if files != 2 {
		t.Fatalf("recorded files: %d", files)
	}
}
