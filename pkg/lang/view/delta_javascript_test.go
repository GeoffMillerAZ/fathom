package view_test

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func javaScriptDelta(t *testing.T, reader *lang.Reader, before, after string) view.DeltaDoc {
	t.Helper()
	read := func(src string) lang.Result {
		if src == "" {
			return lang.Result{}
		}
		got, err := reader.Extract(t.Context(), lang.File{Path: "m.js", Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	return view.Delta("m.js", read(before), read(after), view.Sources{Before: []byte(before), After: []byte(after)})
}

// javaScriptRoundTrip checks that carried, entry and residue spans tile each
// side and rebuilds after from them: carried spans are copied from before.
// Only an entry may sit inside an entry, as a method does inside its class.
func javaScriptRoundTrip(t *testing.T, before, after string, doc view.DeltaDoc) {
	t.Helper()
	type piece struct {
		start, end int
		from, text string
	}
	for i, side := range []struct{ name, src string }{{"before", before}, {"after", after}} {
		var pieces []piece
		add := func(start, end int, from, text string) {
			pieces = append(pieces, piece{start, end, from, text})
		}
		for _, c := range doc.Carried {
			start, end := c.BeforeStart, c.BeforeEnd
			if i == 1 {
				start, end = c.AfterStart, c.AfterEnd
			}
			add(start, end, "carried", before[c.BeforeStart:c.BeforeEnd])
		}
		for _, e := range doc.Entries {
			if s := []*lang.Symbol{e.Before, e.After}[i]; s != nil {
				add(s.Node.StartByte, s.Node.EndByte, "entry", side.src[s.Node.StartByte:s.Node.EndByte])
			}
		}
		for _, r := range doc.Residue {
			if r.Name == "" || r.Kind == "" {
				t.Fatalf("unnamed residue %+v", r)
			}
			if r.Side == side.name {
				add(r.Start, r.End, "residue", side.src[r.Start:r.End])
			}
		}
		slices.SortFunc(pieces, func(a, b piece) int {
			if a.start != b.start {
				return a.start - b.start
			}
			return b.end - a.end
		})
		got, outer := "", piece{}
		for _, p := range pieces {
			if p.start < outer.end {
				if p.from != "entry" || outer.from != "entry" || p.end > outer.end {
					t.Fatalf("%s: %s %d:%d overlaps %s %d:%d", side.name, p.from, p.start, p.end, outer.from, outer.start, outer.end)
				}
				continue
			}
			if p.start != outer.end {
				t.Fatalf("%s: silent bytes at %d", side.name, outer.end)
			}
			got, outer = got+p.text, p
		}
		if got != side.src {
			t.Fatalf("%s round trip\n%q\nwant\n%q", side.name, got, side.src)
		}
	}
}

// carriedSpan is the carry of the first occurrence of text on both sides.
func carriedSpan(before, after, text string) view.DeltaCarry {
	b, a := strings.Index(before, text), strings.Index(after, text)
	return view.DeltaCarry{BeforeStart: b, BeforeEnd: b + len(text), AfterStart: a, AfterEnd: a + len(text)}
}

func deltaEntryNames(doc view.DeltaDoc) []string {
	out := []string{}
	for _, e := range doc.Entries {
		out = append(out, e.Kind+" "+e.Identity.Name)
	}
	return out
}

func TestJavaScriptDeltaPerSymbolWithResidue(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	before := "const k = 1;\n\nfunction a(x) { return x }\nfunction gone() {}\nfunction same() {}\n"
	after := "const k = 1;\n\nfunction a(x) { return x + 1 }\nfunction same() {}\nfunction fresh() {}\nrun();\n"
	for _, tc := range []struct {
		name, before, after string
		want                []string
	}{
		{"forward", before, after, []string{"added fresh", "changed a", "removed gone"}},
		{"reverse", after, before, []string{"added gone", "changed a", "removed fresh"}},
		{"new file", "", after, []string{"added a", "added fresh", "added k", "added same"}},
		{"removed file", before, "", []string{"removed a", "removed gone", "removed k", "removed same"}},
		{"syntax error", before, "function a( {\n", []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := javaScriptDelta(t, reader, tc.before, tc.after)
			got := deltaEntryNames(doc)
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("entries %v, want %v; residuals %+v", got, tc.want, doc.Residuals)
			}
			javaScriptRoundTrip(t, tc.before, tc.after, doc)
			var carried []view.DeltaCarry
			if tc.name == "forward" || tc.name == "reverse" {
				carried = []view.DeltaCarry{
					carriedSpan(tc.before, tc.after, "k = 1"),
					carriedSpan(tc.before, tc.after, "function same() {}"),
				}
			}
			if !slices.Equal(doc.Carried, carried) {
				t.Fatalf("carried %+v, want %+v", doc.Carried, carried)
			}
		})
	}
}

func TestJavaScriptDeltaWithholdsRepeatedNames(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	before := "function f() { return 1 }\nfunction f() { return 2 }\n"
	after := "function f() { return 2 }\nfunction f() { return 1 }\n"
	doc := javaScriptDelta(t, reader, before, after)
	want := view.DeltaDocResidual{Record: "symbol", Reason: "unknown-occurrence", Before: 2, After: 2}
	if len(doc.Entries) != 0 || !slices.Contains(doc.Residuals, want) {
		t.Fatalf("%+v %+v", doc.Entries, doc.Residuals)
	}
	javaScriptRoundTrip(t, before, after, doc)
}

func TestJavaScriptDeltaNestedSpansDoNotOverlap(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	before := "class A {\n  kept() { return 1 }\n  m() { return 2 }\n}\nclass B {\n  n() {}\n}\n"
	after := strings.Replace(before, "return 2", "return 3", 1)
	doc := javaScriptDelta(t, reader, before, after)
	javaScriptRoundTrip(t, before, after, doc)
	want := []view.DeltaCarry{carriedSpan(before, after, "class B {\n  n() {}\n}")}
	if !slices.Equal(doc.Carried, want) {
		t.Fatalf("carried %+v, want %+v", doc.Carried, want)
	}
}

// A .jsx file has no fingerprint, so treedelta must still name its bytes.
func TestJavaScriptTreeDeltaNamesJSXBytes(t *testing.T) {
	id := func(sha string) *view.FileIdentity { return &view.FileIdentity{Kind: "file", SHA256: sha} }
	tree := view.DeltaResult{Entries: []view.DeltaEntry{{Path: "m.jsx", Old: id("a"), New: id("b")}}}
	docs := view.JavaScriptTreeDelta(tree, nil, nil)
	if len(docs) != 1 || docs[0].Path != "m.jsx" {
		t.Fatalf("%+v", docs)
	}
}

// The stored record of LP2-29, replayed forward with its round trip. A .jsx
// file has no fingerprint, so it names no symbol and every byte is residue.
func TestJavaScriptDeltaReplaysStoredRecord(t *testing.T) {
	raw, err := os.ReadFile("testdata/delta/lp2-29/record.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Path, Before, After string
		Want                []string
	}
	if err := json.Unmarshal(raw, &cases); err != nil || len(cases) == 0 {
		t.Fatal(len(cases), err)
	}
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	for _, tc := range cases {
		t.Run(tc.Path, func(t *testing.T) {
			read := func(src string) lang.Result {
				got, err := reader.Extract(t.Context(), lang.File{Path: tc.Path, Src: []byte(src)})
				if err != nil {
					t.Fatal(err)
				}
				return got
			}
			doc := view.Delta(tc.Path, read(tc.Before), read(tc.After), view.Sources{Before: []byte(tc.Before), After: []byte(tc.After)})
			got := deltaEntryNames(doc)
			slices.Sort(got)
			if !slices.Equal(got, tc.Want) {
				t.Fatalf("entries %v, want %v %+v", got, tc.Want, doc.Residuals)
			}
			javaScriptRoundTrip(t, tc.Before, tc.After, doc)
		})
	}
}
