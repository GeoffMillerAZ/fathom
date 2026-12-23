package view_test

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func mentionLines(files []view.InstructionFile) []string {
	out := []string{}
	for _, f := range files {
		out = append(out, strings.TrimSpace(f.Path+" "+f.Status+" "+f.Reason))
		for _, m := range f.Mentions {
			out = append(out, strings.TrimSpace(fmt.Sprintf("%s:%d %s %s %s %s%s", f.Path, m.Line, m.Form, m.Status, m.From, m.Path, m.Reason)))
		}
	}
	return out
}

func TestReadInstructionPaths(t *testing.T) {
	empty := &fstest.MapFile{}
	text := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	for name, c := range map[string]struct {
		body, want string
	}{
		"link present at root":   {"[a](docs/a.md#x)", "link present root docs/a.md"},
		"folder first":           {"[a](here.md)", "link present file sub/here.md"},
		"code with line":         {"`docs/a.md:12`", "code present root docs/a.md"},
		"import":                 {"see @docs/a.md.", "import present root docs/a.md"},
		"import without suffix":  {"@LICENSE", "import present root LICENSE"},
		"folder":                 {"`docs/`", "code present root docs"},
		"file written as folder": {"`docs/a.md/`", "code missing"},
		"missing":                {"`docs/gone.md`", "code missing"},
		"missing folder":         {"`docs/gone/`", "code missing"},
		"module specifier":       {"`./base` `docs/gone`", "code unknown no-extension|code unknown no-extension"},
		"path in another system": {"`analysis/regions.json`", "code unknown folder-not-found"},
		"decorator":              {"use @agent.tool here", ""},
		"missing import":         {"@gone.md", "import missing"},
		"case":                   {"`docs/A.md`", "code missing"},
		"glob":                   {"`docs/*.md`", "code pattern"},
		"placeholder":            {"[a](docs/<name>.md)\n\n`docs/{a,b}.md`", "link pattern|code pattern"},
		"outside":                {"`~/x/y` `/etc/x.conf` [a](../../x.md)", "code outside|code outside|link outside"},
		"name elsewhere":         {"`deep.go`", "code unknown name-elsewhere"},
		"git folder":             {"`.git/config`", "code unknown skipped-path"},
		"git folder not on disk": {"`sub/.git/hooks`", "code unknown skipped-path"},
		"symlinked folder":       {"`link/a.md`", "code unknown skipped-path"},
		"empty folder":           {"`module/a.md`", "code unknown skipped-path"},
		"not paths": {"`https://example.com/a.md` [u](https://example.com/a.md) [m](mailto:a@example.com) [h](#top) " +
			"`github.com/org/repo` `golang.org/x/mod` `@org/pkg` @org/pkg @handle a@example.com `origin/main` `and/or` " +
			"`application/json` `gone.md` `go test ./...` `a.b/c(d)`\n\n```\ndocs/gone.md @docs/gone.md `docs/gone.md`\n```\n\n    `docs/gone.md`\n", ""},
	} {
		fsys := fstest.MapFS{
			"sub/AGENTS.md": text(c.body), "sub/here.md": empty, "docs/a.md": empty, "LICENSE": empty,
			"x/y/deep.go": empty, "link": {Mode: fs.ModeSymlink, Data: []byte("docs")}, "module": {Mode: fs.ModeDir},
			".git/config": empty,
		}
		got := []string{}
		for _, f := range view.ReadInstructionPaths(fsys) {
			for _, m := range f.Mentions {
				got = append(got, strings.Join(strings.Fields(m.Form+" "+m.Status+" "+m.From+" "+m.Path+" "+m.Reason), " "))
			}
		}
		if strings.Join(got, "|") != c.want {
			t.Errorf("%s: got %q, want %q", name, strings.Join(got, "|"), c.want)
		}
	}
	files := view.ReadInstructionPaths(fstest.MapFS{
		"CLAUDE.md": text("a\n\ntwo\nlines `b.md/` [c](b/c.md)"), "a/GEMINI.md": empty, ".github/copilot-instructions.md": empty,
		"a/.cursor/rules/x.mdc": text("---\nalwaysApply: true\n---\n"), "a/.github/copilot-instructions.md": empty,
		"README.md": empty, "broken/AGENTS.md": {Mode: fs.ModeSymlink, Data: []byte("gone")}, "big/AGENTS.md": {Data: make([]byte, view.MaxMCPConfigBytes+1)},
	})
	want := []string{".github/copilot-instructions.md read", "CLAUDE.md read", "CLAUDE.md:4 code missing", "CLAUDE.md:4 link missing",
		"a/.cursor/rules/x.mdc read", "a/GEMINI.md read", "big/AGENTS.md unknown too-large", "broken/AGENTS.md unknown unreadable"}
	if got := mentionLines(files); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	linked := view.ReadInstructionPaths(fstest.MapFS{"AGENTS.md": text("`AGENTS.md`"), "CLAUDE.md": {Mode: fs.ModeSymlink, Data: []byte("AGENTS.md")}})
	want = []string{"AGENTS.md read", "AGENTS.md:1 code present file AGENTS.md", "CLAUDE.md read", "CLAUDE.md:1 code present file AGENTS.md"}
	if got := mentionLines(linked); !slices.Equal(got, want) {
		t.Errorf("a linked file: got %q, want %q", got, want)
	}
	if got := view.ReadInstructionPaths(fstest.MapFS{}); got == nil || len(got) != 0 {
		t.Errorf("an empty tree: %#v", got)
	}
}

// The record is what commonmark.js and git ls-tree say about testdata/instructions, written by
// calibration/oracles/lang-library/lp2-75c/oracle.py --record.
func TestInstructionPathsAgreeWithTreeListing(t *testing.T) {
	src, err := os.ReadFile("testdata/instructions-native.json")
	if err != nil {
		t.Fatal(err)
	}
	var record struct{ Entries []string }
	if err := json.Unmarshal(src, &record); err != nil {
		t.Fatal(err)
	}
	got := mentionLines(view.ReadInstructionPaths(os.DirFS("testdata/instructions")))
	slices.Sort(got)
	slices.Sort(record.Entries)
	if !slices.Equal(got, record.Entries) {
		t.Errorf("got\n%q\nnative\n%q", got, record.Entries)
	}
}
