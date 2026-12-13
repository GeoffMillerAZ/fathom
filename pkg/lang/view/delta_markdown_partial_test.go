package view_test

import (
	"sort"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// LX-74f: a side whose headings held in lists read "container-heading" is read
// in part. These are controls 11 to 13 and 16 to 18 of the design note, as
// corrected under T146-R2 and narrowed to the exact core under T148.
func TestMarkdownDeltaReadsSideInPart(t *testing.T) {
	entries := func(doc view.DeltaDoc) []string {
		var out []string
		for _, entry := range doc.Entries {
			out = append(out, entry.Kind+" "+entry.Identity.Name)
		}
		sort.Strings(out)
		return out
	}
	same := func(t *testing.T, got, want []string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("entries %q, want %q", got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("entries %q, want %q", got, want)
			}
		}
	}
	residuals := func(t *testing.T, doc view.DeltaDoc, want map[string][2]int) {
		t.Helper()
		got := markdownSymbolResiduals(doc)
		if len(got) != len(want) {
			t.Fatalf("residuals %v, want %v", got, want)
		}
		for reason, counts := range want {
			if got[reason] != counts {
				t.Fatalf("residuals %v, want %v", got, want)
			}
		}
	}
	t.Run("sections around a list heading are answered", func(t *testing.T) {
		before := "# Log\n\n## 1.0\n\n- note\n  ### Inner\n\n## 0.9\n\nold\n"
		after := "# Log\n\n## 1.0\n\n- note\n  ### Inner\n\n## 0.9\n\nnew\n"
		doc, _ := markdownPathCase(t, before, after)
		same(t, entries(doc), []string{"changed 0.9"})
		// Inner under rule 1; 1.0 meets the list, so its unit reads no-fingerprint.
		residuals(t, doc, map[string][2]int{"no-fingerprint": {2, 2}})
	})
	t.Run("control 11: a name shared by document headings and a list heading answers nothing", func(t *testing.T) {
		src := "# T\n\n## X\n\na\n\n## X\n\nb\n\n## N\n\n- i\n  ## X\n"
		doc, _ := markdownPathCase(t, src, src)
		same(t, entries(doc), nil)
		residuals(t, doc, map[string][2]int{"no-fingerprint": {4, 4}})
	})
	t.Run("control 12: a list heading on one side suppresses its name on both", func(t *testing.T) {
		before := "# T\n\n## Y\n\ny\n"
		after := "# T\n\n## N\n\n- i\n  ## Y\n"
		doc, _ := markdownPathCase(t, before, after)
		// Y on both sides under rule 1; N meets the list, so it is withheld, not added.
		same(t, entries(doc), nil)
		residuals(t, doc, map[string][2]int{"no-fingerprint": {1, 2}})
	})
	t.Run("control 13: two children under a withheld heading and one under an exact one", func(t *testing.T) {
		src := "# C\n\n## 1.0\n\n- note\n  ### Inner\n\n### Fixed\n\na\n\n## 0.9\n\n### Fixed\n\nb\n"
		doc, _ := markdownPathCase(t, src, src)
		same(t, entries(doc), nil)
		// Inner (rule 1) and 1.0 (rule 2) no-fingerprint; Fixed under 1.0 fails the
		// ancestor match; Fixed under 0.9 is a clean pair and makes no entry.
		residuals(t, doc, map[string][2]int{"no-fingerprint": {2, 2}, "unknown-identity": {1, 1}})
	})
	t.Run("control 16: a list heading on one side, its document namesake renamed", func(t *testing.T) {
		before := "# T\n\n## X\n\nx body\n\n## Notes\n\n- item\n  ## X\n"
		after := "# T\n\n## Y\n\nx body\n\n## Notes\n\n- item\n"
		doc, _ := markdownPathCase(t, before, after)
		same(t, entries(doc), []string{"added Y"})
		residuals(t, doc, map[string][2]int{"no-fingerprint": {3, 1}})
	})
	t.Run("control 17: a list heading above a later section makes it a candidate", func(t *testing.T) {
		src := "## A\n\n- item\n  # Big\n\n### Later\n\ntext\n"
		doc, _ := markdownPathCase(t, src, src)
		same(t, entries(doc), nil)
		residuals(t, doc, map[string][2]int{"no-fingerprint": {2, 2}, "unknown-identity": {1, 1}})
	})
	t.Run("control 18: a candidate on one side and its core counterpart on the other", func(t *testing.T) {
		before := "## A\n\n- item\n  # Big\n\n### Later\n\ntext\n"
		after := "## A\n\n- item\n\n### Later\n\ntext changed\n"
		doc, _ := markdownPathCase(t, before, after)
		same(t, entries(doc), nil)
		residuals(t, doc, map[string][2]int{"no-fingerprint": {2, 1}, "unknown-identity": {1, 1}})
	})
	t.Run("a side with list headings and no exact section is rejected as today", func(t *testing.T) {
		before := "- a\n  ## In\n"
		after := "# T\n\nt\n"
		doc, _ := markdownPathCase(t, before, after)
		same(t, entries(doc), nil)
		residuals(t, doc, map[string][2]int{"no-fingerprint": {1, 1}})
	})
}

// Control 10: an authored result that marks a section while giving it a node,
// or carries another withheld value beside the marker, is rejected as today.
func TestMarkdownDeltaRejectsMalformedPartialSide(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	src := "# Log\n\n## 1.0\n\n- note\n  ### Inner\n\n## 0.9\n\nold\n"
	read := func() lang.Result {
		result, err := reader.Extract(t.Context(), lang.File{Path: "sample.md", Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	for name, edit := range map[string]func(*lang.Symbol, lang.Symbol){
		"a marked section with a node": func(s *lang.Symbol, exact lang.Symbol) {
			if s.FingerprintWithheld == "container-heading" {
				s.Node = exact.Node
			}
		},
		"a marked section with a fingerprint": func(s *lang.Symbol, exact lang.Symbol) {
			if s.FingerprintWithheld == "container-heading" {
				s.SignatureFingerprint = exact.SignatureFingerprint
			}
		},
		"another withheld value": func(s *lang.Symbol, _ lang.Symbol) {
			if s.FingerprintWithheld == "no-exact-node" {
				s.FingerprintWithheld = "field"
			}
		},
		"lines that do not tile": func(s *lang.Symbol, _ lang.Symbol) {
			if s.FingerprintWithheld == "container-heading" {
				s.EndLine--
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			before := read()
			var exact lang.Symbol
			for _, symbol := range before.Symbols {
				if symbol.Node != nil {
					exact = symbol
				}
			}
			for i := range before.Symbols {
				edit(&before.Symbols[i], exact)
			}
			doc := view.Delta("sample.md", before, read(), view.Sources{Before: []byte(src), After: []byte(src)})
			if len(doc.Entries) != 0 {
				t.Fatalf("a malformed side must be rejected: %+v", doc.Entries)
			}
			got := markdownSymbolResiduals(doc)
			if got["no-fingerprint"] != [2]int{len(before.Symbols), len(before.Symbols)} || len(got) != 1 {
				t.Fatalf("want today's rejection, got %v", got)
			}
		})
	}
}
