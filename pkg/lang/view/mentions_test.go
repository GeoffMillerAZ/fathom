package view_test

import (
	"context"
	"fmt"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func mentionTree(files map[string]string) fstest.MapFS {
	out := fstest.MapFS{}
	for name, src := range files {
		out[name] = &fstest.MapFile{Data: []byte(src)}
	}
	return out
}

// spanLines gives one line per span: its text read back through the range, then the answer.
// Disambiguators are left out.
func spanLines(tree fstest.MapFS, got view.MentionResult) []string {
	out := []string{}
	for _, m := range got.Mentions {
		line := fmt.Sprintf("%s:%d:%d %s %s %s", m.Path, m.Range.Line, m.Range.Col,
			tree[m.Path].Data[m.Range.StartByte:m.Range.EndByte], m.Status, m.Reason)
		for _, c := range m.Candidates {
			address, _, _ := strings.Cut(c.Address, "~")
			line += fmt.Sprintf(" %s@%d", address, c.Line)
		}
		out = append(out, line)
	}
	return out
}

func TestMentionsMatchWholeSpans(t *testing.T) {
	tree := mentionTree(map[string]string{
		"a/a.go":   "package a\n\ntype T struct{ F int }\n\nfunc (t *T) Do() {}\n\nfunc Run() {}\n",
		"b/b.go":   "package b\n\nfunc Run() {}\n",
		"m.py":     "class C:\n    def go(self): pass\n",
		"w.ts":     "export class W { open() {} }\nexport const limit = 1;\n",
		"skip.txt": "class Run {}\n",
		"doc.md": "Run and `Run` and `Run()`\n" + // 1
			"`a.Run` `a.Run(ctx, f(1))` `T.Do` `Do` `T.F`\n" + // 2
			"``C.go()`` ` limit ` `W.open`\n" + // 3
			"`Missing` `a.Missing` `go run ./x` `Run().x` `a.T.Do` `Run(` `*T` `Run()()` `T.`\n" + // 4
			"\n```go\nRun() // `Run`\n```\n\n    `Run`\n\n" +
			"> * quoted `C`\n",
		"front.md": "---\r\ntitle: `Run`\r\n---\r\n\r\n# Título `Run`\r\n",
	})
	got := view.ResolveMentions(context.Background(), tree, view.TreeOptions{})
	want := []string{
		"doc.md:1:10 Run candidate  a/a.go#a.Run@7 b/b.go#b.Run@3",
		"doc.md:1:20 Run() candidate  a/a.go#a.Run@7 b/b.go#b.Run@3",
		"doc.md:2:2 a.Run candidate  a/a.go#a.Run@7",
		"doc.md:2:10 a.Run(ctx, f(1)) candidate  a/a.go#a.Run@7",
		"doc.md:2:29 T.Do candidate  a/a.go#T.T.Do@5",
		"doc.md:2:36 Do candidate  a/a.go#T.T.Do@5",
		"doc.md:2:41 T.F candidate  a/a.go#T.T.F@3",
		"doc.md:3:3 C.go() candidate  m.py#m.C.go@2",
		"doc.md:3:14 limit candidate  w.ts#w.limit@2",
		"doc.md:3:23 W.open candidate  w.ts#w.W.open@1",
		"doc.md:4:2 Missing unknown no-symbol",
		"doc.md:4:12 a.Missing unknown no-symbol",
		"doc.md:4:24 go run ./x unknown not-a-name",
		"doc.md:4:37 Run().x unknown not-a-name",
		"doc.md:4:47 a.T.Do unknown not-a-name",
		"doc.md:4:56 Run( unknown not-a-name",
		"doc.md:4:63 *T unknown not-a-name",
		"doc.md:4:68 Run()() unknown not-a-name",
		"doc.md:4:78 T. unknown not-a-name",
		"doc.md:12:13 C candidate  m.py#m.C@1",
		"front.md:5:12 Run candidate  a/a.go#a.Run@7 b/b.go#b.Run@3",
	}
	if lines := spanLines(tree, got); !reflect.DeepEqual(lines, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	if got.FilesRead != 6 || len(got.Skipped) != 1 || got.Skipped[0] != (view.TreeSkip{Path: "skip.txt", Reason: view.SkipUnmeasuredDialect}) {
		t.Errorf("%d files read, skipped %+v", got.FilesRead, got.Skipped)
	}
	if again := view.ResolveMentions(context.Background(), tree, view.TreeOptions{Workers: 1}); !reflect.DeepEqual(again, got) {
		t.Error("a rerun differs")
	}
}

// A span with no candidate, and a candidate list that may be short, both say a code file was not read.
func TestMentionsUnreadCodeIsUnknown(t *testing.T) {
	for name, extra := range map[string]*fstest.MapFile{
		"a.java":   {Data: []byte("class Gone {}\n")},
		"a.RS":     {Data: []byte("fn Gone() {}\n")},
		"a.pyw":    {Data: []byte("def Gone(): pass\n")},
		"link.c":   {Mode: fs.ModeSymlink, Data: []byte("a.go")},
		"broke.js": {Data: []byte("function (\n")},
		"broke.ts": {Data: []byte("function (\n")},
		"a.sh":     {Data: []byte("Gone() { :; }\n")},
		"big.go":   {Data: []byte("package a\n" + strings.Repeat("// filler\n", 100))},
		"bin.py":   {Data: []byte("a\x00b")},
		"link.ts":  {Mode: fs.ModeSymlink},
		"linkdir":  {Mode: fs.ModeSymlink},
		"notes.md": nil,
		"api.v2":   {Mode: fs.ModeSymlink, Data: []byte("sub")},
		"gone.txt": {Mode: fs.ModeSymlink, Data: []byte("nowhere")},
		"pic.png":  {Mode: fs.ModeSymlink, Data: []byte("a.go")},
		"tool":     {Mode: fs.ModeSymlink, Data: []byte("a.go")},
	} {
		tree := mentionTree(map[string]string{"a.go": "package a\n\nfunc Run() {}\n", "doc.md": "`Run` `Gone` `x y`\n", "sub/b.go": "package b\n"})
		want := []string{"candidate ", "unknown no-symbol", "unknown not-a-name"}
		if extra != nil {
			tree[name] = extra
			if name != "pic.png" && name != "tool" {
				want = []string{"candidate unread-code", "unknown unread-code", "unknown not-a-name"}
			}
		}
		var got []string
		result := view.ResolveMentions(context.Background(), tree, view.TreeOptions{MaxFileBytes: 200})
		for _, m := range result.Mentions {
			got = append(got, m.Status+" "+m.Reason)
			if m.Candidates == nil {
				t.Errorf("%s: a null candidate list", name)
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %q, want %q, skipped %+v", name, got, want, result.Skipped)
		}
	}
	if got := view.ResolveMentions(context.Background(), nil, view.TreeOptions{}); got.Mentions == nil || len(got.Skipped) != 1 {
		t.Errorf("a refused tree reads %+v", got)
	}
}

// JavaScript is read as TypeScript is, so its symbols are candidates.
func TestMentionsReadJavaScript(t *testing.T) {
	tree := mentionTree(map[string]string{
		"doc.md": "Call `startServer` and `Widget`.\n",
		"a.js":   "export function startServer() {}\n",
		"w.jsx":  "export class Widget {}\n",
		"m.mjs":  "export function startServer() {}\n",
		"c.cjs":  "class Widget {}\n",
	})
	got := view.ResolveMentions(context.Background(), tree, view.TreeOptions{})
	want := []string{
		"doc.md:1:7 startServer candidate  a.js#a.startServer@1 m.mjs#m.startServer@1",
		"doc.md:1:25 Widget candidate  c.cjs#c.Widget@1 w.jsx#w.Widget@1",
	}
	if lines := spanLines(tree, got); !reflect.DeepEqual(lines, want) || len(got.Skipped) != 0 {
		t.Errorf("got %q, skipped %+v", lines, got.Skipped)
	}
}
