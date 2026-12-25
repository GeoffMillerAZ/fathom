package extractor_test

import (
	"reflect"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

func TestMarkdownLocalLinks(t *testing.T) {
	src := "---\nk: v\n---\n# T\n\n" +
		"[a](b%20c.go#L1) [**d**](/top/) [![i](p.png)](e.md?q=1)\n" +
		"[r][ref] [](f) [x](#here) [y](https://example.com) [z](//host/p) [up](../../o)\n" +
		"<a href=\"g.txt\">g</a> <img src=\"h.png\">\n\n" +
		"<!-- <a href=\"no\"> <img src=\"no\"> -->\n\n`[c](code)`\n\n[ref]: ../r.md\n"
	links, _, images := extractor.MarkdownLocalLinks("docs/x.md", []byte(src))
	if images != 2 {
		t.Errorf("images = %d, want 2", images)
	}
	type row struct {
		text, target             string
		fragment, outside, slash bool
	}
	var got []row
	for _, l := range links {
		got = append(got, row{src[l.Start:l.End], l.Target, l.Fragment, l.Outside, l.Slash})
	}
	want := []row{
		{text: "[a](b%20c.go#L1)", target: "docs/b c.go", fragment: true},
		{text: "[**d**](/top/)", target: "top", slash: true},
		{text: "[![i](p.png)](e.md?q=1)", target: "docs/e.md"},
		{text: "[r][ref]", target: "r.md"},
		{text: "[](f)", target: "docs/f"},
		{text: "[x](#here)", target: "docs/x.md", fragment: true},
		{text: "[up](../../o)", outside: true},
		{text: "<a href=\"g.txt\"", target: "docs/g.txt"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}
