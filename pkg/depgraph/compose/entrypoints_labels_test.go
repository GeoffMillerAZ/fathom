package compose

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// Each row of testdata/entrypoints/labels.tsv is one hand-written, hand-labelled
// file: path, labels and source, tab separated, with \n and \t escaped in the
// source. A label is LINE:KIND or LINE:KIND:NAME. "?" says an entry may be
// missing and "-" says there is none. The answer must equal the label exactly.
func TestFindEntryPointsOnLabelledFiles(t *testing.T) {
	raw, err := os.ReadFile("testdata/entrypoints/labels.tsv")
	if err != nil {
		t.Fatal(err)
	}
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	root := t.TempDir()
	unescape := strings.NewReplacer(`\n`, "\n", `\t`, "\t")
	want := map[string]string{}
	count := map[string]int{}
	tree := Tree{}
	for _, row := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		f := strings.Split(row, "\t")
		if len(f) != 3 || want[f[0]] != "" {
			t.Fatalf("bad or repeated row %q", row)
		}
		name, src := f[0], []byte(unescape.Replace(f[2])+"\n")
		want[name] = f[1]
		switch path.Ext(name) {
		case ".go":
			count["go"]++
		case ".py":
			count["python"]++
		case ".yml", ".yaml":
			count["actions"]++
			result, err := reader.Extract(context.Background(), lang.File{Path: name, Src: src})
			if err != nil {
				t.Fatal(err)
			}
			tree.Results = append(tree.Results, view.FileResult{Path: name, Result: result})
		default:
			count["declarations"]++
		}
		full := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, src, 0o600); err != nil {
			t.Fatal(err)
		}
		tree.Inventory = append(tree.Inventory, name)
	}
	for _, language := range []string{"go", "python", "actions", "declarations"} {
		if count[language] < 50 {
			t.Errorf("%s: %d labelled files, want 50", language, count[language])
		}
	}
	slices.Sort(tree.Inventory)
	got := map[string]string{}
	for _, file := range FindEntryPoints(context.Background(), os.DirFS(root), tree, 1<<20) {
		var labels []string
		for _, e := range file.Entries {
			labels = append(labels, strings.TrimSuffix(fmt.Sprintf("%d:%s:%s", e.Line, e.Kind, e.Name), ":"))
		}
		if len(file.Unknown) > 0 {
			labels = append(labels, "?")
		}
		got[file.Path] = strings.Join(labels, ",")
	}
	for _, name := range tree.Inventory {
		if answer := cmp.Or(got[name], "-"); answer != want[name] {
			t.Errorf("%s: got %s, want %s", name, answer, want[name])
		}
	}
}
