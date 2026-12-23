package view_test

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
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
		"markdown README.md 1:1 linked a.go true",
		"markdown README.md 2:1 unknown target-not-in-tree false",
		"markdown README.md 3:1 unknown directory-target false",
		"markdown README.md 4:1 unknown target-not-in-tree false",
		"markdown README.md 5:1 unknown target-not-in-tree false",
		"markdown README.md 6:1 linked big.bin false",
		"markdown README.md 6:14 unknown target-not-in-tree false",
		"markdown README.md 7:1 unknown unreadable false",
		"markdown README.md 7:15 unknown unreadable false",
		"markdown README.md 8:12 linked README.md false",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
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
