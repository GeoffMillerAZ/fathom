package lang_test

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The reader-level Markdown golden's case with a heading in a list (LX-74f,
// amending LX-NOTE-74a A6); the existing golden is unchanged.
const markdownContainerGoldenSource = "# Log\n\n## 1.0\n\n- note\n  ### Inner\n\nafter the list\n\n## 0.9\n\nold\n"

func TestMarkdownFingerprintContainerGolden(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	doc, err := reader.Extract(t.Context(), lang.File{Path: "CHANGELOG.md", Src: []byte(markdownContainerGoldenSource)})
	if err != nil {
		t.Fatal(err)
	}
	wire, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	wire = append(wire, '\n')
	const name = "testdata/markdown-fingerprint-container.json"
	if *updateMarkdownDoorGolden {
		if err := os.WriteFile(name, wire, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(wire, want) {
		t.Fatalf("Markdown container door JSON changed:\n%s", wire)
	}
}

// LX-74f: a heading held in a list reads "container-heading", a section whose
// lines hold the first line of a list that holds a heading reads
// "no-exact-node", and every other document section keeps its exact span.
func TestMarkdownContainerHeadingCut(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	read := func(t *testing.T, src string) map[string]lang.Symbol {
		t.Helper()
		result, err := reader.Extract(t.Context(), lang.File{Path: "CHANGELOG.md", Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]lang.Symbol{}
		for _, symbol := range result.Symbols {
			if symbol.Kind == "DocChunk" {
				out[symbol.Name] = symbol
			}
		}
		return out
	}
	exact := func(t *testing.T, symbol lang.Symbol) {
		t.Helper()
		if symbol.Node == nil || symbol.FingerprintWithheld != "" || symbol.SignatureFingerprint == "" {
			t.Fatalf("want an exact section: %+v", symbol)
		}
	}
	withheld := func(t *testing.T, symbol lang.Symbol, reason string) {
		t.Helper()
		if symbol.Node != nil || symbol.FingerprintWithheld != reason || symbol.SignatureFingerprint != "" || symbol.BodyFingerprint != "" {
			t.Fatalf("want %s with no node or fingerprint: %+v", reason, symbol)
		}
	}
	t.Run("list heading, the section it meets, and the sections around it", func(t *testing.T) {
		got := read(t, "# Log\n\n## 1.0\n\n- note\n  ### Inner\n\ntext after\n\n## 0.9\n\nold\n")
		exact(t, got["Log"])
		withheld(t, got["1.0"], "no-exact-node")
		withheld(t, got["Inner"], "container-heading")
		exact(t, got["0.9"])
		if got["Inner"].Line != 6 || got["Inner"].EndLine != 9 || got["0.9"].Line != 10 {
			t.Fatalf("extents: %+v %+v", got["Inner"], got["0.9"])
		}
	})
	t.Run("a heading list in the preamble lies in no section", func(t *testing.T) {
		got := read(t, "- item\n  ## Pre\n\n# Doc\n\nbody\n")
		withheld(t, got["Pre"], "container-heading")
		exact(t, got["Doc"])
	})
	t.Run("an inner list holds the heading", func(t *testing.T) {
		got := read(t, "# A\n\n- outer\n  - inner\n    ## Deep\n\n# B\n\nb\n")
		withheld(t, got["A"], "no-exact-node")
		withheld(t, got["Deep"], "container-heading")
		exact(t, got["B"])
	})
	// Controls 14 and 15 (T146-R2 b) and the block quote: the whole file.
	for _, tc := range []struct{ name, src string }{
		{"control 14: a setext heading in a list item", "# Top\n\n- item\n\n  Under\n  ---\n\n# After\n"},
		{"control 15: a VT byte on a list heading line", "# Top\n\n- item\n  ## With\vcontrol\n\n# After\n"},
		{"a heading in a block quote", "# Top\n\n- item\n  ## Listed\n\n> ## Quoted\n"},
		{"an empty list heading", "# Top\n\n- item\n  ##\n\n# After\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := read(t, tc.src)
			if len(got) < 2 {
				t.Fatalf("control needs headings: %+v", got)
			}
			for _, symbol := range got {
				withheld(t, symbol, "no-exact-node")
			}
		})
	}
	t.Run("a file with no list heading is unchanged", func(t *testing.T) {
		got := read(t, "# A\n\n- plain item\n\n## B\n\nb\n")
		exact(t, got["A"])
		exact(t, got["B"])
	})
}
