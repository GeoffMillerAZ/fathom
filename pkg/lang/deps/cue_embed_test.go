package deps_test

import (
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

type unreadableDir struct {
	fstest.MapFS
	dir string
}

func (u unreadableDir) ReadDir(name string) ([]fs.DirEntry, error) {
	if name == u.dir {
		return nil, fs.ErrPermission
	}
	return u.MapFS.ReadDir(name)
}

// TestCUEEmbedDeps seeds one embedding file per case. Where the cue binary is on
// PATH it also checks every case read complete: the files whose removal or
// breakage changes cue's answer are the embed edges.
func TestCUEEmbedDeps(t *testing.T) {
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	base := fstest.MapFS{
		"cue.mod/module.cue":      file("module: \"example.com/m@v0\"\nlanguage: version: \"v0.16.0\"\n"),
		"p/a.json":                file(`{"k":1}`),
		"p/b.yaml":                file("k: 2\n"),
		"p/.dot.json":             file(`{"k":3}`),
		"p/_und.json":             file(`{"k":4}`),
		"p/sub/s.json":            file(`{"k":5}`),
		"p/sub/t.json":            file(`{"k":6}`),
		"p/.hid/h.json":           file(`{"k":7}`),
		"p/_u/u.json":             file(`{"k":8}`),
		"p/dir.json/in.txt":       file("in\n"),
		"p/nm/cue.mod/module.cue": file("module: \"example.com/n@v0\"\nlanguage: version: \"v0.16.0\"\n"),
		"p/nm/z.json":             file(`{"k":9}`),
		"q/other.json":            file(`{"k":10}`),
	}
	const head = "@extern(embed)\npackage p\n\n"
	one := func(attr string) string { return head + "x: _ @embed(" + attr + ")\n" }
	all := []string{"p/_und.json", "p/a.json"}
	nested := []string{"p/_u/u.json", "p/sub/s.json", "p/sub/t.json"}
	const (
		unsupported = deps.UnknownUnsupportedConstruct
		outside     = deps.UnknownOutsideTree
		missing     = deps.UnknownMissingConfig
	)
	// CUE 0.16 refuses these forms: two equal attributes on a field, and an attribute in a struct that is no field's.
	since17 := []string{"two", "declaration", "nested places"}
	cases := []struct {
		name, src string
		want      []string
		code      deps.UnknownCode
	}{
		{"file", one("file=a.json"), []string{"p/a.json"}, ""},
		{"quoted", one(`file="a.json"`), []string{"p/a.json"}, ""},
		{"raw string", one(`file=#"a.json"#`), []string{"p/a.json"}, ""},
		{"spaced", one("file = b.yaml"), []string{"p/b.yaml"}, ""},
		{"trailing comma", one("file=a.json,"), []string{"p/a.json"}, ""},
		{"type", one("file=a.json, type=text"), []string{"p/a.json"}, ""},
		{"down", one("file=sub/s.json"), []string{"p/sub/s.json"}, ""},
		{"dot file", one("file=.dot.json"), []string{"p/.dot.json"}, ""},
		{"glob", one("glob=*.json"), all, ""},
		{"glob dirs", one("glob=*/*.json, allowEmptyGlob"), nested, outside},
		{"glob class", one("glob=su?/[st].json"), []string{"p/sub/s.json", "p/sub/t.json"}, ""},
		{"glob dot", one("glob=.*.json"), []string{"p/.dot.json"}, ""},
		{"glob hidden dir", one("glob=.*/*.json"), []string{"p/.hid/h.json"}, ""},
		{"glob underscore", one("glob=_*/*.json"), []string{"p/_u/u.json"}, ""},
		{"glob typed", one("glob=sub/*, type=json"), []string{"p/sub/s.json", "p/sub/t.json"}, ""},
		{"glob empty allowed", one("glob=none/*.json, allowEmptyGlob"), nil, ""},
		{"two", head + "x: _ @embed(file=a.json) @embed(file=a.json)\ny: _ @embed(file=b.yaml)\n", []string{"p/a.json", "p/b.yaml"}, ""},
		{"declaration", head + "@embed(file=a.json)\n", []string{"p/a.json"}, ""},
		{"nested places", head + "#d: {v: _ @embed(file=a.json)}\n_h: [{@embed(file=b.yaml)}]\n", []string{"p/a.json", "p/b.yaml"}, ""},
		{"comment and string", head + "// @embed(file=a.json)\nx: \"@embed(file=b.yaml)\" // @embed(glob=*.json)\n", nil, ""},
		{"not opted in", "package p\n\nx: _ @embed(file=a.json)\n", nil, ""},
		{"glob empty", one("glob=none/*.json"), nil, missing},
		{"missing", one("file=nope.json"), nil, missing},
		{"parent", one(`file="../q/other.json"`), nil, outside},
		{"absolute", one("file=/q/other.json"), nil, outside},
		{"nested module", one("file=nm/z.json"), nil, outside},
		{"cue.mod", one("file=nm/cue.mod/module.cue"), nil, outside},
		{"unclean", one("file=./a.json"), nil, unsupported},
		{"unknown key", one("file=a.json, extra=1"), nil, unsupported},
		{"unknown flag", one("file=a.json, extra"), nil, unsupported},
		{"twice", one("file=a.json, file=b.yaml"), nil, unsupported},
		{"neither", one("a.json"), nil, unsupported},
		{"both", one("file=a.json, glob=*.json"), nil, unsupported},
		{"empty on file", one("file=a.json, allowEmptyGlob"), nil, unsupported},
		{"double star", one("glob=**/*.json"), nil, unsupported},
		{"open extension", one("glob=sub/*"), nil, unsupported},
		{"bad pattern", one("glob=[.json"), nil, deps.UnknownParseError},
		{"directory", one("file=sub"), nil, unsupported},
	}
	read := func(repo fs.FS, src string) ([]string, deps.FileDeps) {
		t.Helper()
		r, err := deps.New()
		if err != nil {
			t.Fatal(err)
		}
		got, err := r.ReadFile(t.Context(), repo, deps.Input{Path: "p/e.cue"}, []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		var edges []string
		for _, e := range got.Edges {
			if e.Kind == deps.KindEmbed {
				edges = append(edges, e.To)
			}
		}
		slices.Sort(edges)
		return slices.Compact(edges), got
	}
	check := func(name string, repo fs.FS, src string, want []string, code deps.UnknownCode) {
		t.Helper()
		edges, got := read(repo, src)
		var codes []deps.UnknownCode
		for _, u := range got.Unknowns {
			codes = append(codes, u.Code)
		}
		if !slices.Equal(edges, want) || got.Complete != (code == "") || code != "" && !slices.Contains(codes, code) {
			t.Errorf("%s: edges %v complete %v unknowns %v, want %v %q", name, edges, got.Complete, got.Unknowns, want, code)
		}
	}
	cue, _ := exec.LookPath("cue")
	before17 := false
	if cue != "" {
		version, _ := exec.Command(cue, "version").Output()
		first, _, _ := strings.Cut(string(version), "\n")
		t.Log("oracle:", first)
		before17 = regexp.MustCompile(`\bv0\.(?:[0-9]|1[0-6])\.`).MatchString(first)
	}
	for _, c := range cases {
		repo := maps.Clone(base)
		repo["p/e.cue"] = file(c.src)
		check(c.name, repo, c.src, c.want, c.code)
		if before17 && slices.Contains(since17, c.name) {
			t.Logf("%s: needs cue v0.17, not compared", c.name)
			continue
		}
		if cue != "" && c.code == "" {
			if native := cueEmbedNative(t, cue, repo); !slices.Equal(native, c.want) {
				t.Errorf("%s: cue reads %v, want %v", c.name, native, c.want)
			}
		}
	}
	// cue rejects this file whatever the target holds.
	check("late opt in", base, "package p\n\n@extern(embed)\n\nx: _ @embed(file=a.json)\n", nil, "")
	linked := maps.Clone(base)
	linked["p/l.json"] = &fstest.MapFile{Mode: fs.ModeSymlink, Data: []byte("a.json")}
	check("symlink", linked, one("file=l.json"), nil, unsupported)
	check("unreadable", unreadableDir{base, "p/sub"}, one("glob=sub/*.json, allowEmptyGlob"), nil, deps.UnknownUnboundedGlob)
}

// cueEmbedNative is the files under dir p whose removal or breakage changes what
// cue eval prints.
func cueEmbedNative(t *testing.T, cue string, repo fstest.MapFS) []string {
	t.Helper()
	root := t.TempDir()
	write := func(name string, data []byte) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, f := range repo {
		write(name, f.Data)
	}
	eval := func() string {
		cmd := exec.CommandContext(t.Context(), cue, "eval", "-a", "./p")
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		if err != nil {
			return "error " + string(out)
		}
		return string(out)
	}
	want := eval()
	if strings.HasPrefix(want, "error ") {
		t.Errorf("cue eval: %s", want)
	}
	var out []string
	for name, f := range repo {
		if name == "p/e.cue" || name == "cue.mod/module.cue" {
			continue
		}
		write(name, []byte("{broken"))
		changed := eval() != want
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(name))); err != nil {
			t.Fatal(err)
		}
		changed = eval() != want || changed
		write(name, f.Data)
		if changed {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}
