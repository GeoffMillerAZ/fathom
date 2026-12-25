package deps_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

var embedTree = []string{
	"a.txt", "b.sql", "c.sql", ".hidden.sql", "_draft.sql",
	"dir/x.txt", "dir/.dot.txt", "dir/_under.txt", "dir/sub/y.sql", "dir/sub/deep/z.txt",
	"dir/.hid/h.txt", "dir/_und/u.txt", "dir/nested/go.mod", "dir/nested/n.txt", "dir/.git/config",
	"tmpl/one.tmpl", "tmpl/two.tmpl", "tmpl/part/three.tmpl",
	"dots/.only", "mod/go.mod", "mod/m.txt", "_top/t.txt", ".top/t.txt",
}

// embedPatterns is the fixed list and then patterns drawn from the tree with a
// fixed seed.
func embedPatterns() []string {
	patterns := []string{
		"*", "*.sql", "*.txt", "?.sql", "[ab].*", "[^a].sql", `\a.txt`, ".hidden.sql", "_draft.sql",
		"dir", "all:dir", "dir/*", "all:dir/*", "dir/sub", "dir/*/*.sql", "*/*.tmpl", "tmpl", "tmpl/*.tmpl",
		"dots", "all:dots", "mod", "mod/*", "mod/m.txt", "dir/nested", "_top", ".top", "*top", "d*", "all:*.sql",
		"none/*", "*.none", "none", "dir/.git", "[", ".", "dir/", "a.txt", "all:a.txt",
	}
	random := rand.New(rand.NewPCG(1, 2))
	for len(patterns) < 90 {
		parts := strings.Split(embedTree[random.IntN(len(embedTree))], "/")
		parts = parts[:1+random.IntN(len(parts))]
		for i, part := range parts {
			switch at := random.IntN(len(part)); random.IntN(6) {
			case 0:
				parts[i] = "*"
			case 1:
				parts[i] = part[:at] + "?" + part[at+1:]
			case 2:
				parts[i] = part[:at] + "*"
			case 3:
				parts[i] = "*" + part[at:]
			}
		}
		pattern := strings.Join(parts, "/")
		if random.IntN(3) == 0 {
			pattern = "all:" + pattern
		}
		if !slices.Contains(patterns, pattern) {
			patterns = append(patterns, pattern)
		}
	}
	return patterns
}

type embedPackage struct {
	Dir             string
	ImportPath      string
	ForTest         string
	GoFiles         []string
	CgoFiles        []string
	TestGoFiles     []string
	XTestGoFiles    []string
	EmbedFiles      []string
	TestEmbedFiles  []string
	XTestEmbedFiles []string
}

func embedList(t *testing.T, root string) []embedPackage {
	t.Helper()
	// Without -test, go list leaves the two test file lists empty.
	cmd := exec.Command("go", "list", "-e", "-test", "-json", "./...")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=", "GOPROXY=off", "GOTOOLCHAIN=local", "GODEBUG=")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	var packages []embedPackage
	for dec := json.NewDecoder(bytes.NewReader(out)); ; {
		var p embedPackage
		if err := dec.Decode(&p); err == io.EOF {
			return packages
		} else if err != nil {
			t.Fatal(err)
		}
		if p.ForTest == "" && !strings.HasSuffix(p.ImportPath, ".test") {
			packages = append(packages, p)
		}
	}
}

// embedRead is the sorted embed targets of the files, relative to dir, and the
// stops at the line of the directive.
func embedRead(t *testing.T, repo fs.FS, dir string, files []string) (targets []string, stops []deps.Unknown) {
	t.Helper()
	reader, err := deps.New(deps.TrustUnmeasured("go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		name := path.Join(dir, file)
		src, err := fs.ReadFile(repo, name)
		if err != nil {
			t.Fatal(err)
		}
		got, err := reader.ReadFile(context.Background(), repo, deps.Input{Path: name, Dialect: "go"}, src)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range got.Edges {
			if e.Kind == deps.KindEmbed {
				targets = append(targets, strings.TrimPrefix(e.To, dir+"/"))
			}
		}
		for _, u := range got.Unknowns {
			switch u.Code {
			case deps.UnknownUnboundedGlob, deps.UnknownReadLimit, deps.UnknownMissingConfig, deps.UnknownUnsupportedConstruct:
				if u.Line == embedLine {
					stops = append(stops, u)
				}
			}
		}
	}
	slices.Sort(targets)
	return slices.Compact(targets), stops
}

// embedLine is the line of the directive in every generated file.
const embedLine = 5

func embedSource(pkg, pattern string) []byte {
	return fmt.Appendf(nil, "package %s\n\nimport _ \"embed\"\n\n//go:embed %s\nvar data string\n", pkg, strconv.Quote(pattern))
}

func embedWrite(t *testing.T, root, name string, body []byte) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, body, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestGoEmbedPatterns(t *testing.T) {
	t.Run("seeded", testGoEmbedSeeded)
	t.Run("stops", testGoEmbedStops)
	t.Run("public", testGoEmbedPublic)
}

func testGoEmbedSeeded(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go command")
	}
	root := t.TempDir()
	embedWrite(t, root, "go.mod", []byte("module example.com/embed\n\ngo 1.22\n"))
	patterns := embedPatterns()
	holders := []struct{ file, suffix string }{{"h.go", ""}, {"h_test.go", ""}, {"x_test.go", "_test"}}
	for i, pattern := range patterns {
		dir, pkg := fmt.Sprintf("p%03d", i), fmt.Sprintf("p%03d", i)
		for _, name := range embedTree {
			embedWrite(t, root, dir+"/"+name, []byte("module example.com/nested\n"))
		}
		embedWrite(t, root, dir+"/p.go", []byte("package "+pkg+"\n"))
		holder := holders[i%len(holders)]
		embedWrite(t, root, dir+"/"+holder.file, embedSource(pkg+holder.suffix, pattern))
	}
	compared, matched, stopped := 0, 0, 0
	for _, p := range embedList(t, root) {
		i, err := strconv.Atoi(strings.TrimPrefix(path.Base(p.ImportPath), "p"))
		if err != nil {
			continue // a package inside a fixture tree
		}
		if path.Dir(p.ImportPath) != "example.com/embed" {
			continue
		}
		pattern, holder := patterns[i], holders[i%len(holders)]
		want := [][]string{p.EmbedFiles, p.TestEmbedFiles, p.XTestEmbedFiles}[i%len(holders)]
		got, stops := embedRead(t, os.DirFS(root), fmt.Sprintf("p%03d", i), []string{holder.file})
		if !slices.Equal(got, want) || (len(want) == 0) != (len(stops) != 0) {
			t.Errorf("%q in %s: got %q stops %+v, go list %q", pattern, holder.file, got, stops, want)
		}
		compared++
		matched += len(want)
		if len(want) == 0 {
			stopped++
		}
	}
	if compared != len(patterns) || matched == 0 || stopped == 0 {
		t.Fatalf("compared %d of %d, %d files, %d stops", compared, len(patterns), matched, stopped)
	}
	t.Logf("%d patterns, %d files agree, %d refused by both", compared, matched, stopped)
}

func testGoEmbedStops(t *testing.T) {
	tree := func(extra map[string]*fstest.MapFile, pattern string) fstest.MapFS {
		repo := fstest.MapFS{
			"go.mod":   {Data: []byte("module example.com/stops\n")},
			"p/h.go":   {Data: embedSource("p", pattern)},
			"p/d/a.go": {Data: []byte("package d\n")},
		}
		for name, file := range extra {
			repo[name] = file
		}
		return repo
	}
	link := &fstest.MapFile{Mode: fs.ModeSymlink, Data: []byte("a.go")}
	many := map[string]*fstest.MapFile{}
	for i := range 4097 {
		many[fmt.Sprintf("p/many/%d", i)] = &fstest.MapFile{}
	}
	deep := map[string]*fstest.MapFile{"p/deep/" + strings.Repeat("d/", 70) + "f": {}}
	for name, c := range map[string]struct {
		pattern string
		extra   map[string]*fstest.MapFile
		code    deps.UnknownCode
	}{
		"link in directory": {"d", map[string]*fstest.MapFile{"p/d/l": link}, deps.UnknownUnboundedGlob},
		"link matched":      {"d/*", map[string]*fstest.MapFile{"p/d/l": link}, deps.UnknownUnboundedGlob},
		"link on the way":   {"*/a.go", map[string]*fstest.MapFile{"p/l": {Mode: fs.ModeSymlink, Data: []byte("d")}}, deps.UnknownUnboundedGlob},
		"irregular":         {"d", map[string]*fstest.MapFile{"p/d/s": {Mode: fs.ModeSocket}}, deps.UnknownUnboundedGlob},
		"vendor":            {"d", map[string]*fstest.MapFile{"p/d/vendor/v": {}}, deps.UnknownUnboundedGlob},
		"no match":          {"*.none", nil, deps.UnknownUnboundedGlob},
		"missing name":      {"none", nil, deps.UnknownMissingConfig},
		"file bound":        {"many", many, deps.UnknownReadLimit},
		"listing bound":     {"many/*", many, deps.UnknownReadLimit},
		"depth bound":       {"deep", deep, deps.UnknownReadLimit},
	} {
		got, stops := embedRead(t, tree(c.extra, c.pattern), "p", []string{"h.go"})
		if len(got) != 0 || len(stops) != 1 || stops[0].Code != c.code {
			t.Errorf("%s: got %q stops %+v, want %s", name, got, stops, c.code)
		}
	}
	reader, err := deps.New(deps.TrustUnmeasured("go"))
	if err != nil {
		t.Fatal(err)
	}
	// A glob is not a plain name, so the edge masks it like any such operand.
	repo := tree(map[string]*fstest.MapFile{"p/d/b.txt": {}}, "all:d/*")
	got, err := reader.ReadFile(context.Background(), repo, deps.Input{Path: "p/h.go", Dialect: "go"}, repo["p/h.go"].Data)
	if err != nil {
		t.Fatal(err)
	}
	var edges []string
	for _, e := range got.Edges {
		if e.Kind == deps.KindEmbed {
			edges = append(edges, e.To+" "+e.Raw)
		}
	}
	if want := []string{"p/d/a.go ***", "p/d/b.txt ***"}; !slices.Equal(edges, want) {
		t.Errorf("edges %q, want %q", edges, want)
	}
}

// Public projects at pinned commits. Set FATHOM_EMBED_CORPUS to an empty or
// kept folder to fetch them and compare.
var embedProjects = []struct{ name, commit string }{
	{"miniflux/v2", "61f750bf457f20be6b70cf63183a68f6ebbf97b7"},
	{"pocketbase/pocketbase", "9d281ccaba65f2686eb7b0b614ccda72d1116a1b"},
	{"pressly/goose", "e1ba75a648286c2b1224f3b3d1e0b15280e4c45d"},
}

func testGoEmbedPublic(t *testing.T) {
	corpus := os.Getenv("FATHOM_EMBED_CORPUS")
	if corpus == "" {
		t.Skip("set FATHOM_EMBED_CORPUS to fetch the pinned projects")
	}
	for _, project := range embedProjects {
		t.Run(project.name, func(t *testing.T) {
			root := filepath.Join(corpus, strings.ReplaceAll(project.name, "/", "-"))
			git := func(args ...string) {
				if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
					t.Fatalf("git %s: %v: %s", args[0], err, out)
				}
			}
			if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
				if err := os.MkdirAll(root, 0o700); err != nil {
					t.Fatal(err)
				}
				git("init", "-q")
				git("fetch", "-q", "--depth", "1", "https://github.com/"+project.name, project.commit)
				git("checkout", "-q", "FETCH_HEAD")
			}
			real, err := filepath.EvalSymlinks(root)
			if err != nil {
				t.Fatal(err)
			}
			want, got, missing, extra, packages := 0, 0, 0, 0, 0
			for _, p := range embedList(t, real) {
				rel, err := filepath.Rel(real, p.Dir)
				if err != nil {
					t.Fatal(err)
				}
				dir := filepath.ToSlash(rel)
				for _, c := range []struct{ files, want []string }{
					{append(slices.Clone(p.GoFiles), p.CgoFiles...), p.EmbedFiles},
					{p.TestGoFiles, p.TestEmbedFiles},
					{p.XTestGoFiles, p.XTestEmbedFiles},
				} {
					var files []string
					for _, file := range c.files {
						src, err := os.ReadFile(filepath.Join(p.Dir, file))
						if err != nil {
							t.Fatal(err)
						}
						if bytes.Contains(src, []byte("\n//go:embed ")) {
							files = append(files, file)
						}
					}
					targets, _ := embedRead(t, os.DirFS(real), dir, files)
					if len(files) != 0 {
						packages++
					}
					want, got = want+len(c.want), got+len(targets)
					for _, f := range c.want {
						if !slices.Contains(targets, f) {
							missing++
							t.Errorf("%s: missing %s", dir, f)
						}
					}
					for _, f := range targets {
						if !slices.Contains(c.want, f) {
							extra++
							t.Errorf("%s: extra %s", dir, f)
						}
					}
				}
			}
			if want == 0 {
				t.Fatal("go list names no embedded file")
			}
			t.Logf("%d file sets, go list %d files, read %d, missing %d, extra %d", packages, want, got, missing, extra)
		})
	}
}
