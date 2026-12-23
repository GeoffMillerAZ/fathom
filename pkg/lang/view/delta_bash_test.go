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

func TestDeltaReportsAShellFunctionItCannotRead(t *testing.T) {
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
	for name, c := range map[string][2]string{
		"subshell body":  {"kept() { :; }\nf() ( echo a )\n", "kept() { :; }\nf() ( echo b )\n"},
		"keyword":        {"kept() { :; }\nfunction f ( echo a )\n", "kept() { :; }\nfunction f ( echo b )\n"},
		"colon name":     {"kept() { :; }\n::log() ( echo a )\n", "kept() { :; }\n::log() ( echo b )\n"},
		"colon keyword":  {"kept() { :; }\nfunction :log ( echo a )\n", "kept() { :; }\nfunction :log ( echo b )\n"},
		"only functions": {"f() ( echo a )\n", "f() ( echo b )\n"},
	} {
		doc := Delta("d/run.sh", read(c[0]), read(c[1]), Sources{Before: []byte(c[0]), After: []byte(c[1])})
		unread := false
		for _, r := range doc.Residuals {
			unread = unread || r.Reason == "unread-definition" && r.Before == 1 && r.After == 1
		}
		if !unread || len(doc.Entries) != 0 {
			t.Errorf("%s: entries %+v residuals %+v", name, doc.Entries, doc.Residuals)
		}
	}
	const arrays = "kept() { a=(); b+=(); echo $(date); }\n"
	doc := Delta("d/run.sh", read(arrays), read(arrays+"\n"), Sources{Before: []byte(arrays), After: []byte(arrays + "\n")})
	for _, r := range doc.Residuals {
		if r.Reason == "unread-definition" {
			t.Errorf("an array read as a function: %+v", r)
		}
	}
}
