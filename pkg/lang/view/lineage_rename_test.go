package view_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"math/rand/v2"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func renameTree(t *testing.T, reader *lang.Reader, files map[string]string) []view.FileResult {
	t.Helper()
	out := lineageTree(t, reader, files)
	for i := range out {
		out[i].Src = []byte(files[out[i].Path])
	}
	return out
}

// renameVerdict lists "old>new" for each rename and "old:reason" for each unknown.
func renameVerdict(trace view.SymbolTrace) string {
	var got []string
	for _, m := range trace.Renamed {
		got = append(got, m.From.Identity.Name+">"+m.To.Identity.Name)
	}
	for _, u := range trace.Unknown {
		got = append(got, u.From.Identity.Name+":"+u.Reason)
	}
	return strings.Join(got, ",")
}

const goLong = "(x int) int {\n\ty := x*3 + %d\n\tif y > 10 {\n\t\ty = y - x\n\t}\n\treturn y + x\n}\n"

const pyLong = "(x):\n    y = x * 3 + %d\n    if y > 10:\n        y = y - x\n    return y + x\n"

func TestTraceRenamedSymbolsReasons(t *testing.T) {
	reader := lineageReader(t)
	for _, l := range []struct{ file, head, kw, long, short, self, comment string }{
		{"a.go", "package a\n", "\nfunc ", goLong, "() int { return 1 }\n",
			"(x int) int {\n\ty := x*3 + 1\n\tif y > 10 {\n\t\ty = y - %s(x)\n\t}\n\treturn y + x\n}\n", "// old\n"},
		{"a.py", "", "\ndef ", pyLong, "():\n    return 1\n",
			"(x):\n    y = x * 3 + 1\n    if y > 10:\n        y = y - %s(x)\n    return y + x\n", "    # old g\n    'old g'\n"},
	} {
		long := fmt.Sprintf(l.long, 1)
		file := func(decls ...string) map[string]string {
			src := l.head
			for _, d := range decls {
				name, rest, _ := strings.Cut(d, "|")
				src += l.kw + name + rest
			}
			return map[string]string{l.file: src}
		}
		for _, tc := range []struct {
			name     string
			old, new map[string]string
			want     string
		}{
			{"renamed", file("old|" + long), file("g|" + long), "old>g"},
			{"one token", file("old|" + long), file("g|" + fmt.Sprintf(l.long, 2)), "old:no-equal-tokens"},
			{"small", file("old|" + l.short), file("g|" + l.short), "old:body-too-small"},
			{"copy stays", file("old|"+long, "h|"+long), file("g|"+long, "h|"+long), "old:tie"},
			{"two new", file("old|" + long), file("g|"+long, "h|"+long), "old:tie"},
			{"two old", file("old|"+long, "h|"+long), file("g|" + long), "h:tie,old:tie"},
			{"calls its old name", file("old|" + fmt.Sprintf(l.self, "old")), file("g|" + fmt.Sprintf(l.self, "old")), "old:names-itself"},
			{"calls its new name", file("old|" + fmt.Sprintf(l.self, "g")), file("g|" + fmt.Sprintf(l.self, "g")), "old:names-itself"},
		} {
			got := renameVerdict(view.TraceRenamedSymbols(renameTree(t, reader, tc.old), renameTree(t, reader, tc.new)))
			if got != tc.want {
				t.Errorf("%s %s: got %q, want %q", l.file, tc.name, got, tc.want)
			}
		}
		// Without the source or the token counts the pair stays unknown.
		old, renamed := renameTree(t, reader, file("old|"+long)), renameTree(t, reader, file("g|"+long))
		old[0].Src = nil
		if got := renameVerdict(view.TraceRenamedSymbols(old, renamed)); got != "old:no-source" {
			t.Errorf("%s no source: %q", l.file, got)
		}
		old = renameTree(t, reader, file("old|"+long))
		old[0].Result.Joins = nil
		if got := renameVerdict(view.TraceRenamedSymbols(old, renamed)); got != "old:no-token-count" {
			t.Errorf("%s no joins: %q", l.file, got)
		}
		// A name in a comment or a string is not a use.
		noted := l.comment + long[strings.Index(long, "\n")+1:]
		noted = long[:strings.Index(long, "\n")+1] + noted
		got := renameVerdict(view.TraceRenamedSymbols(
			renameTree(t, reader, file("old|"+noted)), renameTree(t, reader, file("g|"+noted))))
		if got != "old>g" {
			t.Errorf("%s comment: %q", l.file, got)
		}
		// Moves are decided first: the new name came from another file.
		other := strings.Replace(l.file, "a.", "b.", 1)
		before, after := file("old|"+long), file("g|"+long)
		before[other] = file("g|" + long)[l.file]
		after[other] = l.head
		trace := view.TraceRenamedSymbols(renameTree(t, reader, before), renameTree(t, reader, after))
		if len(trace.Renamed) != 0 || len(trace.Moved) != 1 {
			t.Errorf("%s moved first: %+v", l.file, trace)
		}
	}
}

type renameCase struct {
	Old   string `json:"old"`
	New   string `json:"new"`
	decoy bool
}

// seedRenames makes 200 renames and 100 decoys of one language from a fixed seed.
func seedRenames(python bool) []renameCase {
	rng := rand.New(rand.NewPCG(45204, 1))
	var out []renameCase
	for i := range 300 {
		name, to := fmt.Sprintf("f%d", i), fmt.Sprintf("g%d", rng.IntN(1000))
		value, op := rng.IntN(1000), []string{"+", "-", "*"}[rng.IntN(3)]
		head, decl := "package a\n", "\nfunc %s(x int) int {\n\ty := x*3 %s %d\n\tif y > 10 {\n\t\ty = y - x\n\t}\n\treturn y + x\n}\n"
		method := "\ntype T struct{}\n\nfunc (t T) %s(x int) int {\n\ty := x*3 %s %d\n\tif y > 10 {\n\t\ty = y - x\n\t}\n\treturn y + x\n}\n"
		short := "\nfunc %s() int { return %d }\n"
		if python {
			head, decl = "", "\ndef %s(x):\n    y = x * 3 %s %d\n    if y > 10:\n        y = y - x\n    return y + x\n"
			method = "\nclass T:\n    def %s(self):\n        y = self.x * 3 %s %d\n        if y > 10:\n            y = y - 1\n        return y\n"
			short = "\ndef %s():\n    return %d\n"
		}
		if i%2 == 1 {
			decl = method
		}
		stay := fmt.Sprintf(short, "stay", value)
		c := renameCase{Old: head + stay + fmt.Sprintf(decl, name, op, value), New: head + stay + fmt.Sprintf(decl, to, op, value)}
		if i >= 200 {
			c.decoy = true
			switch i % 4 {
			case 0: // one changed token
				c.New = head + stay + fmt.Sprintf(decl, to, op, value+1)
			case 1: // a copy that stays
				copied := strings.Replace(fmt.Sprintf(decl, "kept", op, value), "\ntype T struct{}\n", "", 1)
				if python {
					copied = strings.Replace(copied, "class T:", "class U:", 1)
				}
				c.Old, c.New = c.Old+copied, c.New+copied
				if python && i%2 == 1 { // another class is another owner
					c.New = head + stay + strings.Replace(fmt.Sprintf(decl, to, op, value), "class T:", "class V:", 1)
				}
			case 2: // a second equal body
				second := strings.Replace(fmt.Sprintf(decl, "h"+to, op, value), "\ntype T struct{}\n", "", 1)
				if python {
					second = strings.Replace(second, "class T:", "class U:", 1)
				}
				c.New += second
				if python && i%2 == 1 {
					c.New = head + stay + fmt.Sprintf(decl, to, op, value) +
						strings.Replace(fmt.Sprintf(decl, "h"+to, op, value), "\nclass T:\n", "", 1)
				}
			case 3: // a short body
				c.Old, c.New = head+fmt.Sprintf(short, name, value), head+fmt.Sprintf(short, to, value)
			}
		}
		out = append(out, c)
	}
	return out
}

// goRecount recounts the renames of one file with go/ast and go/scanner.
func goRecount(t *testing.T, old, new string) [][2]string {
	t.Helper()
	type decl struct {
		name, short, key string
		count            int
		idents           []string
	}
	tokens := func(src string) (string, []string, int) {
		var lex scanner.Scanner
		lex.Init(token.NewFileSet().AddFile("", -1, len(src)), []byte(src), nil, 0)
		var all, idents []string
		for {
			_, tok, lit := lex.Scan()
			if tok == token.EOF {
				return strings.Join(all, " "), idents, len(all)
			}
			if tok == token.SEMICOLON {
				continue
			}
			if tok == token.IDENT {
				idents = append(idents, lit)
			}
			all = append(all, tok.String()+lit)
		}
	}
	read := func(src string) []decl {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "a.go", src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		at := func(p token.Pos) int { return fset.Position(p).Offset }
		var out []decl
		for _, top := range file.Decls {
			fn, ok := top.(*ast.FuncDecl)
			if !ok {
				continue
			}
			name := fn.Name.Name
			if fn.Recv != nil {
				name = fmt.Sprint(fn.Recv.List[0].Type) + "." + name
			}
			signature, _, _ := tokens(src[at(fn.Pos()):at(fn.Name.Pos())] + "_" + src[at(fn.Name.End()):at(fn.Type.End())])
			body, idents, n := tokens(src[at(fn.Body.Pos()):at(fn.Body.End())])
			out = append(out, decl{name, fn.Name.Name, signature + "|" + body, n, idents})
		}
		return out
	}
	before, after := read(old), read(new)
	holders := func(side []decl, key string) []decl {
		return slices.DeleteFunc(slices.Clone(side), func(d decl) bool { return d.key != key })
	}
	named := func(side []decl, name string) bool {
		return slices.ContainsFunc(side, func(d decl) bool { return d.name == name })
	}
	var out [][2]string
	for _, d := range before {
		to := holders(after, d.key)
		if named(after, d.name) || d.count < 20 || len(holders(before, d.key)) != 1 || len(to) != 1 || named(before, to[0].name) ||
			slices.Contains(d.idents, d.short) || slices.Contains(d.idents, to[0].short) {
			continue
		}
		out = append(out, [2]string{d.name, to[0].name})
	}
	return out
}

func TestRenamesAgreeWithNativeTokenRecount(t *testing.T) {
	reader := lineageReader(t)
	for _, language := range []string{"go", "python"} {
		cases := seedRenames(language == "python")
		native := make([][][2]string, len(cases))
		if language == "go" {
			for i, c := range cases {
				native[i] = goRecount(t, c.Old, c.New)
			}
		} else {
			input, err := json.Marshal(cases)
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), "python3", "-I", "testdata/rename/recount.py")
			cmd.Stdin = bytes.NewReader(input)
			data, err := cmd.Output()
			if err != nil {
				t.Fatalf("CPython recount: %v", err)
			}
			if err := json.Unmarshal(data, &native); err != nil {
				t.Fatal(err)
			}
		}
		path := map[string]string{"go": "a.go", "python": "a.py"}[language]
		renames, decoys := 0, 0
		for i, c := range cases {
			trace := view.TraceRenamedSymbols(
				renameTree(t, reader, map[string]string{path: c.Old}), renameTree(t, reader, map[string]string{path: c.New}))
			var got [][2]string
			for _, m := range trace.Renamed {
				got = append(got, [2]string{m.From.Identity.Name, m.To.Identity.Name})
			}
			if !slices.Equal(got, native[i]) || (c.decoy && len(got) != 0) || (!c.decoy && len(got) != 1) {
				t.Fatalf("%s case %d: fathom %v, native %v, decoy %v, %s", language, i, got, native[i], c.decoy, renameVerdict(trace))
			}
			if c.decoy {
				decoys++
			} else {
				renames++
			}
		}
		if renames < 200 || decoys < 100 {
			t.Fatalf("%s: %d renames, %d decoys", language, renames, decoys)
		}
	}
}

func TestTraceRenamedSymbolsNestedAndFormatted(t *testing.T) {
	reader := lineageReader(t)
	nest := func(outer, name string) string {
		body := fmt.Sprintf(pyLong, len(name)) // "other" differs from "old" and "g"
		if name == "g" {
			body = fmt.Sprintf(pyLong, len("old"))
		}
		return "\ndef " + outer + "():\n    def " + name + strings.ReplaceAll(body, "\n    ", "\n        ") + "    return 0\n"
	}
	// self holds one use of name, or none, inside an f-string.
	self := func(decl, use string) string {
		return "def " + decl + "(x, d):\n    y = x * 3 + 1\n    if y > 10:\n        y = y - x\n    z = " + use + "\n    return y + x\n"
	}
	for _, tc := range []struct{ name, old, new, want string }{
		{"same outer", nest("a", "old") + nest("b", "other"), nest("a", "g") + nest("b", "other"), "old>g"},
		{"other outer", nest("a", "old") + "\ndef b():\n    return 0\n", "\ndef a():\n    return 0\n" + nest("b", "g"), "old:no-equal-tokens"},
		{"reused quote", self("old", `f"{d["k"]} {old(x, d)}"`), self("g", `f"{d["k"]} {old(x, d)}"`), "old:names-itself"},
		{"nested spec", self("old", `f"{x:#{old(x, d)}}"`), self("g", `f"{x:#{old(x, d)}}"`), "old:names-itself"},
		{"after a spec", self("old", `f"{x:#x} {old(x, d)}"`), self("g", `f"{x:#x} {old(x, d)}"`), "old:names-itself"},
		{"literal text", self("old", `f"old {{old}} {x}"`), self("g", `f"old {{old}} {x}"`), "old>g"},
	} {
		got := renameVerdict(view.TraceRenamedSymbols(
			renameTree(t, reader, map[string]string{"a.py": tc.old}), renameTree(t, reader, map[string]string{"a.py": tc.new})))
		if got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
