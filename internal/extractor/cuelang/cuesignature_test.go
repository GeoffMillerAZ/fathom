package cuelang

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/parser"
	"cuelang.org/go/cue/token"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// cueSignatureFile writes a seeded file over every label form. Every value,
// attribute and comment holds the marker zzval, which no label holds.
func cueSignatureFile(r *rand.Rand) string {
	n := 0
	label := func() string {
		n++
		forms := []string{"f%d", "#D%d", "_h%d", "_#H%d", `"q%d"`, `"a-b%d"`, `"#q%d"`, `"_q%d"`,
			`X%[1]d=f%[1]d`, "[=~\"p%d\"]", "(k%d)", `"i\(k%d)"`, "if", "for", "in", "let", "true", "null", "package", "import"}
		f := forms[r.Intn(len(forms))]
		if strings.Contains(f, "%") {
			f = fmt.Sprintf(f, n)
		}
		if f[0] != '[' && f[0] != '(' {
			f += []string{"", "?", "!"}[r.Intn(3)]
		}
		return f
	}
	var b strings.Builder
	var field func(depth int)
	field = func(depth int) {
		b.WriteString(label() + ": ")
		switch v := r.Intn(8); {
		case v == 0 && depth < 3:
			b.WriteString("{\n")
			for i := 0; i <= r.Intn(3); i++ {
				field(depth + 1)
			}
			b.WriteString("}\n")
		case v == 1 && depth < 3:
			field(depth + 1) // a chain: a: b: c
		default:
			values := []string{`"zzval"`, `string | *"zzval"`, `=~"zzval"`, `zzval & >0`, `"zzval" @zzval(k=zzval)`, `[ "zzval" ]`, `_ // zzval`}
			b.WriteString(values[r.Intn(len(values))] + "\n")
		}
	}
	b.WriteString("package p\n\n// zzval\n")
	for range 40 {
		field(0)
	}
	return b.String()
}

// cueParserSignatures is each named field's signature as CUE's parser reads it,
// in source order.
func cueParserSignatures(t *testing.T, src string) []string {
	f, err := parser.ParseFile("s.cue", src, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, src)
	}
	var out []string
	ast.Walk(f, func(node ast.Node) bool {
		x, ok := node.(*ast.Field)
		if !ok {
			return true
		}
		name, _, err := ast.LabelName(x.Label)
		if err != nil || name == "" {
			return true
		}
		_, quoted := x.Label.(*ast.BasicLit)
		sig := ""
		if ast.IsValidIdent(name) && !(quoted && (name[0] == '#' || name[0] == '_')) {
			sig = name
			if x.Constraint == token.OPTION || x.Constraint == token.NOT {
				sig += x.Constraint.String()
			}
		}
		out = append(out, sig)
		return true
	}, nil)
	return out
}

func TestCUESignaturesAgreeWithParser(t *testing.T) {
	total, marked := 0, 0
	for seed := range int64(100) {
		src := cueSignatureFile(rand.New(rand.NewSource(seed)))
		nodes, err := NewCUEExtractor().Extract("svc", "s.cue", []byte(src))
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		var got []string
		for _, n := range nodes {
			if n.Kind == core.KindCUEField || n.Kind == core.KindCUEDefinition {
				got = append(got, n.Signature)
				if strings.Contains(n.Signature, "zzval") {
					t.Errorf("seed %d line %d: a signature holds a value", seed, n.Line)
				}
			}
		}
		want := cueParserSignatures(t, src)
		if len(got) != len(want) {
			t.Fatalf("seed %d: %d fields, the parser reads %d", seed, len(got), len(want))
		}
		for i := range want {
			total++
			if strings.ContainsAny(want[i], "?!") {
				marked++
			}
			if got[i] != want[i] {
				t.Errorf("seed %d field %d: signature %q, the parser reads %q", seed, i, got[i], want[i])
			}
		}
	}
	if total < 1000 || marked < 100 {
		t.Fatalf("too few cases: %d fields, %d marked", total, marked)
	}
	t.Logf("%d fields, %d marked", total, marked)
}

// A module.cue whose module value is no literal signs nothing: the cue-import
// strategy reads that signature as the module path.
func TestCUESignaturesLeaveModulePath(t *testing.T) {
	for src, want := range map[string]string{
		"module: \"example.com/m@v0\"\n": "example.com/m@v0",
		"module: string\n":               "",
	} {
		nodes, err := NewCUEExtractor().Extract("svc", "cue.mod/module.cue", []byte(src))
		if err != nil || len(nodes) != 1 || nodes[0].Signature != want {
			t.Errorf("%q: %+v, %v", src, nodes, err)
		}
	}
}
