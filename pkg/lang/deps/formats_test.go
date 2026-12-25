package deps

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestFormatsWithoutLoads(t *testing.T) {
	reader, err := New()
	if err != nil {
		t.Fatal(err)
	}
	read := func(t *testing.T, file, src, dialect string) FileDeps {
		t.Helper()
		got, err := reader.ReadFile(context.Background(), fstest.MapFS{}, Input{Path: file, Dialect: dialect}, []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	names := map[string]string{
		".csv": "a/rows.csv", ".jsonl": "a/log.jsonl", ".ndjson": "a/log.ndjson",
		".txt": "a/notes.txt", "go.sum": "a/go.sum", "go.work.sum": "go.work.sum",
	}
	if len(names) != len(loadFreeFormats) {
		t.Fatalf("table has %d entries, cases %d", len(loadFreeFormats), len(names))
	}
	for _, format := range loadFreeFormats {
		if format.reason == "" || !strings.HasPrefix(format.definition, "https://") {
			t.Errorf("%s: no cited definition", format.match)
		}
		got := read(t, names[format.match], "-x one\n", "")
		if !got.Measured || got.Trusted || !got.Complete || len(got.Edges) != 0 || len(got.Unknowns) != 0 {
			t.Errorf("%s: %+v", format.match, got)
		}
	}

	stops := []struct{ file, src, dialect string }{
		{"CMakeLists.txt", "", ""},
		{"requirements.txt", "", ""},
		{"a/requirements-dev.txt", "", ""},
		{"a/dev-requirements.txt", "", ""},
		{"constraints.txt", "", ""},
		{"requirements/base.txt", "", ""},
		{"requirements/deep/base.txt", "", ""},
		{"a.txt", "-r other.txt\n", ""},
		{"a.txt", "x\r\n  -c other.txt\n", ""},
		{"a.txt", "\ufeff-e .\n", ""},
		{"a.txt", "--requirement=other.txt", ""},
		{"a.txt", "x\r--constraint other.txt", ""},
		{"a.txt", "--editable .", ""},
		{"a.txt", "\xff\xfe-\x00r\x00", ""},
		{"a.md", "{% include \"other.md\" %}\n", ""},
		{"a.txt", "", "unread"},
		{"a.txt", strings.Repeat("x", maxReadBytes+1), ""},
	}
	for _, c := range stops {
		got := read(t, c.file, c.src, c.dialect)
		if got.Measured || got.Complete || len(got.Unknowns) == 0 {
			t.Errorf("%s %q: %+v", c.file, c.src[:min(len(c.src), 40)], got)
		}
	}

	declared, err := New(WithDeclaredEdges(Edge{From: "a.txt", Kind: KindInclude, To: "b.txt", Resolution: ResolvedFile}))
	if err != nil {
		t.Fatal(err)
	}
	got, err := declared.ReadFile(context.Background(), fstest.MapFS{}, Input{Path: "a.txt"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Complete || !slices.ContainsFunc(got.Edges, func(e Edge) bool { return e.To == "b.txt" }) {
		t.Errorf("declared edge: %+v", got)
	}
}
