package deps_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// LX-63 round 2: the Dockerfile reader checks the operand written in the
// Dockerfile by the operand grammar and a joined tree path by the tree rule.

// literalDockerRead reads dir+"/Dockerfile" and returns it with dir replaced
// by "D" in every path, so two directories can be compared byte for byte.
func literalDockerRead(t *testing.T, dir, src string, extra fstest.MapFS) deps.FileDeps {
	t.Helper()
	repo := fstest.MapFS{dir + "/Dockerfile": {Data: []byte(src)}, dir + "/a.txt": {}}
	for name, file := range extra {
		repo[name] = file
	}
	f := readDockerFixture(t, dir+"/Dockerfile", src, repo)
	f.Path = strings.Replace(f.Path, dir, "D", 1)
	for i := range f.Edges {
		f.Edges[i].From = strings.Replace(f.Edges[i].From, dir, "D", 1)
		f.Edges[i].To = strings.Replace(f.Edges[i].To, dir, "D", 1)
	}
	for i := range f.Unknowns {
		f.Unknowns[i].From = strings.Replace(f.Unknowns[i].From, dir, "D", 1)
		f.Unknowns[i].Raw = strings.Replace(f.Unknowns[i].Raw, dir, "D", 1)
	}
	return f
}

func TestTreePathDockerfileInLiteralDirectory(t *testing.T) {
	src := "FROM scratch\nCOPY a.txt .\n"
	plain := literalDockerRead(t, "app/x", src, nil)
	for _, dir := range []string{"app/[x]", "app/(group)", "app/{a,b}", "app/#hash"} {
		got := literalDockerRead(t, dir, src, nil)
		if !reflect.DeepEqual(got, plain) {
			t.Errorf("%s/Dockerfile reads differently from app/x/Dockerfile:\n%+v\n%+v", dir, got, plain)
		}
		for _, u := range got.Unknowns {
			if u.Code == deps.UnknownMissingConfig && u.Raw == "" {
				t.Errorf("%s: false missing-config for an absent ignore file: %+v", dir, got.Unknowns)
			}
		}
	}
}

func TestTreePathDockerContextWalksLiteralDirectories(t *testing.T) {
	repo := fstest.MapFS{
		"app/[x]/a.txt":     {},
		"app/(g)/b.txt":     {},
		"app/plain/c.txt":   {},
		"site/[slug]/p.txt": {},
	}
	src := "FROM scratch\nCOPY app .\nCOPY site/*/p.txt .\nCOPY app/(g)/b.txt .\n"
	f := readDockerFixture(t, "Dockerfile", src, repo)
	var got []string
	for _, e := range f.Edges {
		if e.Kind == deps.KindBuildInput {
			got = append(got, e.To)
		}
	}
	slices.Sort(got)
	if want := []string{"app/(g)/b.txt", "app/[x]/a.txt", "app/plain/c.txt", "site/[slug]/p.txt"}; !slices.Equal(got, want) {
		t.Errorf("walked targets = %q, want %q", got, want)
	}
	// The written operand app/(g)/b.txt keeps the operand grammar.
	if !slices.ContainsFunc(f.Unknowns, func(u deps.Unknown) bool {
		return u.Line == 4 && u.Code == deps.UnknownUnsupportedConstruct
	}) {
		t.Errorf("written operand outside the grammar left no unknown: %+v", f.Unknowns)
	}
}

// A pack target joins a written operand to the pack file's directory: the
// operand keeps its grammar and the joined path follows the tree rule.
func TestTreePathPackTargetInLiteralDirectory(t *testing.T) {
	parser, err := lang.New(lang.WithDialects(packFS()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = parser.Close() })
	reader, err := deps.New(deps.WithPack(parser, "task-spec", map[string]deps.Kind{"loads": deps.KindImport}), deps.TrustUnmeasured("task-spec"))
	if err != nil {
		t.Fatal(err)
	}
	read := func(dir, operand string) deps.FileDeps {
		t.Helper()
		name := dir + "/main.task.json"
		src := []byte(`{"name":"prepare","imports":["` + operand + `"]}`)
		repo := fstest.MapFS{name: {Data: src}, dir + "/base.yaml": {}, dir + "/(g).yaml": {}}
		f, err := reader.ReadFile(t.Context(), repo, deps.Input{Path: name, Dialect: "task-spec"}, src)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	for _, dir := range []string{"overlays/env", "overlays/[env]", "overlays/(group)"} {
		f := read(dir, "base.yaml")
		if !f.Complete || len(f.Unknowns) != 0 || len(f.Edges) != 1 || f.Edges[0].To != dir+"/base.yaml" ||
			f.Edges[0].Resolution != deps.ResolvedFile {
			t.Errorf("%s: base.yaml did not resolve: %+v", dir, f)
		}
		f = read(dir, "(g).yaml")
		if len(f.Edges) != 0 || !slices.ContainsFunc(f.Unknowns, func(u deps.Unknown) bool { return u.Code == deps.UnknownUnresolvedAlias }) {
			t.Errorf("%s: written operand outside the grammar resolved: %+v", dir, f)
		}
	}
}
