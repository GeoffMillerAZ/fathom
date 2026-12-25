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

func TestMarkdownLocalDestinationEscapes(t *testing.T) {
	src := "# T\n\n" +
		"[a](#a\\_b) [b](c\\_d.md) [c][r] [d](<g\\_h.md>) [e](i&#95;j.md)\n\n" +
		"<a href=\"k\\_l\">h</a>\n\n" +
		"[r]: e\\_f.md\n"
	links, _, _ := extractor.MarkdownLocalLinks("docs/x.md", []byte(src))
	type row struct {
		target, fragmentText string
		fragment             bool
	}
	var got []row
	for _, l := range links {
		got = append(got, row{l.Target, l.FragmentText, l.Fragment})
	}
	want := []row{
		{target: "docs/x.md", fragmentText: "a_b", fragment: true},
		{target: "docs/c_d.md"},
		{target: "docs/e_f.md"},
		{target: "docs/g_h.md"},
		{target: "docs/i_j.md"},
		{target: "docs/k\\_l"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}
