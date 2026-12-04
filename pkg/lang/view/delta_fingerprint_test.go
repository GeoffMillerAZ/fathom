package view_test

import (
	"context"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestDeltaFingerprintSameLineAndOccurrence(t *testing.T) {
	doc := readGoDelta(t, "package p; func init(){ println(1) }; func init(){ println(2) }; var B = 3",
		"package p; func init(){ println(1) }; func init(){ println(4) }; var B = 3")
	if len(doc.Entries) != 1 || doc.Entries[0].Kind != "changed" ||
		doc.Entries[0].Identity.Name != "init" || doc.Entries[0].Identity.Occurrence != 2 {
		t.Fatalf("delta entries %#v", doc.Entries)
	}
}

func TestDeltaFingerprintNoTokenChange(t *testing.T) {
	doc := readGoDelta(t, "package p\nfunc F(){ println(1) }",
		"package p\n\n// Person-readable note.\nfunc F() {\n\tprintln(1)\n}")
	if len(doc.Entries) != 0 {
		t.Fatalf("normalized equal tokens produced entries: %#v", doc.Entries)
	}
}

func TestDeltaFingerprintAddRemoveAndSignature(t *testing.T) {
	doc := readGoDelta(t, "package p\nvar Old = 3\nfunc F(x int) {}\n",
		"package p\nvar New = 3\nfunc F(x string) {}\n")
	got := map[string]string{}
	for _, entry := range doc.Entries {
		got[entry.Identity.Name] = entry.Kind
	}
	if len(doc.Entries) != 3 || got["Old"] != "removed" || got["New"] != "added" || got["F"] != "changed" {
		t.Fatalf("delta entries %#v", doc.Entries)
	}
}

func TestDeltaFingerprintReorderKeepsDistinctIdentities(t *testing.T) {
	doc := readGoDelta(t, "package p; var First = 1; var Last = 2",
		"package p; var Last = 2; var First = 1")
	if len(doc.Entries) != 0 {
		t.Fatalf("declaration order alone produced changes: %#v", doc.Entries)
	}
}

func TestDeltaFingerprintRefusesUnavailableContext(t *testing.T) {
	for _, tc := range []struct {
		name, before, after, reason string
	}{
		{"iota", "const (A = iota; B = 2)\n", "const (A = iota; B = 3)\n", "const-group-context"},
		{"implicit-repeat", "const (A = 1; B)\n", "const (A = 2; B)\n", "const-group-context"},
		{"directive", "//go:noinline\nfunc F(){ println(1) }\n", "//go:noinline\nfunc F(){ println(2) }\n", "attached-directive"},
		{"build", "var F = 1\n", "var F = 2\n", "file-context"},
		{"cgo", "import \"C\"\nvar F = 1\n", "import \"C\"\nvar F = 2\n", "file-context"},
		{"kind", "var F = 1\n", "const F = 1\n", "kind-changed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			header := "package p\n"
			if tc.name == "build" {
				header = "//go:build linux\n\n" + header
			}
			doc := readGoDeltaEvidence(t, header+tc.before, header+tc.after, false, false)
			if len(doc.Entries) != 0 {
				t.Fatalf("unavailable context produced entries: %#v", doc.Entries)
			}
			if !slices.ContainsFunc(doc.Residuals, func(row view.DeltaDocResidual) bool {
				return row.Record == "symbol" && row.Reason == tc.reason && row.Before > 0 && row.After > 0
			}) {
				t.Fatalf("missing residual %q: %#v", tc.reason, doc.Residuals)
			}
		})
	}
}

func readGoDelta(t *testing.T, old, next string) view.DeltaDoc {
	t.Helper()
	return readGoDeltaEvidence(t, old, next, true, true)
}

func readGoDeltaEvidence(t *testing.T, old, next string, oldContext, nextContext bool) view.DeltaDoc {
	t.Helper()
	ctx := context.Background()
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reader.Close() })
	before, after := []byte(old), []byte(next)
	read := func(src []byte, context bool) lang.Result {
		got, err := reader.Extract(ctx, lang.File{Path: "source.go", Src: src})
		if err != nil || got.Incomplete || got.Skipped != "" {
			t.Fatalf("could not read Go control: %v, %#v", err, got)
		}
		if !context {
			for i := range got.Symbols {
				got.Symbols[i].ContextFingerprint = ""
			}
		}
		return got
	}
	return view.Delta("source.go", read(before, oldContext), read(after, nextContext), view.Sources{Before: before, After: after})
}
