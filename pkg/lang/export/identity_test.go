package export

import (
	"bytes"
	"testing"
)

func TestIdentifyDocumentPreservesExistingBytes(t *testing.T) {
	for _, tc := range []struct{ before, after string }{
		{`{"x":9007199254740993,"nested":{"tier":"verified"}}`, `{"x":9007199254740993,"nested":{"tier":"verified"},"schema":"example","tier":"provisional"}`},
		{"{\n  \"x\": 1\n}\n", "{\n  \"x\": 1,\n  \"schema\": \"example\",\n  \"tier\": \"provisional\"\n}\n"},
		{"{}", `{"schema":"example","tier":"provisional"}`},
	} {
		src := []byte(tc.before)
		got, err := IdentifyDocument(src, "example", "provisional")
		if err != nil || !bytes.Equal(got, []byte(tc.after)) || string(src) != tc.before {
			t.Errorf("identity %q got %q (%v)", tc.before, got, err)
		}
	}
	for _, raw := range []string{`{"tier":null}`, `{"schema":"occupied"}`, "[]", "null", "{", "{}{}"} {
		if _, err := IdentifyDocument([]byte(raw), "example", "stable"); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}
