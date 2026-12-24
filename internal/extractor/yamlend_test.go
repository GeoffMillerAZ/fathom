package extractor

import "testing"

// An item of a flow collection ends before the comma or the bracket, not with the lines indented under its key.
func TestYAMLFlowPlainValuesEndBeforeTheirSiblings(t *testing.T) {
	for _, src := range []string{
		"a: [\n    one,\n    two\n  ]\n",
		"a: {x: one,\n    y: two}\n",
		"a: [\n    one # c\n    , two]\n",
		"b: &s [\n    one,\n    two\n  ]\na: *s\n",
	} {
		docs, err := decodeYAMLDoc([]byte(src), false, "")
		if err != nil {
			t.Fatal(err)
		}
		a := docs[0].get("a")
		first := a.get("x")
		if first == nil {
			first = a.items[0]
		}
		if first.endLine != first.line {
			t.Errorf("%q: the first value reads %d-%d, want one line", src, first.line, first.endLine)
		}
	}
	docs, err := decodeYAMLDoc([]byte("a: [one\n  two\n  , three]\n"), false, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := docs[0].get("a").items[0].endLine; got != 2 {
		t.Errorf("a plain item over two lines ends at line %d, want 2", got)
	}
}

func TestYAMLValuesEndAtTheirLastLine(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      int
	}{
		{"literal", "a:\n  run: |\n    one\n\n    # two\n\n # c\nb: 1\n", 5},
		{"indicator", "a:\n  run: |2\n        one\n    two\n  # c\nb: 1\n", 4},
		{"empty block", "a:\n  run: |\nb: 1\n", 2},
		{"folded on the next line", "a:\n  run:\n    >-\n    one\n    two\n", 5},
		{"plain", "a:\n  run: one\n    two\n    # c\nb: 1\n", 3},
		{"double quoted", "a:\n  run: \"one \\\" #\n# two\"\nb: 1\n", 3},
		{"single quoted", "a:\n  run: 'it''s\n\n    two'\nb: 1\n", 4},
		{"anchored", "a:\n  run: &x !!str\n    \"one\n    two\"\nb: 1\n", 4},
		{"flow", "a:\n  run: [it's, \"]\", # ]\n    x\n  ]\nb: 1\n", 4},
		{"sequence item", "a:\n  - |\n    one\n    two\n\nb: 1\n", 4},
		{"CRLF", "a:\r\n  run: |\r\n    one\r\n    two\r\nb: 1\r\n", 4},
		{"first-column indicator", "a:\n  run: |1\n      one\n   two\nb: 1\n", 4},
		{"one line", "a:\n  run: one\n  # c\nb: 1\n", 2},
		{"empty value", "a:\n  run:\n\nb: 1\n", 2},
	} {
		docs, err := decodeYAMLDoc([]byte(tc.src), false, "")
		if err != nil {
			t.Fatal(tc.name, err)
		}
		a := docs[0].get("a")
		if got := fixEndLines(a); got != tc.want {
			t.Errorf("%s: a ends at line %d, want %d", tc.name, got, tc.want)
		}
	}
}
