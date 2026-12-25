package view_test

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// htmlIDs counts the ids of the parsed tree of a page, outside templates.
func htmlIDs(t *testing.T, src string) map[string]int {
	t.Helper()
	root, err := html.ParseWithOptions(strings.NewReader(src), html.ParseOptionEnableScripting(false))
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]int{}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		for _, a := range n.Attr {
			if a.Key == "id" && a.Namespace == "" && a.Val != "" {
				ids[a.Val]++
			}
		}
		if n.Type == html.ElementNode && n.Data == "template" {
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return ids
}

func htmlRows(pages map[string]string, other ...string) []string {
	var files []view.FileResult
	for _, name := range slices.Sorted(maps.Keys(pages)) {
		files = append(files, view.FileResult{Path: name, Src: []byte(pages[name])})
	}
	for _, name := range other {
		files = append(files, view.FileResult{Path: name})
	}
	var rows []string
	for _, l := range view.Links(files) {
		if l.Family != "html" {
			continue
		}
		row := fmt.Sprintf("%s:%d %s %s", l.From.Path, l.Line, l.Edge, l.Status)
		for _, end := range []*view.LinkEnd{l.To, l.Target} {
			if end != nil {
				row += " " + end.Path + "#" + end.Key
			}
		}
		if l.Reason != "" && l.Status == "unknown" {
			row += " " + l.Reason
		}
		rows = append(rows, row)
	}
	slices.Sort(rows)
	return rows
}

func TestHTMLPageLinks(t *testing.T) {
	var page bytes.Buffer
	var want, other []string
	line := 0
	emit := func(markup string, rows ...string) {
		line++
		page.WriteString(markup + "\n")
		for _, row := range rows {
			want = append(want, fmt.Sprintf("site/p/index.html:%d %s", line, row))
		}
	}
	const self = "site/p/index.html#"
	emit("<!doctype html><html><body>")
	for i := range 15 {
		id := fmt.Sprintf("f%d", i)
		emit(fmt.Sprintf(`<input id="%s">`, id))
		emit(fmt.Sprintf(`<label for="%s">x</label>`, id), "labels linked "+self+id)
		emit(fmt.Sprintf(`<a href="#%s">x</a>`, id), "anchor linked "+self+id)
	}
	for i := range 4 {
		emit(fmt.Sprintf(`<label for="no%d">x</label>`, i), fmt.Sprintf("labels missing %sno%d", self, i))
		emit(fmt.Sprintf(`<a href="#gone%d">x</a>`, i), fmt.Sprintf("anchor missing %sgone%d", self, i))
	}
	emit(`<p aria-labelledby="f0 lost0" aria-describedby=" f1	lost1 ">x</p>`,
		"labels linked "+self+"f0", "labels missing "+self+"lost0",
		"describes linked "+self+"f1", "describes missing "+self+"lost1")
	emit(`<p aria-controls="f2 F2 lost2">x</p>`,
		"controls linked "+self+"f2", "controls missing "+self+"F2", "controls missing "+self+"lost2")
	for i := range 5 {
		emit(fmt.Sprintf(`<b id="f%d"></b>`, i), fmt.Sprintf("duplicate-id linked %sf%d", self, i))
	}
	emit(`<i id="a&amp;b"></i><svg viewBox="0 0 1 1"><circle id="dot"/><style/><g id="after"></g></svg>`)
	emit(`<a href="#a&amp;b">x</a><a href="#dot">x</a><a href="#after">x</a>`,
		"anchor linked "+self+"a&b", "anchor linked "+self+"dot", "anchor linked "+self+"after")
	emit(`<template><i id="inside"></i><i id="f9"></i><a href="#f0">x</a></template>`, "anchor unknown inside-template")
	emit(`<a href="#inside">x</a>`, "anchor missing "+self+"inside")
	for i := range 8 {
		emit(fmt.Sprintf(`<img src="img/none%d.png">`, i), fmt.Sprintf("asset missing site/p/img/none%d.png#", i))
	}
	for i := range 6 {
		other = append(other, fmt.Sprintf("site/p/img/ok%d.png", i))
		emit(fmt.Sprintf(`<img src="img/ok%d.png?v=1#x">`, i), fmt.Sprintf("asset linked site/p/img/ok%d.png#", i))
	}
	other = append(other, "site/a b.css")
	emit(`<link href="../a%20b.css">`, "asset linked site/a b.css#")
	emit(`<a href="/root.html">x</a>`, "asset unknown root-relative")
	emit(`<a href="../../../x.html">x</a>`, "asset unknown outside-tree")
	emit(`<a href="img/">x</a>`, "asset unknown directory-target")
	emit(`<a href="${u}">x</a>`, "asset unknown built-at-run-time")
	emit(`<a href="">x</a><a href="#">x</a><a href="#TOP">x</a><a href="#:~:text=a">x</a>`)
	emit(`<a href="https://example.com/a">x</a><a href="//example.com/a">x</a><a href="mailto:a">x</a><img src="data:,x">`)

	got := htmlRows(map[string]string{"site/p/index.html": page.String()}, other...)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("rows\ngot:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if len(want) < 60 {
		t.Errorf("only %d references", len(want))
	}
	count := func(part string) (n int) {
		for _, row := range got {
			if strings.Contains(row, part) {
				n++
			}
		}
		return n
	}
	if d, dup, files := count(" missing "+self), count("duplicate-id"), count("asset missing"); d < 12 || dup != 5 || files != 8 {
		t.Errorf("seeded %d dangling, %d duplicates, %d missing files", d, dup, files)
	}
	ids := htmlIDs(t, page.String())
	for _, row := range got {
		f := strings.Fields(row)
		id, ok := strings.CutPrefix(f[len(f)-1], self)
		if !ok {
			continue
		}
		if wantIDs := map[bool]bool{true: ids[id] > 0, false: ids[id] == 0}[f[2] == "linked"]; !wantIDs {
			t.Errorf("tree disagrees: %s", row)
		}
		if f[1] == "duplicate-id" && ids[id] != 2 {
			t.Errorf("tree has %d of %s", ids[id], id)
		}
	}

	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"script", `<script>x()</script><i id=a></i><a href="#a"></a><a href="#b"></a><img src=no.png>`,
			[]string{"p.htm:1 anchor linked p.htm#a", "p.htm:1 anchor unknown script-may-add-id", "p.htm:1 asset missing no.png#"}},
		{"handler", `<p onclick="x()" aria-controls=b></p>`, []string{"p.htm:1 controls unknown script-may-add-id"}},
		{"data block", `<script type="application/ld+json">{}</script><label for=b></label>`, []string{"p.htm:1 labels missing p.htm#b"}},
		{"base", `<base href="/x/"><a href="#b"></a><img src=a.png>`,
			[]string{"p.htm:1 anchor unknown base-element", "p.htm:1 asset unknown base-element"}},
		{"template action", "<i id=\"{{.ID}}\"></i><label for=b></label>\n<a href=\"{{.URL}}\"></a>\n<p aria-controls=\"{{ .C }}\"></p>",
			[]string{"p.htm:1 labels unknown template-action", "p.htm:2 asset unknown template-action", "p.htm:3 controls unknown template-action"}},
		{"jinja include", `{% include "ids.html" %}<label for=b></label><i id=a></i><i id=a></i>`,
			[]string{"p.htm:1 duplicate-id unknown template-action", "p.htm:1 labels unknown template-action"}},
		{"erb include", `<% render "ids" %><a href="#b"></a>`, []string{"p.htm:1 anchor unknown template-action"}},
		{"template values", "<label for=\"{% x %}\"></label>\n<a href=\"#<%= x %>\"></a>\n<a href=\"<%= u %>\"></a>",
			[]string{"p.htm:1 labels unknown template-action", "p.htm:2 anchor unknown template-action", "p.htm:3 asset unknown template-action"}},
		{"run-time values", "<a href=\"#${x}\"></a>\n<p aria-controls=\"${a} b\"></p>",
			[]string{"p.htm:1 anchor unknown built-at-run-time", "p.htm:2 controls unknown built-at-run-time"}},
		{"run-time id", `<i id="${x}"></i><label for=b></label>`, []string{"p.htm:1 labels unknown built-at-run-time"}},
		{"output", `<output for="a b"></output><i id=a></i>`, []string{"p.htm:1 labels linked p.htm#a", "p.htm:1 labels missing p.htm#b"}},
		{"noscript", `<noscript><img src=no.png></noscript>`, []string{"p.htm:1 asset missing no.png#"}},
	} {
		if got := htmlRows(map[string]string{"p.htm": tc.src}); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %q", tc.name, got)
		}
	}
	unread := view.Links([]view.FileResult{{Path: "p.html", Err: "file-byte-limit"}})
	if len(unread) != 1 || unread[0].Status != "unknown" || unread[0].Reason != "unreadable" {
		t.Errorf("unread page: %+v", unread)
	}
	if !view.NeedsSource("a.htm") || !view.NeedsSource("a.HTML") {
		t.Error("html pages need their bytes")
	}
}
