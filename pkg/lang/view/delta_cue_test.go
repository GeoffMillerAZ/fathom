package view_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/parser"
	"cuelang.org/go/cue/scanner"
	"cuelang.org/go/cue/token"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/cue"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const cueDeltaBase = `package p

import "strings"

#Service: {
	name!: strings.MinRunes(1)
	port?: int & >0
	labels: {
		team: "a"
		tier: 1
	}
	tags: [{key: "k"}]
}
config: {
	replicas: 2
	image: tag: "v1"
	"quoted-key": true
}
"a.b": 1
a: b: 2
dup: {x: 1}
dup: {y: 2}
let shared = 1
[string]: _
if true {
	guarded: {inner: 1}
}
both: {left: 1} & {right: 2}
closed: close({shut: 1})
`

// cueDeltaEdits are replacements in cueDeltaBase. An empty old text appends.
var cueDeltaEdits = [][2]string{
	{"name!: strings.MinRunes(1)", "name!: strings.MinRunes(2)"},
	{"port?: int & >0", "port!: int & >0"},
	{"port?: int & >0", "port: int & >0"},
	{"port?: int & >0", "port?: int & >1"},
	{"\tport?: int & >0\n", ""},
	{"team: \"a\"", "team: \"b\""},
	{"team: \"a\"", "squad: \"a\""},
	{"tier: 1", "tier: 1\n\t\tzone: 2"},
	{"\t\ttier: 1\n", ""},
	{"key: \"k\"", "key: \"z\""},
	{"tags: [{key: \"k\"}]", "tags: [{key: \"k\"}, {other: 1}]"},
	{"replicas: 2", "replicas: 3"},
	{"\treplicas: 2\n", ""},
	{"image: tag: \"v1\"", "image: tag: \"v2\""},
	{"image: tag: \"v1\"", "image: digest: \"v1\""},
	{"\"quoted-key\": true", "\"quoted-key\": false"},
	{"\"a.b\": 1", "\"a.b\": 3"},
	{"\"a.b\": 1\n", ""},
	{"a: b: 2", "a: b: 4"},
	{"a: b: 2", "a: c: 2"},
	{"dup: {x: 1}", "dup: {x: 5}"},
	{"dup: {y: 2}\n", ""},
	{"let shared = 1", "let shared = 2"},
	{"[string]: _", "[string]: {p: 1}"},
	{"inner: 1", "inner: 2"},
	{"left: 1", "left: 3"},
	{"shut: 1", "shut: 2"},
	{"#Service:", "#Server:"},
	{"", "extra: {deep: {deeper: 1}}\n"},
	{"", "#New: {f?: string}\n"},
	{"", "_hidden: 1\n"},
	{"", "multi: \"\"\"\n\t{ not: a field }\n\t\"\"\"\n"},
	{"", "raw: #\"{ \\#(1) }\"#\n"},
	{"", "guarded: 1\n"},
	{"config: {", "config: {\n\tadded: {n: 1}"},
	{"config: {", "moved: {"},
	{"guarded: {inner: 1}", "other: {inner: 1}"},
	{"import \"strings\"", "import (\n\t\"strings\"\n\t\"list\"\n)"},
}

func readCUE(t *testing.T, r *lang.Reader, src string) lang.Result {
	t.Helper()
	got, err := r.Extract(t.Context(), lang.File{Path: "d/a.cue", Src: []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func cueDeltaOf(t *testing.T, r *lang.Reader, before, after string) view.DeltaDoc {
	t.Helper()
	return view.Delta("d/a.cue", readCUE(t, r, before), readCUE(t, r, after),
		view.Sources{Before: []byte(before), After: []byte(after)})
}

// cueOracle reads, with CUE's parser, how often each field name is written
// and the tokens of each field reached through plain struct braces.
func cueOracle(t *testing.T, src string) (all map[string]int, plain map[string]string) {
	t.Helper()
	f, err := parser.ParseFile("a.cue", src)
	if err != nil {
		t.Fatal(err)
	}
	all, plain = map[string]int{}, map[string]string{}
	tokens := func(from, to int) string {
		var s scanner.Scanner
		s.Init(token.NewFile("f", -1, to-from), []byte(src[from:to]), nil, 0)
		var out []string
		for {
			_, kind, lit := s.Scan()
			if kind == token.EOF {
				return strings.Join(out, " ")
			}
			if kind != token.COMMA {
				out = append(out, kind.String()+lit)
			}
		}
	}
	var walk func(n ast.Node, prefix string, reached bool)
	walk = func(n ast.Node, prefix string, reached bool) {
		ast.Walk(n, func(child ast.Node) bool {
			field, ok := child.(*ast.Field)
			if !ok {
				return true
			}
			label, _, err := ast.LabelName(field.Label)
			name := prefix + label
			through := reached && err == nil && !strings.Contains(label, ".")
			direct := false
			if file, ok := n.(*ast.File); ok {
				direct = slices.ContainsFunc(file.Decls, func(d ast.Decl) bool { return d == child })
			} else if s, ok := n.(*ast.StructLit); ok {
				direct = slices.ContainsFunc(s.Elts, func(d ast.Decl) bool { return d == child })
			}
			if err == nil {
				all[name]++
				if direct && through {
					plain[name] = tokens(field.Pos().Offset(), field.End().Offset())
				}
			}
			inner, isStruct := field.Value.(*ast.StructLit)
			if isStruct {
				walk(inner, name+".", direct && through)
			} else {
				walk(field.Value, name+".", false)
			}
			return false
		}, nil)
	}
	walk(f, "", true)
	return all, plain
}

func TestDeltaCUE(t *testing.T) {
	r, err := lang.New(cue.Option())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if len(cueDeltaEdits) < 30 {
		t.Fatalf("%d seeded edits", len(cueDeltaEdits))
	}
	total := 0
	for i, edit := range cueDeltaEdits {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			after := cueDeltaBase + edit[1]
			if edit[0] != "" {
				if !strings.Contains(cueDeltaBase, edit[0]) {
					t.Fatalf("edit misses %q", edit[0])
				}
				after = strings.Replace(cueDeltaBase, edit[0], edit[1], 1)
			}
			oldAll, oldPlain := cueOracle(t, cueDeltaBase)
			newAll, newPlain := cueOracle(t, after)
			want := []string{}
			for name, old := range oldPlain {
				switch now, ok := newPlain[name]; {
				case oldAll[name] != 1 || newAll[name] > 1:
				case ok && now != old:
					want = append(want, "changed "+name)
				case newAll[name] == 0:
					want = append(want, "removed "+name)
				}
			}
			for name := range newPlain {
				if newAll[name] == 1 && oldAll[name] == 0 {
					want = append(want, "added "+name)
				}
			}
			doc := cueDeltaOf(t, r, cueDeltaBase, after)
			got := []string{}
			for _, e := range doc.Entries {
				got = append(got, e.Kind+" "+e.Identity.Name)
			}
			slices.Sort(want)
			slices.Sort(got)
			if doc.Partial || !slices.Equal(got, want) {
				t.Fatalf("%q: got %v, want %v (%+v)", edit, got, want, doc.Residuals)
			}
			total += len(want)
		})
	}
	if total < 30 {
		t.Fatalf("only %d expected entries", total)
	}
	reformatted := strings.NewReplacer("\t", "    ", "{x: 1}", "{\n x: 1\n}", "a: b: 2", "a:   b:   2 // note").
		Replace("// leading\n" + cueDeltaBase)
	commented := strings.NewReplacer("labels: {\n", "labels: { // inside\n\t\t// above\n", "tier: 1\n", "tier: 1 // {after: 1}\n\t\t// last\n",
		"replicas: 2\n", "\n\t// doc: {x: 1}\n\treplicas: 2\n", "guarded: {", "// doc\n\tguarded: {").Replace(cueDeltaBase)
	for name, after := range map[string]string{"same": cueDeltaBase, "reformatted": reformatted, "commented": commented} {
		doc := cueDeltaOf(t, r, cueDeltaBase, after)
		if len(doc.Entries) != 0 {
			t.Errorf("%s: %+v", name, doc.Entries)
		}
		reasons := map[string]bool{}
		for _, x := range doc.Residuals {
			reasons[x.Record+" "+x.Reason] = true
		}
		for _, want := range []string{"<file> outside-exact-scope", "package outside-exact-scope", "import outside-exact-scope",
			"let outside-exact-scope", "pattern outside-exact-scope", "symbol unknown-occurrence", "symbol unknown-scope"} {
			if !reasons[want] {
				t.Errorf("%s: no residual %q in %+v", name, want, doc.Residuals)
			}
		}
	}
	for name, after := range map[string]string{
		"crlf":  strings.ReplaceAll(cueDeltaBase, "\n", "\r\n"),
		"bom":   "\ufeff" + cueDeltaBase,
		"parse": cueDeltaBase + "broken: {\n",
	} {
		for _, pair := range [][2]string{{cueDeltaBase, after}, {after, cueDeltaBase}, {"", after}} {
			doc := cueDeltaOf(t, r, pair[0], pair[1])
			n := 0
			for _, x := range doc.Residuals {
				if x.Record == "symbol" && x.Reason == "no-fingerprint" {
					n++
				}
			}
			if len(doc.Entries) != 0 || n != 1 {
				t.Errorf("%s: %+v %+v", name, doc.Entries, doc.Residuals)
			}
		}
	}
	doc := cueDeltaOf(t, r, "", "a: 1\n")
	if len(doc.Entries) != 1 || doc.Entries[0].Kind != "added" {
		t.Errorf("new file without package clause: %+v", doc)
	}
	// An entry carries positions and names, never a value or a comment.
	doc = cueDeltaOf(t, r, "a: \"old-value\" // note-one\n", "// note-two\na: \"new-value\" // note-three\n")
	if raw, err := json.Marshal(doc); err != nil || len(doc.Entries) != 1 || strings.Contains(string(raw), "-value") || strings.Contains(string(raw), "note-") {
		t.Errorf("values or comments in the document: %s %v", raw, err)
	}
}
