package lang_test

import "testing"

func TestJSONCommentedConfigHasNoSyntaxError(t *testing.T) {
	r := newReader(t)
	got := extract(t, r, "tsconfig.json", "// head\n{\n  \"files\": [],\n}\n")
	if got.Incomplete || got.SyntaxErrorCount != 0 || len(got.Symbols) != 1 {
		t.Errorf("incomplete %v, syntax errors %d, symbols %d", got.Incomplete, got.SyntaxErrorCount, len(got.Symbols))
	}
	if other := extract(t, r, "data.json", "// head\n{}\n"); other.SyntaxErrorCount == 0 {
		t.Error("a comment in another name is not a syntax error")
	}
}

func TestJSONRootThatIsNoObjectIsIncomplete(t *testing.T) {
	r := newReader(t)
	for _, src := range []string{"[\n{\"a\": 1}\n]\n", "\"x\"\n", "null\n"} {
		if got := extract(t, r, "data.json", src); !got.Incomplete || len(got.Symbols) != 0 {
			t.Errorf("%q: incomplete %v, symbols %d", src, got.Incomplete, len(got.Symbols))
		}
	}
	if got := extract(t, r, "data.json", "{}\n"); got.Incomplete {
		t.Error("an empty object is incomplete")
	}
}
