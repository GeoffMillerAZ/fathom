package view

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/parser"

	_ "github.com/geoffmilleraz/fathom/pkg/lang/cue"
)

const cueSeed = `package list

import (
	pkg "example.com/m/pkg"
	"strings"
)

// #Name is named in a comment.
#Name: {a?: string, b!: int}
x: pkg.#Name & #Name
y: [X=string]: {name: X}
let Alias = x
z: Alias.a
w: "Name #Name"
v: "pre \(x.a) #Name"
"quoted": x["a"]
a: strings.ToUpper(w)
for k, a in x {(k): a}
`

func cueRead(t *testing.T, src, name string) OccurrenceTreeResult {
	t.Helper()
	return ReadOccurrences(t.Context(), fstest.MapFS{"a.cue": {Data: []byte(src)}}, name, TreeOptions{})
}

// The ranges equal the names CUE's parser yields, without package and import names.
func TestOccurrencesCUE(t *testing.T) {
	f, err := parser.ParseFile("a.cue", cueSeed)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]map[int]bool{}
	skip := map[*ast.Ident]bool{}
	ast.Walk(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Package:
			skip[n.Name] = true
		case *ast.ImportSpec:
			skip[n.Name] = true
		case *ast.Ident:
			if !skip[n] {
				if want[n.Name] == nil {
					want[n.Name] = map[int]bool{}
				}
				want[n.Name][n.Pos().Offset()] = true
			}
		}
		return true
	}, nil)
	for _, name := range []string{"#Name", "a", "b", "x", "Alias", "X", "k", "pkg", "strings", "list", "name"} {
		got := cueRead(t, cueSeed, name)
		if len(got.Files) != 1 || got.Files[0].Dialect != "cue" {
			t.Fatalf("%s: %+v", name, got)
		}
		seen := map[int]bool{}
		for _, r := range got.Files[0].Ranges {
			if cueSeed[r.StartByte:r.EndByte] != name || !want[name][r.StartByte] || seen[r.StartByte] {
				t.Errorf("%s: extra range at %d", name, r.StartByte)
			}
			seen[r.StartByte] = true
		}
		if len(seen) != len(want[name]) {
			t.Errorf("%s: %d ranges, parser names %d", name, len(seen), len(want[name]))
		}
	}
}

func TestOccurrencesCUEMatchesAndUnknown(t *testing.T) {
	const src = "// a #a\nx: {}\ny: x[k]\nz: x[0]\n(k): 1\n\"p-\\(k)\": 2\nq: x[\"a\"]\n\"a\": \"a \\(k) a\"\n"
	for _, c := range []struct{ name, want string }{
		{"a", "?3:computed-access; ?5:computed-access; ?6:computed-access; c2 s4"},
		{"#a", "c1 s0"},
	} {
		file := cueRead(t, src, c.name).Files[0]
		var got []string
		for _, u := range file.Unknown {
			got = append(got, fmt.Sprintf("?%d:%s", u.Range.Line, u.Reason))
		}
		got = append(got, fmt.Sprintf("c%d s%d", file.CommentMatches, file.StringMatches))
		if s := strings.Join(got, "; "); s != c.want {
			t.Errorf("%s: %q, want %q", c.name, s, c.want)
		}
	}
}

func TestOccurrencesCUESkipsAFileItCannotRead(t *testing.T) {
	for _, src := range []string{"a: {\n", "a: " + strings.Repeat("[", 100000)} {
		got := cueRead(t, src, "a")
		if len(got.Files) != 0 || len(got.Skipped) != 1 || got.Skipped[0].Reason != "unreadable" {
			t.Errorf("files %d skipped %+v", len(got.Files), got.Skipped)
		}
	}
}
