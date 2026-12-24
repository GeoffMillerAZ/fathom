package cue_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	cuego "cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"github.com/geoffmilleraz/fathom/pkg/lang/cue"
)

var widening = []schemaPair{
	{"add optional", `#X: {a: int}`, `#X: {a: int, b?: int}`},
	{"widen type", `#X: {a: int}`, `#X: {a: number}`},
	{"widen bound", `#X: {a: int & <=5}`, `#X: {a: int & <=10}`},
	{"widen enum", `#X: {a: "p" | "q"}`, `#X: {a: "p" | "q" | "r"}`},
	{"closed to open", `#X: {a: int}`, `#X: {a: int, ...}`},
	{"default changed", `#X: {a: *1 | int}`, `#X: {a: *2 | int}`},
	{"required to optional", `#X: {a!: int}`, `#X: {a?: int}`},
	{"regular to optional", `#X: {a: int}`, `#X: {a?: int}`},
	{"added defaulted", `#X: {a: int}`, `#X: {a: int, b: *1 | int}`},
	{"fixed list to open", `#X: {a: [int, int]}`, `#X: {a: [...int]}`},
	{"widen element", `#X: {a: [...{b: int}]}`, `#X: {a: [...{b: number, c?: int}]}`},
	{"widen reference", "#E: \"p\"\n#X: {a!: #E}", "#E: \"p\" | \"q\"\n#X: {a!: #E}"},
	{"close to literal", `#X: close({a: int})`, `#X: {a: int, ...}`},
	{"to top", `#X: {a: {b: int}}`, `#X: {a: _}`},
}

// node is a schema that the mutations edit. expr is a scalar or a reference.
type node struct {
	expr   string
	fields []*member
	open   bool
	closed bool // written as close()
	elems  []*node
	rest   *node
	isList bool
}

type member struct {
	name, marker string
	value        *node
}

func scalar(expr string) *node { return &node{expr: expr} }

func (n *node) render() string {
	switch {
	case n.expr != "":
		return n.expr
	case n.isList:
		var parts []string
		for _, e := range n.elems {
			parts = append(parts, e.render())
		}
		if n.rest != nil {
			parts = append(parts, "..."+n.rest.render())
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	var parts []string
	for _, f := range n.fields {
		parts = append(parts, f.name+f.marker+": "+f.value.render())
	}
	if n.open {
		parts = append(parts, "...")
	}
	out := "{" + strings.Join(parts, ", ") + "}"
	if n.closed {
		return "close(" + out + ")"
	}
	return out
}

type schema struct{ e, s, x *node }

func (s schema) render() string {
	return "#E: " + s.e.render() + "\n#S: " + s.s.render() + "\n#X: " + s.x.render() + "\n"
}

func baseSchema() schema {
	st := func(open bool, fields ...*member) *node { return &node{fields: fields, open: open} }
	f := func(name, marker string, v *node) *member { return &member{name, marker, v} }
	return schema{
		e: scalar(`"p" | "q"`),
		s: st(false, f("x", "", scalar("int & >=0")), f("y", "?", scalar("string"))),
		x: st(false,
			f("a", "", scalar("int & >=0 & <=10")),
			f("b", "?", scalar(`string & =~"^a"`)),
			f("c", "", scalar("*1 | int")),
			f("d", "", scalar("#E")),
			f("e", "", &node{isList: true, rest: scalar("#S")}),
			f("f", "?", &node{isList: true, elems: []*node{scalar("int"), scalar("string")}}),
			f("g", "?", st(false, f("h", "?", scalar("bool")), f("i", "!", scalar("number | null")))),
			f("k", "?", st(true, f("n", "", scalar("string"))))),
	}
}

var scalars = []string{"int", "number", "float", "string", "bool", "null", "_", "int & >=0", "int & >=0 & <=10",
	"int & >=1 & <=5", "int & <=20", ">=0", ">0", "<5", "!=3", `string & =~"^a"`, `=~"^ab"`, `!~"^a"`, `!="p"`,
	`"p"`, `"p" | "q"`, `"p" | "q" | "r"`, "1", "-1", "1.5", "true", "*1 | int", "*2 | int", "*-1 | int",
	"int | *20", `*"p" | string`, `!=3 | "q"`, `!="a" | 1`, "!=true", "!=null", `!='a'`,
	"number | null", "int | string", "uint8", "int8", "float64", "*null | int", "#E"}

func pick[T any](r *rand.Rand, list []T) T { return list[r.IntN(len(list))] }

// mutate changes one thing somewhere under n.
func mutate(r *rand.Rand, n *node) {
	switch {
	case n.expr == "#S":
		n.expr = pick(r, []string{"_", "{...}", "{x: number, y?: string}", "#S | null"})
	case n.expr != "":
		switch r.IntN(8) {
		case 0:
			n.expr = "(" + n.expr + ") | " + pick(r, scalars)
		case 1:
			n.expr = "(" + n.expr + ") & " + pick(r, scalars)
		default:
			n.expr = pick(r, scalars)
		}
	case n.isList:
		switch r.IntN(6) {
		case 0:
			if n.rest == nil {
				n.rest = scalar(pick(r, scalars))
			} else {
				n.rest = nil
			}
		case 1:
			n.elems = append(n.elems, scalar(pick(r, scalars)))
		case 2:
			if len(n.elems) > 0 {
				n.elems = n.elems[:len(n.elems)-1]
			}
		default:
			if n.rest != nil {
				mutate(r, n.rest)
			} else if len(n.elems) > 0 {
				mutate(r, pick(r, n.elems))
			}
		}
	default:
		switch r.IntN(11) {
		case 10:
			n.closed = !n.closed
		case 0:
			n.open = !n.open
		case 1:
			name := pick(r, []string{"z", "w"})
			if !slices.ContainsFunc(n.fields, func(f *member) bool { return f.name == name }) {
				n.fields = append(n.fields, &member{name, pick(r, []string{"", "?", "!"}), scalar(pick(r, scalars))})
			}
		case 2:
			if len(n.fields) > 0 {
				i := r.IntN(len(n.fields))
				n.fields = slices.Delete(n.fields, i, i+1)
			}
		case 3, 4:
			if len(n.fields) > 0 {
				pick(r, n.fields).marker = pick(r, []string{"", "?", "!"})
			}
		default:
			if len(n.fields) > 0 {
				mutate(r, pick(r, n.fields).value)
			}
		}
	}
}

var atoms = []string{`-200`, `-1`, `0`, `1`, `2`, `3`, `4`, `5`, `6`, `10`, `11`, `20`, `21`, `127`, `128`, `255`, `256`,
	`1.0`, `1.5`, `-0.5`, `""`, `"a"`, `"ab"`, `"b"`, `"p"`, `"q"`, `"r"`, `true`, `false`, `null`, `{}`, `[]`}

// anyValue is JSON data built without looking at a schema.
func anyValue(r *rand.Rand, depth int) string {
	switch k := r.IntN(8); {
	case depth < 3 && k == 0:
		var parts []string
		for _, name := range []string{"a", "b", "c", "h", "i", "n", "x", "y", "z", "w", "xq", "ab"} {
			if r.IntN(5) == 0 {
				parts = append(parts, `"`+name+`": `+anyValue(r, depth+1))
			}
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case depth < 3 && k == 1:
		var parts []string
		for range r.IntN(4) {
			parts = append(parts, anyValue(r, depth+1))
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	return pick(r, atoms)
}

// likely is JSON data shaped like n, with values its scalars accept.
func likely(r *rand.Rand, s schema, n *node, pools map[string][]string) string {
	switch {
	case n.expr == "#S":
		return likely(r, s, s.s, pools)
	case n.expr != "":
		pool, ok := pools[n.expr]
		if !ok {
			cc := cuecontext.New()
			v := cc.CompileString("#E: " + s.e.render() + "\n#S: " + s.s.render() + "\nv: " + n.expr).LookupPath(cuego.ParsePath("v"))
			for _, a := range atoms {
				if v.Unify(cc.CompileString(a)).Validate(cuego.Concrete(true)) == nil {
					pool = append(pool, a)
				}
			}
			pools[n.expr] = pool
		}
		if len(pool) == 0 || r.IntN(20) == 0 {
			return anyValue(r, 1)
		}
		return pick(r, pool)
	case n.isList:
		var parts []string
		for _, e := range n.elems {
			parts = append(parts, likely(r, s, e, pools))
		}
		if n.rest != nil {
			for range r.IntN(3) {
				parts = append(parts, likely(r, s, n.rest, pools))
			}
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	var parts []string
	for _, f := range n.fields {
		if f.marker == "?" && r.IntN(2) == 0 || r.IntN(10) == 0 {
			continue
		}
		parts = append(parts, `"`+f.name+`": `+likely(r, s, f.value, pools))
	}
	if n.open && r.IntN(2) == 0 {
		name := pick(r, []string{"z", "w", "xq"})
		if !slices.ContainsFunc(n.fields, func(f *member) bool { return f.name == name }) {
			parts = append(parts, `"`+name+`": `+anyValue(r, 1))
		}
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// checkSafe runs up to 200 values that #X of before accepts through #X of after, and a sample through cue vet.
func checkSafe(t *testing.T, vet, name, before, after string, gen func() string) {
	t.Helper()
	cc := cuecontext.New()
	path := cuego.ParsePath("#X")
	was, is := cc.CompileString(before).LookupPath(path), cc.CompileString(after).LookupPath(path)
	accepts := func(v cuego.Value, data string) bool {
		return v.Unify(cc.CompileString(data)).Validate(cuego.Concrete(true)) == nil
	}
	seen := map[string]bool{}
	var accepted []string
	for i := 0; i < 3000 && len(accepted) < 200; i++ {
		data := gen()
		if seen[data] {
			continue
		}
		seen[data] = true
		if !accepts(was, data) {
			continue
		}
		accepted = append(accepted, data)
		if !accepts(is, data) {
			t.Errorf("%s reads safe and rejects %s\n%s%s", name, data, before, after)
			return
		}
	}
	// cue vet needs a JSON object or list per file, and both sides must take the same files.
	sample := accepted[:min(len(accepted), 6)]
	if len(sample) == 0 {
		return
	}
	dir := t.TempDir()
	var files []string
	for i, data := range sample {
		file := fmt.Sprintf("d%d.json", i)
		files = append(files, file)
		if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for side, src := range map[string]string{"old.cue": before, "new.cue": after} {
		if err := os.WriteFile(filepath.Join(dir, side), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(vet, append([]string{"vet", "-c", "-d", "#X", side}, files...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%s: cue vet %s rejects a sample: %s\n%s%s", name, side, out, before, after)
		}
	}
}

func definitionX(d cue.SchemaDiff) (c cue.SchemaChange) {
	for _, change := range d.Changes {
		if change.Type == "#X" && change.Kind != "default-changed" {
			c = change
		}
	}
	return c
}

func TestDiffSchemaCUESafe(t *testing.T) {
	vet, err := exec.LookPath("cue")
	if err != nil {
		t.Fatal("the cue command confirms each safe answer:", err)
	}
	ctx := context.Background()
	r := rand.New(rand.NewPCG(2, 104))
	random := func() string { return anyValue(r, 0) }

	for _, p := range narrowing {
		if c := definitionX(cue.DiffSchema(ctx, []byte(p.before), []byte(p.after))); c.Class == "safe" {
			t.Errorf("%s reads safe", p.name)
		}
	}
	widened := 0
	for i, p := range append(slices.Clone(other), widening...) {
		if c := definitionX(cue.DiffSchema(ctx, []byte(p.before), []byte(p.after))); c.Class != "safe" {
			continue
		}
		if i >= len(other) {
			widened++
		}
		if !strings.Contains(p.before, "import") {
			checkSafe(t, vet, p.name, p.before, p.after, random)
		}
	}
	if len(widening) < 10 || widened != len(widening) {
		t.Errorf("%d of %d widening pairs read safe", widened, len(widening))
	}

	// Every pair of scalars with a != on one side, against every atom.
	for _, a := range scalars {
		for _, b := range scalars {
			if a == b || a == "#E" || b == "#E" || !strings.Contains(a+b, "!=") {
				continue
			}
			before, after := "#X: {v!: "+a+"}", "#X: {v!: "+b+"}"
			if definitionX(cue.DiffSchema(ctx, []byte(before), []byte(after))).Class != "safe" {
				continue
			}
			cc := cuecontext.New()
			was, is := cc.CompileString(before).LookupPath(cuego.ParsePath("#X")), cc.CompileString(after).LookupPath(cuego.ParsePath("#X"))
			for _, atom := range atoms {
				d := cc.CompileString("{v: " + atom + "}")
				if was.Unify(d).Validate(cuego.Concrete(true)) == nil && is.Unify(d).Validate(cuego.Concrete(true)) != nil {
					t.Errorf("%s to %s reads safe and rejects %s", a, b, atom)
				}
			}
		}
	}

	base := baseSchema()
	pools := map[string][]string{}
	safe := 0
	for i := range 500 {
		changed := baseSchema()
		for range 1 + r.IntN(4)/3 {
			switch r.IntN(10) {
			case 0:
				mutate(r, changed.e)
			case 1:
				mutate(r, changed.s)
			default:
				mutate(r, changed.x)
			}
		}
		before, after := base, changed
		if r.IntN(2) == 0 { // the reverse direction turns each widening into a narrowing
			before, after = changed, base
		}
		old, new := before.render(), after.render()
		if old == new || definitionX(cue.DiffSchema(ctx, []byte(old), []byte(new))).Class != "safe" {
			continue
		}
		safe++
		p := map[string][]string{}
		if before.e.render() == base.e.render() && before.s.render() == base.s.render() {
			p = pools
		}
		checkSafe(t, vet, fmt.Sprintf("mutation %d", i), old, new, func() string {
			if r.IntN(8) == 0 {
				return anyValue(r, 0)
			}
			return likely(r, before, before.x, p)
		})
		if t.Failed() {
			return
		}
	}
	t.Logf("%d widening pairs and %d of 500 mutations read safe", widened, safe)
	if safe < 50 {
		t.Errorf("only %d mutations read safe, too few to test the proof", safe)
	}

	// A default-changed entry names the field, and nothing outside the list is called safe.
	d := cue.DiffSchema(ctx, []byte(`#X: {a: {b: *1 | int}}`), []byte(`#X: {a: {b: *2 | int}}`))
	written, _ := json.Marshal(d)
	if want := `{"kind":"default-changed","class":"safe","type":"#X","field":"a.b","old_line":1,"new_line":1}`; !strings.Contains(string(written), want) || definitionX(d).Class != "safe" {
		t.Errorf("default: %s", written)
	}
	for _, p := range []struct{ name, before, after string }{
		{"cycle", `#X: {a?: #X}`, `#X: {a?: #X, b?: int}`},
		{"embedding", "#S: {a: int}\n#X: {#S}", "#S: {a: int}\n#X: {#S, b?: int}"},
		{"expression", `#X: {a!: 1 + 1}`, `#X: {a!: int}`},
		{"sibling", `#X: {a: int, b: a}`, `#X: {a: number, b: a}`},
		{"hidden", `#X: {_a: 1, b: int}`, `#X: {_a: 1, b: number}`},
		{"shadowed type", `#X: {int: string, a: int}`, `#X: {int: string, a: int, b?: bool}`},
	} {
		if c := definitionX(cue.DiffSchema(ctx, []byte(p.before), []byte(p.after))); c.Class != "unknown" || c.Reason != "unproven-construct" {
			t.Errorf("%s: %+v", p.name, c)
		}
	}
}
