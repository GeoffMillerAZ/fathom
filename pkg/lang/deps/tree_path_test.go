package deps

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"unicode/utf8"
)

// LX-63: a tracked path is data. These names sit outside the written-operand
// grammar and must still be read, and round-trip, as literal tree paths.
var literalTreeNames = []string{
	"[...slug]", "(group)", "{a,b}", "#hash", "日本語", "two words",
	"won't", `say "hi"`, "a,b", `back\slash`,
}

func TestTreePathAdmission(t *testing.T) {
	for _, name := range literalTreeNames {
		for _, p := range []string{name, "app/" + name, "app/" + name + "/page.ts"} {
			if !validTreePath(p) {
				t.Errorf("tree path %q refused", p)
			}
		}
		if name != "two words" && validPath(name) {
			t.Errorf("operand grammar widened: %q admitted", name)
		}
	}
	for _, p := range []string{
		"", ".", "..", "a/./b", "a/../b", "/a", "a/", "a//b", "a\x00b", "a\x1fb", "a\tb", "a\nb", "a\x7fb",
		"a\u0080b", "a\u0085b", "a\u009fb", "app/x\u0090/page.ts", "a/\xffb", strings.Repeat("a", maxIdentityBytes+1),
	} {
		if validTreePath(p) {
			t.Errorf("tree path %q admitted", p)
		}
	}
	for _, p := range []string{"a/b.ts", "a b/c", "x@1/+~-"} {
		if !validPath(p) || !validTreePath(p) {
			t.Errorf("incumbent path %q not admitted by both rules", p)
		}
	}
}

func literalTreeRepo(names []string) fstest.MapFS {
	repo := fstest.MapFS{}
	for _, name := range names {
		repo["app/"+name+"/page.ts"] = &fstest.MapFile{Data: []byte("import { u } from \"./util\";\nimport \"left-pad\";\n")}
		repo["app/"+name+"/util.ts"] = &fstest.MapFile{Data: []byte("export const u = 1;\n")}
	}
	return repo
}

func readLiteralTree(t *testing.T, repo fstest.MapFS, names []string) []FileDeps {
	t.Helper()
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	var inputs []Input
	for _, name := range names {
		inputs = append(inputs, Input{Path: "app/" + name + "/page.ts"})
	}
	got, err := r.ReadFiles(context.Background(), repo, inputs)
	if err != nil {
		t.Fatalf("ReadFiles: %v", err)
	}
	return got
}

func assertLiteralRoundTrip(t *testing.T, names []string, got []FileDeps) {
	t.Helper()
	for _, name := range names {
		from, to := "app/"+name+"/page.ts", "app/"+name+"/util.ts"
		i := slices.IndexFunc(got, func(f FileDeps) bool { return f.Path == from })
		if i < 0 {
			t.Fatalf("%q not read", from)
		}
		if !hasEdge(got[i], KindImport, ResolvedFile, to) {
			t.Errorf("%q: missing literal edge to %q: %+v", name, to, got[i])
		}
		for _, e := range got[i].Edges {
			if e.From != from {
				t.Errorf("%q: edge from %q", name, e.From)
			}
		}
	}
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var back []FileDeps
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, got) {
		t.Fatalf("JSON round trip changed the result:\n%s", data)
	}
}

func TestTreePathReadsLiteralNames(t *testing.T) {
	got := readLiteralTree(t, literalTreeRepo(literalTreeNames), literalTreeNames)
	assertLiteralRoundTrip(t, literalTreeNames, got)
}

// A literal directory must not block the package-absence proof: the tree
// reads exactly as the same tree with an incumbent-grammar name does.
func TestTreePathKeepsAbsenceProof(t *testing.T) {
	for _, name := range literalTreeNames {
		odd := readLiteralTree(t, literalTreeRepo([]string{name}), []string{name})
		plain := readLiteralTree(t, literalTreeRepo([]string{"plain"}), []string{"plain"})
		if len(odd) != 1 || len(plain) != 1 {
			t.Fatalf("%q: %d and %d files", name, len(odd), len(plain))
		}
		odd[0].Path, plain[0].Path = "", ""
		for i := range odd[0].Edges {
			odd[0].Edges[i].From, odd[0].Edges[i].To = "", strings.Replace(odd[0].Edges[i].To, name, "plain", 1)
		}
		for i := range plain[0].Edges {
			plain[0].Edges[i].From = ""
		}
		for _, f := range []*FileDeps{&odd[0], &plain[0]} {
			for i := range f.Unknowns {
				f.Unknowns[i].From = ""
			}
		}
		if !reflect.DeepEqual(odd[0], plain[0]) {
			t.Errorf("%q reads differently from an incumbent name:\n%+v\n%+v", name, odd[0], plain[0])
		}
	}
}

// Written operands keep the grammar they have today.
func TestTreePathOperandGrammarUnchanged(t *testing.T) {
	repo := fstest.MapFS{
		"app/[x].ts":        &fstest.MapFile{Data: []byte("export const x = 1;\n")},
		"app/[x]/index.ts":  &fstest.MapFile{Data: []byte("export const x = 1;\n")},
		"app/main.ts":       &fstest.MapFile{Data: []byte("import \"./[x]\";\nimport \"./(g)/y\";\n")},
		"app/(g)/y.ts":      &fstest.MapFile{Data: []byte("export const y = 1;\n")},
		"app/[d]/inside.ts": &fstest.MapFile{Data: []byte("import \"./{w}\";\n")},
		"app/[d]/{w}.ts":    &fstest.MapFile{Data: []byte("export const w = 1;\n")},
	}
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.ReadFiles(context.Background(), repo, []Input{{Path: "app/main.ts"}, {Path: "app/[d]/inside.ts"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range got {
		for _, e := range f.Edges {
			if e.Kind == KindImport && e.Resolution == ResolvedFile {
				t.Errorf("%s: operand outside the grammar resolved to %q", f.Path, e.To)
			}
		}
		if !hasUnknown(f, UnknownUnsupportedConstruct) {
			t.Errorf("%s: operand outside the grammar left no unknown: %+v", f.Path, f)
		}
	}
	tree := strings.Join([]string{"[d]", "x.ts"}, "/")
	if tsjsJoin(".", tree) != "" || tsjsJoin("app/[d]", "./x") != "app/[d]/x" {
		t.Errorf("join: operand %q or literal directory misjudged", tree)
	}
}

func randomTreeName(rng *rand.Rand) string {
	pool := []rune("abcXYZ019 !\"#$%&'()*+,-.:;<=>?@[\\]^_`{|}~é日😀ßЖ")
	for {
		var b strings.Builder
		for n := 1 + rng.IntN(12); n > 0; n-- {
			b.WriteRune(pool[rng.IntN(len(pool))])
		}
		name := b.String()
		if name != "." && name != ".." && name != "util.ts" && utf8.ValidString(name) {
			return name
		}
	}
}

func TestTreePathPropertyGeneratedNames(t *testing.T) {
	rng := rand.New(rand.NewPCG(63, 1))
	for range 64 {
		names := []string{randomTreeName(rng), randomTreeName(rng), randomTreeName(rng)}
		slices.Sort(names)
		names = slices.Compact(names)
		for _, name := range names {
			if !validTreePath(path.Join("app", name, "page.ts")) {
				t.Fatalf("generated valid name %q refused", name)
			}
		}
		assertLiteralRoundTrip(t, names, readLiteralTree(t, literalTreeRepo(names), names))
	}
}

// A workspace manifest inside a literal directory still declares its package:
// an import of that name is not proven external.
func TestTreePathAbsenceProofReadsLiteralManifest(t *testing.T) {
	src := []byte("import \"@invented/bracket\";\n")
	read := func(manifest string) FileDeps {
		t.Helper()
		repo := fstest.MapFS{
			"main.ts":      {Data: src},
			"package.json": {Data: []byte(`{"dependencies":{"@invented/bracket":"1.0.0"}}`)},
		}
		if manifest != "" {
			repo[manifest] = &fstest.MapFile{Data: []byte(`{"name":"@invented/bracket"}`)}
		}
		r, err := New()
		if err != nil {
			t.Fatal(err)
		}
		got, err := r.ReadFile(context.Background(), repo, Input{Path: "main.ts"}, src)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if absent := read(""); !hasEdge(absent, KindImport, ResolvedExternal, "npm:@invented/bracket") {
		t.Fatalf("control: no manifest should read external: %+v", absent)
	}
	for _, manifest := range []string{"app/x/package.json", "app/[x]/package.json", "app/(group)/package.json"} {
		got := read(manifest)
		if got.Complete || slices.ContainsFunc(got.Edges, func(e Edge) bool { return e.Resolution == ResolvedExternal }) {
			t.Errorf("%s: declared package read as external: %+v", manifest, got)
		}
	}
}
