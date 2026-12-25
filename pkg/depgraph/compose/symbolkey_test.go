package compose

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestUnknownSymbolKeyNamesCandidates(t *testing.T) {
	cases := []struct{ path, source, bare string }{
		{"a.go", "package a\n\ntype T struct{}\n\nfunc (T) Run() {}\n\ntype U struct{}\n\nfunc (U) Run() {}\n", "Run"},
		{"helpers.py", "def url_for():\n    pass\n\n\nclass App:\n    def url_for(self):\n        pass\n", "url_for"},
		{"Taskfile.yml", "version: '3'\nincludes: {}\ntasks:\n  docs.build:\n    cmds: [echo]\n  app.build:\n    cmds: [echo]\n", "build"},
	}
	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			dir := writeTree(t, map[string]string{c.path: c.source, "other.txt": "x\n"})
			tree, b := loadKeys(t, dir, c.path)
			var want []string
			for _, fr := range tree.Results {
				for _, s := range fr.Result.Symbols {
					if strings.HasSuffix(s.Key, "."+c.bare) {
						want = append(want, s.Key)
					}
				}
			}
			slices.Sort(want)
			if len(want) != 2 {
				t.Fatalf("the reader declares %v", want)
			}
			refusal := func(arg string) string {
				_, err := b.Seed(arg)
				var usage InputError
				if !errors.As(err, &usage) {
					t.Fatalf("%s: want a refusal, got %v", arg, err)
				}
				return err.Error()
			}
			if got, want := refusal(c.path+"#"+c.bare), `no symbol "`+c.bare+`" in `+c.path+": keys with that last part are "+strings.Join(want, ", "); got != want {
				t.Errorf("bare: %q, want %q", got, want)
			}
			if got, want := refusal(c.path+"#absent"), `no symbol "absent" in `+c.path; got != want {
				t.Errorf("missing: %q, want %q", got, want)
			}
			id, err := b.Seed("gone/" + c.path + "#" + c.bare)
			if err != nil || !b.Unread(id) {
				t.Errorf("unread: %q %v", id, err)
			}
		})
	}
}

// loadKeys reads the one file at name under dir into an order graph.
func loadKeys(t *testing.T, dir, name string) (Tree, *Graph) {
	t.Helper()
	repo, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { repo.Close() })
	extract, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { extract.Close() })
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	sources := func(ctx context.Context, _ []string, skipped []view.TreeSkip) ([]view.FileResult, []view.TreeSkip, int) {
		src, err := repo.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		res, err := extract.Extract(ctx, lang.File{Path: name, Src: src})
		if err != nil {
			t.Fatal(err)
		}
		return []view.FileResult{{Path: name, Result: res}}, skipped, 1
	}
	tree, b, err := Load(t.Context(), repo, LoadOptions{ReadOptions: ReadOptions{
		Kinds: Kinds{Order: true}, Limits: defaultLimits(), Reader: reader, Sources: sources,
	}})
	if err != nil {
		t.Fatal(err)
	}
	return tree, b
}

// A file not read whole may hold the key, so its absence is not known there.
func TestUnknownSymbolKeyOfPartialReadStaysUnread(t *testing.T) {
	notRead := func(t *testing.T, b *Graph, arg string) {
		t.Helper()
		id, err := b.Seed(arg)
		if err != nil || !b.Unread(id) {
			t.Errorf("want the not read answer, got %q %v", id, err)
		}
	}
	dir := writeTree(t, map[string]string{"helpers.py": "def url_for():\n    pass\n"})
	for name, spoil := range map[string]func(*view.FileResult){
		"error":        func(f *view.FileResult) { f.Err = "unreadable" },
		"skipped":      func(f *view.FileResult) { f.Result.Skipped = lang.SkipDeadline },
		"incomplete":   func(f *view.FileResult) { f.Result.Incomplete = true },
		"syntax-error": func(f *view.FileResult) { f.Result.SyntaxErrorCount = 1 },
		"no-dialect":   func(f *view.FileResult) { f.Result.Dialect = "" },
	} {
		t.Run(name, func(t *testing.T) {
			tree, _ := loadKeys(t, dir, "helpers.py")
			spoil(&tree.Results[0])
			notRead(t, BuildGraph(tree, Kinds{Order: true}, lang.CapabilityMatrix{}), "helpers.py#url_for")
		})
	}
	t.Run("merged Taskfile", func(t *testing.T) {
		source := "x-a: &a\n  version: '3'\n<<: *a\ntasks:\n  docs.build:\n    cmds: [echo]\n"
		_, b := loadKeys(t, writeTree(t, map[string]string{"Taskfile.yml": source}), "Taskfile.yml")
		notRead(t, b, "Taskfile.yml#build")
	})
}
