package compose

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"go/build"
	"io"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// goReverseTree holds the shapes that move or hide an import: tagged files,
// test packages, cgo, ignored files, testdata, a nested module and a required
// path inside the tree.
var goReverseTree = map[string]string{
	"README.md":            "# readme\n",
	"go.mod":               "module example.com/m\n\ngo 1.21\n",
	"core/core.go":         "package core\n",
	"core/core_windows.go": "package core\n",
	"core/core_test.go":    "package core\n",
	"core/ext_test.go":     "package core_test\n\nimport _ \"example.com/m/viatest\"\n",
	"viatest/v.go":         "package viatest\n",
	"mid/mid.go":           "package mid\n\nimport _ \"example.com/m/core\"\n",
	"top/top.go":           "package main\n\nimport _ \"example.com/m/mid\"\n\nfunc main() {}\n",
	"win/a.go":             "package win\n",
	"win/a_windows.go":     "package win\n\nimport _ \"example.com/m/core\"\n",
	"tagged/a.go":          "package tagged\n",
	"tagged/b.go":          "//go:build darwin\n\npackage tagged\n\nimport _ \"example.com/m/mid\"\n",
	"cg/a.go":              "package cg\n",
	"cg/c.go":              "package cg\n\nimport \"C\"\nimport _ \"example.com/m/core\"\n",
	"onlytest/a.go":        "package onlytest\n",
	"onlytest/a_test.go":   "package onlytest\n\nimport _ \"example.com/m/core\"\n",
	"ext/a.go":             "package ext\n",
	"ext/a_test.go":        "package ext_test\n\nimport _ \"example.com/m/mid\"\n",
	"pasttest/a.go":        "package pasttest\n\nimport _ \"example.com/m/onlytest\"\n",
	"free/a.go":            "package free\n\nimport _ \"fmt\"\n",
	"free/_skip.go":        "package free\n\nimport _ \"example.com/m/core\"\n",
	"free/.skip.go":        "package free\n\nimport _ \"example.com/m/core\"\n",
	"free/testdata/d/d.go": "package d\n\nimport _ \"example.com/m/core\"\n",
	"nested/go.mod":        "module example.com/m/nested\n\ngo 1.21\n",
	"nested/n/n.go":        "package n\n",
	"nested/u/u.go":        "package u\n\nimport _ \"example.com/m/nested/n\"\n",
}

func writeGoReverse(t *testing.T, files map[string]string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func reverseGo(t *testing.T, root string, seeds ...string) GoPackageReach {
	t.Helper()
	repo, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	got, err := ReverseGoPackages(context.Background(), repo, seeds, defaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// nativeGoDependents asks go list, in six builds and in every module, which
// folders depend on the target folder. The value says only tests do.
func nativeGoDependents(t *testing.T, root string, files map[string]string, target string) map[string]bool {
	t.Helper()
	dirs := map[string]map[string]bool{}
	for name := range files {
		if !strings.HasSuffix(name, ".go") {
			continue
		}
		dir, module := path.Dir(name), path.Dir(name)
		for ; module != "."; module = path.Dir(module) {
			if _, ok := files[path.Join(module, "go.mod")]; ok {
				break
			}
		}
		if dirs[module] == nil {
			dirs[module] = map[string]bool{}
		}
		rel, err := filepath.Rel(module, dir)
		if err != nil {
			t.Fatal(err)
		}
		dirs[module]["./"+filepath.ToSlash(rel)] = true
	}
	type listed struct {
		ImportPath, Dir, ForTest string
		Deps                     []string
	}
	found := map[string]bool{}
	for module, args := range dirs {
		for _, goos := range []string{"linux", "darwin", "windows"} {
			for _, cgo := range []string{"0", "1"} {
				cmd := exec.Command("go", append([]string{"list", "-e", "-deps", "-test", "-json=ImportPath,Dir,ForTest,Deps"}, slices.Sorted(maps.Keys(args))...)...)
				cmd.Dir = filepath.Join(root, module)
				cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH=amd64", "CGO_ENABLED="+cgo, "GOPROXY=off", "GOWORK=", "GOFLAGS=")
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				raw, err := cmd.Output()
				if err != nil {
					t.Fatalf("go list in %s: %v\n%s", module, err, stderr.String())
				}
				byPath := map[string]listed{}
				for dec := json.NewDecoder(bytes.NewReader(raw)); ; {
					var p listed
					if err := dec.Decode(&p); err == io.EOF {
						break
					} else if err != nil {
						t.Fatal(err)
					}
					byPath[p.ImportPath] = p
				}
				for _, p := range byPath {
					test := p.ForTest != "" || strings.HasSuffix(p.ImportPath, ".test")
					dir := p.Dir
					if p.ForTest != "" {
						dir = byPath[p.ForTest].Dir
					}
					rel, err := filepath.Rel(root, dir)
					if err != nil || !filepath.IsLocal(rel) || filepath.ToSlash(rel) == target {
						continue
					}
					if slices.ContainsFunc(p.Deps, func(d string) bool { return byPath[d].Dir == filepath.Join(root, target) }) {
						was, seen := found[filepath.ToSlash(rel)]
						found[filepath.ToSlash(rel)] = test && (!seen || was)
					}
				}
			}
		}
	}
	return found
}

func dependentsOf(r GoPackageReach) map[string]bool {
	out := map[string]bool{}
	for _, p := range r.Packages {
		if p.Depth > 0 {
			out[p.Path] = p.TestOnly
		}
	}
	return out
}

// Every folder of the fixture answers as go list does over six builds.
func TestReverseGoPackagesAgreeWithGoList(t *testing.T) {
	root := writeGoReverse(t, goReverseTree)
	for _, seed := range []string{"core/core.go", "core/core_windows.go", "viatest/v.go", "mid/mid.go", "onlytest/a.go", "nested/n/n.go", "free/a.go"} {
		got := reverseGo(t, root, seed)
		if !got.Complete {
			t.Errorf("%s: incomplete: %+v", seed, got.Stoppers)
		}
		want := nativeGoDependents(t, root, goReverseTree, path.Dir(seed))
		if !maps.Equal(dependentsOf(got), want) {
			t.Errorf("%s: dependents %v, go list %v", seed, dependentsOf(got), want)
		}
	}
	core := dependentsOf(reverseGo(t, root, "core/core.go"))
	want := map[string]bool{"cg": false, "ext": true, "free/testdata/d": false, "mid": false, "onlytest": true, "tagged": false, "top": false, "win": false}
	if !maps.Equal(core, want) {
		t.Errorf("core dependents %v, want %v", core, want)
	}
}

// A replace that joins two modules is native, and the answer says it may be.
func TestReverseGoPackagesReplaceAgreesWithGoList(t *testing.T) {
	files := map[string]string{
		"go.mod":          "module example.com/m\n\ngo 1.21\n",
		"core/core.go":    "package core\n",
		"nested/go.mod":   "module example.com/m/nested\n\ngo 1.21\n\nrequire example.com/m v0.0.0\n\nreplace example.com/m => ../\n",
		"nested/u/u.go":   "package u\n\nimport _ \"example.com/m/core\"\n",
		"nested/lib/l.go": "package lib\n",
		"back/b.go":       "package back\n\nimport _ \"example.com/m/nested/lib\"\n",
		"nested/v/v.go":   "package v\n\nimport _ \"example.com/m/back\"\n",
	}
	root := writeGoReverse(t, files)
	for seed, native := range map[string]string{"core/core.go": "nested/u", "nested/lib/l.go": "back"} {
		if want := nativeGoDependents(t, root, files, path.Dir(seed)); !slices.Contains(slices.Collect(maps.Keys(want)), native) {
			t.Fatalf("%s: go list gives %v, want %s in it", seed, want, native)
		}
		got := reverseGo(t, root, seed)
		if got.Complete || !slices.ContainsFunc(got.Stoppers, func(s GoPackageStop) bool {
			return s.Code == goStopReplace && path.Dir(s.Path) == native && s.To == path.Dir(seed)
		}) {
			t.Errorf("%s: want a replace stop at %s: %+v", seed, native, got)
		}
	}
}

func TestReverseGoPackagesStops(t *testing.T) {
	base := map[string]string{
		"go.mod":       "module example.com/m\n\ngo 1.21\n",
		"core/core.go": "package core\n",
		"use/u.go":     "package use\n\nimport _ \"example.com/m/core\"\n",
	}
	const seed = "core/core.go"
	cases := []struct {
		name string
		add  map[string]string
		seed string
		want []string // code path to
	}{
		{"none", nil, seed, nil},
		{"unparsed file", map[string]string{"bad/b.go": "package bad\nimport (\n"}, seed, []string{"unparsed-go-file bad/b.go "}},
		{"unparsed ignored file", map[string]string{"bad/_b.go": "package bad\nimport (\n"}, seed, nil},
		{"pinned from another module", map[string]string{"o/go.mod": "module example.com/o\n\nrequire example.com/m v1.0.0\n", "o/o.go": "package o\n\nimport _ \"example.com/m/core\"\n"}, seed, nil},
		{"required path inside the tree", map[string]string{"go.mod": "module example.com/m\n\ngo 1.21\n\nrequire example.com/m/core v1.0.0\n"}, seed, nil},
		{"remote replace", map[string]string{"go.mod": "module example.com/m\n\ngo 1.21\n\nreplace example.com/x => example.com/y v1.0.0\n"}, seed, nil},
		{"replace renames a folder", map[string]string{
			"go.mod":         "module example.com/m\n\ngo 1.21\n\nreplace example.com/x => ./third/x\n",
			"third/x/go.mod": "module example.com/other\n", "third/x/p/p.go": "package p\n", "z/z.go": "package z\n\nimport _ \"example.com/x/p\"\n",
		}, "third/x/p/p.go", []string{"replace z/z.go third/x/p"}},
		{"replace elsewhere", map[string]string{"go.mod": "module example.com/m\n\ngo 1.21\n\nreplace example.com/x => ./third/x\n"}, seed, nil},
		{"replace by absolute path", map[string]string{"go.mod": "module example.com/m\n\ngo 1.21\n\nreplace example.com/x => /x\n", "z/z.go": "package z\n\nimport _ \"example.com/x/p\"\n"}, seed, []string{"replace z/z.go "}},
		{"workspace", map[string]string{"go.work": "go 1.21\n\nuse (\n\t.\n\t./o\n)\n", "o/go.mod": "module example.com/o\n", "o/o.go": "package o\n\nimport _ \"example.com/m/core\"\n"}, seed, []string{"workspace o/o.go core"}},
		{"workspace names a module by absolute path", map[string]string{"go.work": "go 1.21\n\nuse ./o\nuse /x\n", "o/go.mod": "module example.com/o\n", "o/o.go": "package o\n\nimport _ \"example.com/m/core\"\n"}, seed, []string{"workspace go.work "}},
		{"unread workspace", map[string]string{"go.work": "nonsense (\n"}, seed, []string{"unread-go-work go.work "}},
		{"vendor", map[string]string{"vendor/example.com/m/core/c.go": "package core\n"}, seed, []string{"vendor use/u.go core"}},
		{"vendored seed", map[string]string{"vendor/example.com/x/x.go": "package x\n", "z/z.go": "package z\n\nimport _ \"example.com/x\"\n"}, "vendor/example.com/x/x.go", []string{"vendor z/z.go vendor/example.com/x"}},
		{"manifest without a module", map[string]string{"o/go.mod": "", "o/o.go": "package o\n"}, seed, []string{"unread-go-mod o/go.mod "}},
		{"manifest that governs nothing", map[string]string{"o/go.mod": "nonsense (\n"}, seed, nil},
		{"no module", map[string]string{"go.mod": "", "core/go.mod": "module example.com/m/core\n"}, seed, []string{"unread-go-mod go.mod "}},
		{"name the standard library may own", map[string]string{"go.mod": "module log\n"}, seed, []string{"standard-name core "}},
		{"relative import", map[string]string{"r/r.go": "package r\n\nimport _ \"../core\"\n"}, seed, []string{"relative-import r/r.go core"}},
		{"path the go command refuses", map[string]string{"r/r.go": "package r\n\nimport _ \"example.com/m/../m/core\"\n"}, seed, nil},
		{"seed not in the tree", nil, "core/gone.go", []string{"unread-seed core/gone.go "}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := maps.Clone(base)
			maps.Copy(files, c.add)
			got := reverseGo(t, writeGoReverse(t, files), c.seed)
			var stops []string
			for _, s := range got.Stoppers {
				stops = append(stops, fmt.Sprintf("%s %s %s", s.Code, s.Path, s.To))
				if s.Reason == "" {
					t.Errorf("%s has no reason", s.Code)
				}
			}
			if !slices.Equal(stops, c.want) || got.Complete != (len(c.want) == 0) {
				t.Errorf("complete %v, stops %q, want %q", got.Complete, stops, c.want)
			}
		})
	}
	delete(base, "go.mod")
	got := reverseGo(t, writeGoReverse(t, base), seed)
	if len(got.Stoppers) != 1 || got.Stoppers[0].Code != goStopNoModule {
		t.Errorf("no go.mod: %+v", got.Stoppers)
	}
}

func TestReverseGoPackagesLinksAndLimits(t *testing.T) {
	files := maps.Clone(goReverseTree)
	files["gen/gen.go"] = "// Code generated by x. DO NOT EDIT.\n\npackage gen\n\nimport _ \"example.com/m/core\"\n\n//" + strings.Repeat("x", int(defaultLimits().FileBytes)) + "\n"
	files["link/l.go"] = "package link\n\nimport _ \"example.com/m/linked/p\"\n"
	root := writeGoReverse(t, files)
	if got := reverseGo(t, root, "core/core.go"); !got.Complete || !slices.ContainsFunc(got.Packages, func(p GoPackageNode) bool { return p.Path == "gen" }) {
		t.Errorf("a large generated file is read: %+v", got.Stoppers)
	}
	for name, code := range map[string]string{"linked": goStopPath, "top/more.go": goStopFile} {
		link := filepath.Join(root, filepath.FromSlash(name))
		if err := os.Symlink(filepath.Join(root, "core"), link); err != nil {
			t.Skip(err)
		}
		if got := reverseGo(t, root, "core/core.go"); len(got.Stoppers) != 1 || got.Stoppers[0].Code != code {
			t.Errorf("%s: want one %s stop: %+v", name, code, got.Stoppers)
		}
		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
	}

	const user = "package z\n\nimport _ \"example.com/x/p\"\n"
	for _, c := range []struct {
		name, link, target string
		add                map[string]string
		code, at           string
	}{
		{"replace names a link", "linked", "third/x", map[string]string{"go.mod": "module example.com/m\n\ngo 1.21\n\nreplace example.com/x => ./linked\n"}, goStopPath, "z/z.go"},
		{"replace goes through a link", "linked", "third", map[string]string{"go.mod": "module example.com/m\n\ngo 1.21\n\nreplace example.com/x => ./linked/x\n"}, goStopPath, "z/z.go"},
		{"vendor is a link", "vendor", "ven", map[string]string{"ven/example.com/x/p/p.go": "package p\n"}, goStopPath, "z/z.go"},
		{"vendored module is a link", "vendor/example.com/x", "third/x", map[string]string{"vendor/modules.txt": ""}, goStopPath, "z/z.go"},
		{"workspace uses a link", "linked", "third/x", map[string]string{"go.work": "go 1.21\n\nuse (\n\t.\n\t./linked\n)\n"}, goStopWorkspace, "go.work"},
		{"relative import through a link", "linked", "third/x", map[string]string{"z/z.go": "package z\n\nimport _ \"../linked/p\"\n"}, goStopPath, "z/z.go"},
	} {
		tree := map[string]string{"go.mod": "module example.com/m\n\ngo 1.21\n", "third/x/go.mod": "module example.com/x\n", "third/x/p/p.go": "package p\n", "z/z.go": user}
		maps.Copy(tree, c.add)
		root := writeGoReverse(t, tree)
		link := filepath.Join(root, filepath.FromSlash(c.link))
		if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(root, filepath.FromSlash(c.target)), link); err != nil {
			t.Skip(err)
		}
		got := reverseGo(t, root, "third/x/p/p.go")
		if got.Complete || len(got.Stoppers) != 1 || got.Stoppers[0].Code != c.code || got.Stoppers[0].Path != c.at {
			t.Errorf("%s: want one %s stop at %s: %+v", c.name, c.code, c.at, got.Stoppers)
		}
	}

	// A path that leaves the tree can lead back into it by the folder's name.
	back := writeGoReverse(t, map[string]string{"third/x/go.mod": "module example.com/x\n", "third/x/p/p.go": "package p\n", "z/z.go": user})
	manifest := "module example.com/m\n\ngo 1.21\n\nreplace example.com/x => ../" + filepath.Base(back) + "/third/x\n"
	if err := os.WriteFile(filepath.Join(back, "go.mod"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := reverseGo(t, back, "third/x/p/p.go"); len(got.Stoppers) != 1 || got.Stoppers[0].Code != goStopReplace || got.Stoppers[0].To != "third/x/p" {
		t.Errorf("a replace that leads back: %+v", got.Stoppers)
	}

	repo, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	small := defaultLimits()
	small.Bytes = 100
	got, err := ReverseGoPackages(context.Background(), repo, []string{"core/core.go"}, small)
	if err != nil || got.Complete {
		t.Errorf("byte limit: complete %v, error %v", got.Complete, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, err := ReverseGoPackages(ctx, repo, []string{"core/core.go"}, defaultLimits()); err != nil || got.Complete {
		t.Errorf("canceled: complete %v, error %v", got.Complete, err)
	}
	for _, seed := range []string{"core", "../x.go", "README.md"} {
		if _, err := ReverseGoPackages(context.Background(), repo, []string{seed}, defaultLimits()); err == nil {
			t.Errorf("seed %q is accepted", seed)
		}
	}
}

// A changed test file reaches the tests of its own folder and nothing else,
// even where another file is unread. A file the go command ignores reaches none.
func TestReverseGoPackagesTestSeed(t *testing.T) {
	files := maps.Clone(goReverseTree)
	files["bad/b.go"] = "package bad\nimport (\n"
	root := writeGoReverse(t, files)
	got := reverseGo(t, root, "core/core_test.go")
	want := []GoPackageNode{{Path: "core", ImportPath: "example.com/m/core", TestOnly: true}}
	if !got.Complete || !slices.Equal(got.Packages, want) || len(got.Arcs) != 0 {
		t.Errorf("test seed: %+v", got)
	}
	if got := reverseGo(t, root, "free/_skip.go"); !got.Complete || len(got.Packages) != 0 {
		t.Errorf("ignored seed: %+v", got)
	}
}

func TestReverseGoPackagesArcs(t *testing.T) {
	root := writeGoReverse(t, goReverseTree)
	got := reverseGo(t, root, "core/core.go")
	if again := reverseGo(t, root, "core/core.go"); !reflect.DeepEqual(got, again) {
		t.Error("two runs differ")
	}
	want := []GoPackageArc{
		{From: "cg", To: "core", File: "cg/c.go", Line: 4, BuildTagged: true},
		{From: "ext", To: "mid", File: "ext/a_test.go", Line: 3, Test: true},
		{From: "free/testdata/d", To: "core", File: "free/testdata/d/d.go", Line: 3},
		{From: "mid", To: "core", File: "mid/mid.go", Line: 3},
		{From: "onlytest", To: "core", File: "onlytest/a_test.go", Line: 3, Test: true},
		{From: "tagged", To: "mid", File: "tagged/b.go", Line: 5, BuildTagged: true},
		{From: "top", To: "mid", File: "top/top.go", Line: 3},
		{From: "win", To: "core", File: "win/a_windows.go", Line: 3, BuildTagged: true},
	}
	if !slices.Equal(got.Arcs, want) {
		t.Errorf("arcs %+v, want %+v", got.Arcs, want)
	}
}

// The target names are the ones go/build applies to a file name.
func TestReverseGoPackagesTargetNames(t *testing.T) {
	ctxt := build.Default
	ctxt.GOOS, ctxt.GOARCH = "none", "none"
	ctxt.OpenFile = func(string) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("package p\n")), nil }
	for _, name := range append(append([]string{"none", "unix", "gc"}, goFileOS...), goFileArch...) {
		in, err := ctxt.MatchFile("", "a_"+name+".go")
		if err != nil {
			t.Fatal(err)
		}
		if known := slices.Contains(goFileOS, name) || slices.Contains(goFileArch, name); known == in && name != "none" {
			t.Errorf("%s: listed %v, go/build builds it %v", name, known, in)
		}
	}
	raw, err := exec.Command("go", "tool", "dist", "list").Output()
	if err != nil {
		t.Skip(err)
	}
	for _, target := range strings.Fields(string(raw)) {
		goos, arch, _ := strings.Cut(target, "/")
		if !slices.Contains(goFileOS, goos) || !slices.Contains(goFileArch, arch) {
			t.Errorf("%s is not listed", target)
		}
	}
}
