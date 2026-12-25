package view_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestMarkdownLinks(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	src := "[a](a.go#L1)\n[b](gone.md)\n[c](sub)\n[d](../out)\n[e](a.go/)\n[f](big.bin) [g](deep)\n" +
		"[h](locked/x) [i](odd)\n![j](a.go) [k](/README.md)\n"
	doc, err := reader.Extract(t.Context(), lang.File{Path: "README.md", Src: []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	if doc.MarkdownImages != 1 {
		t.Errorf("images = %d, want 1", doc.MarkdownImages)
	}
	links := view.Links([]view.FileResult{
		{Path: "README.md", Result: doc}, {Path: "a.go"}, {Path: "sub/b.go"},
		{Path: "big.bin", Err: "file-byte-limit"}, {Path: "locked", Err: "unreadable"}, {Path: "odd", Err: "not-regular"},
	})
	var got []string
	for _, l := range links {
		to := l.Reason
		if l.To != nil {
			to = l.To.Path
		}
		got = append(got, fmt.Sprintf("%s %s %d:%d %s %s %t", l.Family, l.From.Path, l.Line, l.Range.Col, l.Status, to, l.Fragment))
	}
	want := []string{
		"markdown README.md 1:1 unknown not-markdown true",
		"markdown README.md 1:1 linked a.go true",
		"markdown README.md 2:1 missing target-not-in-tree false",
		"markdown README.md 3:1 unknown directory-target false",
		"markdown README.md 4:1 unknown outside-tree false",
		"markdown README.md 5:1 unknown target-not-in-tree false",
		"markdown README.md 6:1 linked big.bin false",
		"markdown README.md 6:14 missing target-not-in-tree false",
		"markdown README.md 7:1 unknown unreadable false",
		"markdown README.md 7:15 unknown unreadable false",
		"markdown README.md 8:12 linked README.md false",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// Twenty anchors that hold and twelve that do not, then the cases that stay
// unknown.
func TestLinksAnchors(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	read := func(name, src string) view.FileResult {
		doc, err := reader.Extract(t.Context(), lang.File{Path: name, Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		return view.FileResult{Path: name, Result: doc}
	}
	other := "# Title\n\n## Set up\n\n## Set up\n\n## Set up-1\n\n> ## In a quote\n\n- ## In a list\n\n" +
		"## `code` &amp; *stress* ![alt](x.png) <b>bold</b>\n\nSetext\nheading\n---\n\n## Caf\u00e9 na\u0131ve 2.0!\n\n" +
		"<a name=\"Named\"></a> <span id='spanned'>x</span>\n\n<div\n  id=multi>\n</div>\n\n" +
		"<!-- <a name=\"hidden\"></a> -->\n\n```\n## Fenced\n```\n"
	good := []string{
		"o.md#title", "o.md#set-up", "o.md#set-up-1", "o.md#set-up-1-1", "o.md#in-a-quote", "o.md#in-a-list",
		"o.md#code--stress--bold", "o.md#setextheading", "o.md#caf\u00e9-na\u0131ve-20", "o.md#caf%C3%A9-na%C4%B1ve-20",
		"o.md#Named", "o.md#spanned", "o.md#multi", "o.md#Title", "o.md#TOP", "./o.md#set-up", "/o.md#title",
		"#local", "#local-1", "o.md?plain=1#title",
	}
	bad := []string{
		"o.md#titles", "o.md#set-up-2", "o.md#hidden", "o.md#fenced", "o.md#alt", "o.md#named-x", "o.md#in-a-quote-1",
		"o.md#setext-heading", "o.md#code", "#nowhere", "#local-2", "./o.md#gone",
	}
	unknown := map[string]string{
		"a.go#L1": "not-markdown", "o.md#L3-L4": "line-anchor", "gone.md#x": "target-not-in-tree",
		"big.md#x": "unreadable", "sub#x": "directory-target", "../o.md#x": "outside-tree",
		"site/p.md#x": "site-route",
	}
	src := "# Local\n\n## Local\n\n"
	for _, dest := range slices.Concat(good, bad, slices.Sorted(maps.Keys(unknown))) {
		src += "[x](" + dest + ")\n"
	}
	links := view.Links([]view.FileResult{
		read("README.md", src), read("o.md", other), read("site/p.md", "# P\n"), {Path: "site/mkdocs.yml"},
		{Path: "a.go"}, {Path: "sub/b.go"}, {Path: "big.md", Err: "file-byte-limit"},
	})
	byLine := map[int]view.Link{}
	missing := 0
	for _, l := range links {
		if l.Edge == "anchor" {
			byLine[l.Line] = l
			if l.Status == "missing" {
				missing++
			}
		}
	}
	line := 5
	for _, dest := range good {
		if l := byLine[line]; l.Status != "linked" || l.To == nil || l.To.Key == "" {
			t.Errorf("%s: %s %s, want linked", dest, l.Status, l.Reason)
		}
		line++
	}
	for _, dest := range bad {
		if l := byLine[line]; l.Status != "missing" || l.Target == nil || l.Target.Key == "" {
			t.Errorf("%s: %s %s, want missing", dest, l.Status, l.Reason)
		}
		line++
	}
	for _, dest := range slices.Sorted(maps.Keys(unknown)) {
		if l := byLine[line]; l.Status != "unknown" || l.Reason != unknown[dest] {
			t.Errorf("%s: %s %s, want unknown %s", dest, l.Status, l.Reason, unknown[dest])
		}
		line++
	}
	if missing != 12 || len(good) != 20 {
		t.Errorf("missing = %d, good = %d, want 12 and 20", missing, len(good))
	}
	// A text fragment directive quotes words of the page. It is no part of the
	// anchor, and alone it names none.
	var got []string
	for _, l := range view.Links([]view.FileResult{
		read("README.md", "[a](o.md#title:~:text=some,words)\n[b](o.md#gone%3A~%3Atext=words)\n[c](o.md#:~:text=words)\n[d](#:~:text=words)\n"),
		read("o.md", other),
	}) {
		if l.Edge != "anchor" {
			continue
		}
		end := l.To
		if end == nil {
			end = l.Target
		}
		got = append(got, fmt.Sprintf("%d %s %s", l.Line, l.Status, end.Key))
	}
	if want := []string{"1 linked title", "2 missing gone"}; !reflect.DeepEqual(got, want) {
		t.Errorf("text fragments: got %q, want %q", got, want)
	}
}

// The committed record of calibration/oracles/lang-library/lp2-47a holds the
// bar of row LP2-47a against lychee run offline. Agreeing pairs are counts. A
// pair that differs names a file, the path, lychee's verdict and whether this
// repository linked it.
func TestMarkdownLinksAgreeWithLycheeRecord(t *testing.T) {
	raw, err := os.ReadFile("../../../calibration/oracles/lang-library/lp2-47a/record.json")
	if err != nil {
		t.Fatal(err)
	}
	var subjects []struct {
		Subject, SHA      string
		Skipped           int `json:"markdown_files_skipped"`
		Markdown          int `json:"linked_markdown"`
		Other             int `json:"linked_other"`
		Broken, Directory int
		Differ            [][]any
	}
	if err := json.Unmarshal(raw, &subjects); err != nil {
		t.Fatal(err)
	}
	var native, linked, agreed, notMarkdown, broken, brokenLinked int
	for _, s := range subjects {
		if len(s.SHA) != 40 || s.Skipped != 0 {
			t.Errorf("%s: sha %q, %d Markdown files skipped", s.Subject, s.SHA, s.Skipped)
		}
		same := s.Markdown + s.Other
		native, linked, agreed = native+same, linked+same, agreed+same
		notMarkdown, broken = notMarkdown+s.Other, broken+s.Broken
		for _, p := range s.Differ {
			target, kind, isLinked := p[1].(string), p[2].(string), p[3].(bool)
			if isLinked {
				linked++
			}
			switch kind {
			case "file":
				native++
				if lower := strings.ToLower(target); !strings.HasSuffix(lower, ".md") && !strings.HasSuffix(lower, ".mdx") {
					notMarkdown++
				}
			case "broken":
				broken++
				if isLinked {
					brokenLinked++
				}
			}
		}
	}
	if len(subjects) < 3 || native < 500 || notMarkdown < 50 || broken < 20 || brokenLinked != 0 ||
		agreed != linked || float64(agreed) < 0.95*float64(native) {
		t.Errorf("bar unmet: %d subjects, %d native (%d not Markdown), %d linked, %d agreeing, %d broken (%d linked)",
			len(subjects), native, notMarkdown, linked, agreed, broken, brokenLinked)
	}
}
