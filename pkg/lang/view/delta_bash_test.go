package view

import (
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestDeltaNamesTheChangedShellFunction(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	read := func(src string) lang.Result {
		got, err := reader.Extract(t.Context(), lang.File{Path: "d/run.sh", Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	const before = "kept() { echo a; }\nedited() { echo $1; }\nmoved() { :; }\n"
	const after = "moved() { :; }\n\n# note\nkept() {\n  echo a\n}\nedited() { echo \"$1\"; }\n"
	doc := Delta("d/run.sh", read(before), read(after), Sources{Before: []byte(before), After: []byte(after)})
	if len(doc.Entries) != 1 || doc.Entries[0].Kind != "changed" || doc.Entries[0].Identity.Name != "edited" {
		t.Fatalf("entries %+v residuals %+v", doc.Entries, doc.Residuals)
	}
	const braced = "f() { echo a; }\nkept() { :; }\n"
	const inString = "echo \"\n# \"; f() ( a )\nkept() { :; }\n"
	doc = Delta("d/run.sh", read(braced), read(inString), Sources{Before: []byte(braced), After: []byte(inString)})
	if len(doc.Entries) != 0 {
		t.Fatalf("a definition after a string was lost: %+v", doc.Entries)
	}
	for _, other := range []string{"f() ( echo a )\n", "f() if a; then b; fi\n", "function f [[ a ]]\n", "f() { echo a; }\nf() ( echo b )\n"} {
		src := other + "kept() { :; }\n"
		for _, pair := range [][2]string{{braced, src}, {src, braced}} {
			doc = Delta("d/run.sh", read(pair[0]), read(pair[1]), Sources{Before: []byte(pair[0]), After: []byte(pair[1])})
			if len(doc.Entries) != 0 || len(doc.Residuals) == 0 {
				t.Fatalf("%q to %q: entries %+v", pair[0], pair[1], doc.Entries)
			}
		}
	}
	broken := "kept() { echo a; }\nif\n"
	doc = Delta("d/run.sh", read(before), read(broken), Sources{Before: []byte(before), After: []byte(broken)})
	if len(doc.Entries) != 0 {
		t.Fatalf("a side with a syntax error was compared: %+v", doc.Entries)
	}
}
