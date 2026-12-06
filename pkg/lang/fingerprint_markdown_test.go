package lang_test

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const markdownFingerprintGoldenSource = "---\r\ntitle: Native range\r\n---\r\n" +
	"# **One** ###\r\n \t\r\nText  \r\n\t\r\n## Two\r\n"

var updateMarkdownDoorGolden = flag.Bool("update-markdown-door-golden", false, "rewrite the Markdown extraction golden")

func TestMarkdownFingerprintDoorGolden(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	doc, err := reader.Extract(context.Background(), lang.File{Path: "guide.md", Src: []byte(markdownFingerprintGoldenSource)})
	if err != nil {
		t.Fatal(err)
	}
	wire, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	wire = append(wire, '\n')
	const name = "testdata/markdown-fingerprint.json"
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
		t.Fatalf("Markdown door JSON changed:\n%s", wire)
	}
}

func TestMarkdownFingerprintSectionRanges(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	src := markdownFingerprintGoldenSource
	got := tsFingerprintRead(t, reader, "guide.md", src)
	for _, tc := range []struct {
		name, text string
		hasBody    bool
	}{
		{"**One**", "# **One** ###\r\n \t\r\nText  \r\n\t\r", true},
		{"Two", "## Two\r", false},
	} {
		symbol := tsFingerprintSymbol(t, got, tc.name)
		if symbol.Node == nil || symbol.FingerprintWithheld != "" ||
			symbol.SignatureFingerprint == "" || symbol.ContextFingerprint != "" ||
			(symbol.BodyFingerprint != "") != tc.hasBody {
			t.Fatalf("invalid Markdown evidence for %q: %+v", tc.name, symbol)
		}
		start := strings.Index(src, tc.text)
		if end := start + len(tc.text); symbol.Node.StartByte != start || symbol.Node.EndByte != end ||
			symbol.Node.Line != uint64(symbol.Line) || symbol.Node.Col != 1 ||
			symbol.Node.EndLine != uint64(symbol.EndLine) || src[symbol.Node.StartByte:symbol.Node.EndByte] != tc.text {
			t.Fatalf("%q range: %+v", tc.name, symbol.Node)
		}
	}
}

func TestMarkdownFingerprintWithholdsWholeFile(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	for _, tc := range []struct{ cause, path, text string }{
		{"container", "guide.md", "# Top\n\n> ## Quoted\n"},
		{"setext", "guide.md", "# Top\n\nAlternate\n===\n"},
		{"empty-heading", "guide.md", "# Top\n\n##\n"},
		{"bare-cr", "guide.md", "# Top\n\nbody\rhere\n"},
		{"heading-control", "guide.md", "# Top\n\n## With\vcontrol\n"},
		{"bom", "guide.md", "\ufeff# First\n\n# Top\n"},
		{"invalid-utf8", "guide.md", "# Top\n\nbody\xff\n"},
		{"mdx", "guide.mdx", "# Top\n"},
	} {
		t.Run(tc.cause, func(t *testing.T) {
			symbols := tsFingerprintRead(t, reader, tc.path, tc.text)
			if len(symbols) == 0 {
				t.Fatal("control must have an incumbent heading")
			}
			for _, symbol := range symbols {
				if symbol.Node != nil || symbol.FingerprintWithheld != "no-exact-node" ||
					symbol.SignatureFingerprint != "" || symbol.BodyFingerprint != "" || symbol.ContextFingerprint != "" {
					t.Fatalf("invalid file-wide withhold: %+v", symbol)
				}
			}
		})
	}
}
