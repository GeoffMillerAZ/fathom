package extractor

import (
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"reflect"
	"strings"
	"testing"
)

// The fixture's slugs are what github-slugger 2.0.0 gives. The record holds the
// comparison over four whole trees, made by
// calibration/oracles/lang-library/lp2-130/slugs.mjs. LP2130_TREE and
// LP2130_DUMP write this reader's side of that comparison for one tree.
func TestMarkdownAnchorSlugs(t *testing.T) {
	src := "# A & B: c_d\n## Set up\n## Set up\n## Set up-1\n## Set up\n" +
		"## `x<y>` &amp; *em* ![alt](i.png) <b>bold</b> [l](u)\n## Caf\u00e9 na\u0131ve 2.0! \u0130\nTwo\nlines\n---\n" +
		"## \\*not\\* &copy; \u2460 a\u203fb \u26a0\ufe0f\n## !!!\n## ???\n> # Quoted\n- # Listed\n## T {#custom}\n"
	want := []string{
		"a--b-c_d", "set-up", "set-up-1", "set-up-1-1", "set-up-2", "xy--em--bold-l", "caf\u00e9-na\u0131ve-20-i\u0307",
		"twolines", "not--\u2460-a\u203fb-\ufe0f", "", "-1", "quoted", "listed", "t-custom",
	}
	_, got, _, _ := mdLinksAndAnchors("x.md", []byte(src))
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}

	raw, err := os.ReadFile("../../calibration/oracles/lang-library/lp2-130/record.json")
	if err != nil {
		t.Fatal(err)
	}
	var record []struct {
		Subject, SHA                 string
		Files, Headings, Differences int
	}
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	headings := 0
	for _, r := range record {
		headings += r.Headings
		if len(r.SHA) != 40 || r.Differences != 0 {
			t.Errorf("%s: sha %q, %d files differ", r.Subject, r.SHA, r.Differences)
		}
	}
	if len(record) != 4 || headings < 2000 {
		t.Errorf("%d trees, %d headings, want 4 and at least 2000", len(record), headings)
	}

	if tree := os.Getenv("LP2130_TREE"); tree != "" {
		dumpSlugs(t, tree, os.Getenv("LP2130_DUMP"))
	}
}

func dumpSlugs(t *testing.T, tree, out string) {
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	enc := json.NewEncoder(f)
	root := os.DirFS(tree)
	err = fs.WalkDir(root, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.Name() == ".git" && d.IsDir() {
			return fs.SkipDir
		}
		if ext := strings.ToLower(path.Ext(name)); !d.Type().IsRegular() || ext != ".md" && ext != ".markdown" {
			return nil
		}
		body, err := fs.ReadFile(root, name)
		if err != nil {
			return err
		}
		_, slugs, _, _ := mdLinksAndAnchors(name, body)
		return enc.Encode(map[string]any{"path": name, "slugs": slugs})
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
