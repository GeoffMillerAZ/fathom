package extractor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

type cssSpan struct {
	Name    string `json:"name"`
	Line    int    `json:"line"`
	EndLine int    `json:"end_line"`
}

var cssSpaces = regexp.MustCompile(`\s+`)

// testdata/css_spans/postcss.json holds what postcss 8.5.35 answered for the
// seeded files (calibration/oracles/lang-library/lp2-154/record.js). Every
// selector and custom property postcss lists has the same first and last
// line, or the file reads incomplete.
func TestCSSSpansAgreeWithPostCSS(t *testing.T) {
	dir := filepath.Join("testdata", "css_spans")
	raw, err := os.ReadFile(filepath.Join(dir, "postcss.json"))
	if err != nil {
		t.Fatal(err)
	}
	var recorded map[string][]cssSpan
	if err := json.Unmarshal(raw, &recorded); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.css"))
	if err != nil || len(files) != len(recorded) || len(files) == 0 {
		t.Fatalf("%d seeded files, %d recorded answers, err %v", len(files), len(recorded), err)
	}
	e, err := NewTSExtractor("css")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	// The files that must read incomplete. Every other one must not.
	broken := map[string]bool{"broken.css": true, "nested-parent.css": true}
	for _, path := range files {
		file := filepath.Base(path)
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		nodes, why, err := e.ExtractReport("svc", file, src)
		if err != nil {
			t.Fatal(err)
		}
		if (why != "") != broken[file] {
			t.Errorf("%s: incomplete %q, want incomplete %v", file, why, broken[file])
		}
		var ours []cssSpan
		for _, n := range nodes {
			if n.Kind == "CSSModule" || n.Kind == "CSSKeyframes" {
				continue
			}
			if strings.Contains(n.Name, "/*") {
				t.Errorf("%s: comment text in the name at line %d", file, n.Line)
			}
			ours = append(ours, cssSpan{cssSpaces.ReplaceAllString(n.Name, " "), n.Line, n.EndLine})
		}
		for _, want := range recorded[file] {
			if i := slices.Index(ours, want); i >= 0 {
				ours = slices.Delete(ours, i, i+1)
			} else if why == "" {
				t.Errorf("%s: %+v is not listed", file, want)
			}
		}
		for _, got := range ours {
			if why == "" || slices.ContainsFunc(recorded[file], func(w cssSpan) bool { return w.Name == got.Name }) {
				t.Errorf("%s: %+v does not agree with postcss", file, got)
			}
		}
	}
}

func TestCSSSpansCommentsLeaveNames(t *testing.T) {
	for in, want := range map[string]string{
		".a /* n */ > .b":  ".a   > .b",
		`[data-x="/*"]`:    `[data-x="/*"]`,
		`.a\/* .b`:         `.a\/* .b`,
		".a /* unclosed":   ".a",
		"/* lead */ .only": ".only",
	} {
		if got := cssWithoutComments(in); got != want {
			t.Errorf("cssWithoutComments(%q) = %q, want %q", in, got, want)
		}
	}
}
