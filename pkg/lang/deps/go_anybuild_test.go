package deps_test

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func goReadOne(t *testing.T, repo fstest.MapFS, path string, opts ...deps.Option) deps.FileDeps {
	t.Helper()
	reader, err := deps.New(append(opts, deps.TrustUnmeasured("go"))...)
	if err != nil {
		t.Fatal(err)
	}
	f, err := reader.ReadFile(t.Context(), repo, deps.Input{Path: path, Dialect: "go"}, repo[path].Data)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func goArcs(f deps.FileDeps) []string {
	var out []string
	for _, e := range f.Edges {
		if e.Kind == deps.KindConfigRef {
			continue
		}
		s := string(e.Kind) + " " + e.To
		if e.BuildTagged {
			s += " tagged"
		}
		out = append(out, s)
	}
	slices.Sort(out)
	return out
}

func TestGoExternalTest(t *testing.T) {
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	const mod = "module example.org/control\ngo 1.26\n"
	for _, c := range []struct {
		name, test string
		others     map[string]string
		complete   bool
		arcs       []string
	}{
		{name: "imports its package", test: "package p_test\nimport _ \"example.org/control/p\"\n",
			others: map[string]string{"p/p.go": "package p\n"}, complete: true, arcs: []string{"import p"}},
		{name: "no written import", test: "package p_test\n",
			others: map[string]string{"p/p.go": "package p\n"}, complete: true, arcs: []string{"import p"}},
		{name: "no package file", test: "package p_test\nimport _ \"example.org/control/p\"\n"},
		{name: "two names", test: "package p_test\n", others: map[string]string{"p/p.go": "package p\n", "p/q.go": "package q\n"}},
		{name: "unparsed file", test: "package p_test\n", others: map[string]string{"p/p.go": "package p\n", "p/q.go": "not Go\n"}},
		{name: "tagged only", test: "package p_test\n", others: map[string]string{"p/p_linux.go": "package p\n"}},
	} {
		repo := fstest.MapFS{"go.mod": file(mod), "p/p_test.go": file(c.test)}
		for name, src := range c.others {
			repo[name] = file(src)
		}
		f := goReadOne(t, repo, "p/p_test.go")
		if f.Complete != c.complete || (c.complete && !slices.Equal(goArcs(f), c.arcs)) {
			t.Errorf("%s: complete=%v arcs=%v unknowns=%+v", c.name, f.Complete, goArcs(f), f.Unknowns)
		}
	}
}

// A file no build includes, by its constraint or by its name and constraint
// together, is no sibling and no target, and reads as it does without the flag.
func TestGoAnyBuildNeverBuilt(t *testing.T) {
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	repo := fstest.MapFS{
		"go.mod":        file("module example.org/control\ngo 1.26\n"),
		"a.go":          file("package control\nimport _ \"example.org/control/only\"\n"),
		"b.go":          file("package control\n"),
		"gen.go":        file("//go:build ignore\n\npackage main\n"),
		"n_linux.go":    file("//go:build windows\n\npackage control\n"),
		"y_linux.go":    file("//go:build android\n\npackage control\n"),
		"only/x_arm.go": file("//go:build amd64\n\npackage only\n"),
	}
	f := goReadOne(t, repo, "a.go", deps.WithAnyGoBuild())
	want := []string{"build-input b.go", "build-input y_linux.go tagged"}
	if !slices.Equal(goArcs(f), want) || f.Complete {
		t.Errorf("arcs=%v unknowns=%+v", goArcs(f), f.Unknowns)
	}
	if b := goReadOne(t, repo, "b.go", deps.WithAnyGoBuild()); !b.Complete {
		t.Errorf("never-built sibling stops: %+v", b.Unknowns)
	}
	never := goReadOne(t, repo, "n_linux.go", deps.WithAnyGoBuild())
	plain := goReadOne(t, repo, "n_linux.go")
	if never.Complete || !slices.Equal(goArcs(never), goArcs(plain)) || len(never.Unknowns) != len(plain.Unknowns) {
		t.Errorf("never-built file: %+v, without the flag %+v", never, plain)
	}
}
