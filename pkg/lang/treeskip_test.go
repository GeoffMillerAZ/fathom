package lang_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/pathrules"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func writeSkipTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// gitIgnoredDirs asks git check-ignore which of dirs it ignores, on a copy of
// nothing but the tree and an empty repository.
func gitIgnoredDirs(t *testing.T, root string, dirs []string) []string {
	t.Helper()
	git := func(stdin string, args ...string) []byte {
		cmd := exec.Command("git", append([]string{"-C", root, "-c", "core.excludesFile=" + os.DevNull, "-c", "core.ignorecase=false"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
		cmd.Stdin = strings.NewReader(stdin)
		out, err := cmd.Output()
		var exit *exec.ExitError
		if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
			t.Fatalf("git %v: %v", args, err)
		}
		return out
	}
	git("", "init", "-q")
	if err := os.RemoveAll(filepath.Join(root, ".git", "info", "exclude")); err != nil {
		t.Fatal(err)
	}
	// No trailing slash: with one, git also matches "build/*" against the
	// empty name below build.
	var out []string
	for name := range strings.SplitSeq(string(git(strings.Join(dirs, "\x00")+"\x00", "check-ignore", "-z", "--stdin", "--no-index")), "\x00") {
		if name != "" {
			out = append(out, name)
		}
	}
	return out
}

func skippedPaths(skips []view.TreeSkip) []string {
	var out []string
	for _, s := range skips {
		if s.Reason == lang.SkipFolder {
			out = append(out, s.Path)
		}
	}
	slices.Sort(out)
	return out
}

func stopReasons(graph *compose.Graph, id string) []string {
	var out []string
	for _, n := range graph.Digraph().Nodes {
		if n.ID != id {
			continue
		}
		for _, s := range graph.StoppersOut([]depgraph.Stopper{{ID: n.ID, Stops: n.Stops}}) {
			for _, stop := range s.Stops {
				out = append(out, stop.Reason)
			}
		}
	}
	return out
}

func TestTreeReadSkipsIgnoredFolders(t *testing.T) {
	// Each pattern has its own folder f<n> and the folders it is tried on.
	patterns := []string{
		"build", "build/", "/build", "build/*", "build/**", "**/build", "**/build/", "a/build", "a/*", "a/**/build",
		"*", "*/", "b*", "*ld", "b?ild", "[ab]uild", "[!b]uild", "[a-c]uild", "bui[l]d", "\\build",
		"!build", "build\n!build", "*\n!build/", "a\n!a/build", "a/*\n!a/build", "build ", "build\\ ", "# build", "Build", "build.d",
		"*.d", "**", "**/*", "/a/", "a/build/", "x/y", "a**", "**/a/**", "b**d", ".build",
		".*", "build\r", "/*\n!/a", "*/build", "a?build",
	}
	if len(patterns) < 40 {
		t.Fatalf("%d patterns", len(patterns))
	}
	folders := []string{"build", "a", "a/build", "a/x/build", "x/y", "auild", "build.d", ".build"}
	for i, pattern := range patterns {
		files := map[string]string{".gitignore": pattern + "\n"}
		for _, dir := range folders {
			files[dir+"/f.txt"] = "x\n"
		}
		root := writeSkipTree(t, files)
		var dirs []string
		err := fs.WalkDir(os.DirFS(root), ".", func(name string, d fs.DirEntry, err error) error {
			if err == nil && d.IsDir() && name != "." {
				dirs = append(dirs, name)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		ignored := gitIgnoredDirs(t, root, dirs)
		// The walk lists a folder only when no folder above it was skipped.
		want := slices.DeleteFunc(slices.Clone(ignored), func(dir string) bool {
			return slices.ContainsFunc(ignored, func(above string) bool { return strings.HasPrefix(dir, above+"/") })
		})
		slices.Sort(want)
		_, skips := compose.Inventory(context.Background(), os.DirFS(root), 1000)
		if got := skippedPaths(skips); !slices.Equal(got, want) {
			t.Errorf("pattern %d %q: inventory skipped %q, git ignores %q", i, pattern, got, want)
		}
		if got := skippedPaths(view.ReadTree(context.Background(), os.DirFS(root), view.TreeOptions{}).Skipped); !slices.Equal(got, want) {
			t.Errorf("pattern %d %q: tree read skipped %q, git ignores %q", i, pattern, got, want)
		}
	}

	root := writeSkipTree(t, map[string]string{
		".gitignore":    "out/\ngen/\nkept/\n",
		"out/a.txt":     "x\n",
		"out/b.txt":     "x\n",
		"out/c.txt":     "x\n",
		"gen/api.ts":    "export const a = 1\n",
		"kept/force":    "tracked by git add -f\n",
		"src/main.ts":   "import { a } from '../gen/api'\nexport const b = a\n",
		"src/README.md": "[api](../gen/api.ts)\n",
	})
	// The skipped folder counts as one entry and its files as none.
	paths, skips := compose.Inventory(context.Background(), os.DirFS(root), 7)
	if want := []string{".gitignore", "src/README.md", "src/main.ts"}; !slices.Equal(paths, want) {
		t.Errorf("paths %q", paths)
	}
	// kept/ holds a file git would track: the index is not read, so it is skipped.
	if got := skippedPaths(skips); !slices.Equal(got, []string{"gen", "kept", "out"}) {
		t.Errorf("skipped %q", got)
	}
	all, skips := compose.Inventory(lang.IncludeIgnored(context.Background()), os.DirFS(root), 1000)
	if len(all) != 8 || len(skippedPaths(skips)) != 0 {
		t.Errorf("include ignored: %q %v", all, skips)
	}

	repo, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	read := view.ReadTree(context.Background(), os.DirFS(root), view.TreeOptions{})
	links := view.TreeLinks(read.Files)
	if len(links) != 1 || links[0].Status != "unknown" || links[0].Reason != lang.SkipFolder {
		t.Errorf("links %+v", links)
	}
	tree := compose.Tree{Skipped: read.Skipped, Results: read.Files}
	tree.Inventory, _ = compose.Inventory(context.Background(), os.DirFS(root), 1000)
	graph := compose.BuildGraph(tree, compose.Kinds{Links: true}, lang.CapabilityMatrix{})
	if got := stopReasons(graph, "d:gen/"); !slices.Contains(got, lang.SkipFolder) {
		t.Errorf("the skipped folder is not a stopper: %q", got)
	}

	// An import the dependency reader resolves into the folder stops.
	deped, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	tree, err = compose.ReadTree(context.Background(), repo, compose.ReadOptions{
		Kinds: compose.Kinds{Deps: true}, Reader: deped,
		Limits: compose.Limits{Entries: 1000, Files: 1000, Bytes: 1 << 20, FileBytes: 1 << 20},
	})
	if err != nil {
		t.Fatal(err)
	}
	graph = compose.BuildGraph(tree, compose.Kinds{Deps: true}, lang.CapabilityMatrix{})
	if got := stopReasons(graph, "f:gen/api.ts"); !slices.Contains(got, lang.SkipFolder) {
		t.Errorf("the import into the skipped folder is not a stop: %q %v %+v", got, graph.Digraph(), tree.Deps)
	}

	// A link that finds its target by name: the skipped folder may declare it.
	named := writeSkipTree(t, map[string]string{
		".gitignore":   "gen/\n",
		"app.yaml":     "apiVersion: v1\nkind: Pod\nmetadata:\n  name: p\n  namespace: n\nspec:\n  containers:\n    - name: c\n      image: i\n      envFrom:\n        - configMapRef:\n            name: made\n",
		"gen/map.yaml": "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: made\n  namespace: n\n",
	})
	reasons := func(ctx context.Context) []string {
		var out []string
		for _, l := range view.TreeLinks(view.ReadTree(ctx, os.DirFS(named), view.TreeOptions{}).Files) {
			out = append(out, l.Family+" "+l.Status+" "+l.Reason)
		}
		return out
	}
	if got := reasons(context.Background()); !slices.Equal(got, []string{"kubernetes unknown skipped-folder"}) {
		t.Errorf("name link into a skipped folder: %q", got)
	}
	if got := reasons(lang.IncludeIgnored(context.Background())); !slices.Equal(got, []string{"kubernetes linked "}) {
		t.Errorf("name link with the folder walked: %q", got)
	}

	// No git data: only installed folders are skipped.
	bare := writeSkipTree(t, map[string]string{"node_modules/p/i.js": "x\n", "build/a": "x\n"})
	paths, skips = compose.Inventory(context.Background(), os.DirFS(bare), 1000)
	if !slices.Equal(paths, []string{"build/a"}) || !slices.Equal(skippedPaths(skips), []string{"node_modules"}) {
		t.Errorf("no git data: %q %v", paths, skips)
	}
	if got := skippedPaths(view.ReadTree(context.Background(), os.DirFS(bare), view.TreeOptions{}).Skipped); !slices.Equal(got, []string{"node_modules"}) {
		t.Errorf("tree read of installed folders: %q", got)
	}
	paths, skips = compose.Inventory(lang.IncludeIgnored(context.Background()), os.DirFS(bare), 1000)
	if len(paths) != 2 || len(skippedPaths(skips)) != 0 {
		t.Errorf("include ignored, installed: %q %v", paths, skips)
	}
	if got := pathrules.IgnoredDirs(os.DirFS(bare))("build"); got {
		t.Error("ignored with no pattern")
	}
}
