package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

var _ = registerVerbTest(verbTest{
	Name:   "mentions",
	Recipe: "mentions",
	Cases: map[string]recipeCase{"mentions": {0, "mentions", "jsonl", func(t *testing.T, out, _ string) {
		checkMentions(t, out)
	}}},
	Schemas: map[string][]verbShape{"mentions": {
		{"Mention", append(jsonTags(mentionRow{}), jsonTags(view.Mention{})...)},
		{"Candidate", jsonTags(view.MentionSymbol{})},
		{"Summary", jsonTags(mentionSummaryRow{})},
	}},
})

// checkMentions reads the answer over the cookbook tree: ver/README.md names Version and a command.
func checkMentions(t *testing.T, out string) {
	t.Helper()
	for _, want := range []string{
		`"path":"ver/README.md","range":{"start_byte":6,"end_byte":15,"line":1,"col":7,"end_line":1,"end_col":16},"status":"candidate","candidates":[{"address":"ver/ver.go#ver.Version~`,
		`"status":"unknown","reason":"not-a-name","candidates":[]}`,
		`"mentions":2,"candidate":1,"unknown":1,`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("mentions lacks %s: %s", want, out)
		}
	}
}

func TestMentions(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.go", "package a\n\nfunc Run() {}\n")
	write("doc.md", "`Run()` `private-words` `Private`\n")
	write("other.txt", "x = 1\n")
	run := func(wantCode int, wants ...string) {
		t.Helper()
		out, stderr, code := runCmd(t, "mentions", "-root", root)
		if code != wantCode {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		if err := validateRows(validator(t, "mentions"), out); err != nil {
			t.Error(err)
		}
		for _, want := range wants {
			if !strings.Contains(out, want) {
				t.Errorf("missing %s: %s", want, out)
			}
		}
		if strings.Contains(strings.ToLower(out), "private") {
			t.Errorf("the text of a span is printed: %s", out)
		}
	}
	run(0, `"address":"a.go#a.Run~`, `"line":3}]}`, `"reason":"not-a-name"`, `"reason":"no-symbol"`, `"files_read":2`, `"reason":"unmeasured-dialect"`)
	write("b.py", "a\x00")
	run(0, `"status":"candidate","reason":"unread-code"`, `"status":"unknown","reason":"unread-code"`, `"reason":"not-a-name"`)
	if err := os.Symlink("a.go", filepath.Join(root, "c.go")); err != nil {
		t.Fatal(err)
	}
	run(1, `"status":"candidate","reason":"unread-code"`)
	if _, _, code := runCmd(t, "mentions", "x"); code != 2 {
		t.Errorf("an argument exits %d", code)
	}
}
