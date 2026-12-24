package cue_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/cue"
)

type schemaPair struct{ name, before, after string }

var narrowing = []schemaPair{
	{"add required", `#X: {a: int}`, `#X: {a: int, b: int}`},
	{"add b!", `#X: {a: int}`, `#X: {a: int, b!: int}`},
	{"remove closed optional", `#X: {a: int, b?: int}`, `#X: {a: int}`},
	{"optional to regular", `#X: {a?: int}`, `#X: {a: int}`},
	{"optional to required", `#X: {a?: int}`, `#X: {a!: int}`},
	{"narrow type", `#X: {a: number}`, `#X: {a: int}`},
	{"narrow bound", `#X: {a: int & <=10}`, `#X: {a: int & <=5}`},
	{"drop enum member", `#X: {a: "secret1" | "secret2" | "secret3"}`, `#X: {a: "secret1" | "secret2"}`},
	{"open to closed", `#X: {a: int, ...}`, `#X: {a: int}`},
	{"narrow pattern", `#X: {[string]: int | string}`, `#X: {[string]: int}`},
	{"open list to fixed", `#X: {a: [...int]}`, `#X: {a: [int]}`},
	{"element gains field", `#X: {a: [...{b: int}]}`, `#X: {a: [...{b: int, c: int}]}`},
	{"nested required", `#X: {a: {b: {c?: int}}}`, `#X: {a: {b: {c!: int}}}`},
	{"regex narrowed", `#X: {a: =~"^[a-z]+$"}`, `#X: {a: =~"^[a-c]+$"}`},
	{"struct disjunct dropped", `#X: {a: int} | {b: string}`, `#X: {a: int}`},
	{"int to reference", `#X: {a: string, b: int}`, `#X: {a: string, b: a}`},
	{"builtin tightened", "import \"strings\"\n#X: {a: strings.MinRunes(1)}", "import \"strings\"\n#X: {a: strings.MinRunes(3)}"},
	{"comprehension narrowed", `#X: {a: bool, n: int, if a {n: <100}}`, `#X: {a: bool, n: int, if a {n: <10}}`},
	{"close keeps open", `#X: {a: close({b: int, ...})}`, `#X: {a: {b: int}}`},
	{"close of open definition body", `#X: close({a: int, ...})`, `#X: {a: int}`},
}
var other = []schemaPair{
	{"same", `#X: {a: int}`, `#X: {a: int}`},
	{"add optional", `#X: {a: int}`, `#X: {a: int, b?: int}`},
	{"widen type", `#X: {a: int}`, `#X: {a: number}`},
	{"widen bound", `#X: {a: int & <=5}`, `#X: {a: int & <=10}`},
	{"widen enum", `#X: {a: "p" | "q"}`, `#X: {a: "p" | "q" | "r"}`},
	{"closed to open", `#X: {a: int}`, `#X: {a: int, ...}`},
	{"default changed", `#X: {a: *1 | int}`, `#X: {a: *2 | int}`},
	{"open drops optional", `#X: {a: int, b?: _, ...}`, `#X: {a: int, ...}`},
	{"identical builtin", "import \"strings\"\n#X: {a: strings.MinRunes(2)}", "import \"strings\"\n#X: {a: strings.MinRunes(2)}"},
	{"widened pattern", `#X: {[=~"^ab"]: int}`, `#X: {[=~"^a"]: int, ...}`},
	{"added pattern", `#X: {a: int}`, `#X: {a: int, [=~"^x"]: int}`},
	{"added disjunct", `#X: {a: int}`, `#X: {a: int} | {b: string}`},
	{"added definition", `#X: {a: int}`, "#X: {a: int}\n#Y: {b: int}"},
	{"reordered", `#X: {a: int, b: string}`, `#X: {b: string, a: int}`},
}

func TestDiffSchemaCUEBreaking(t *testing.T) {
	vet, err := exec.LookPath("cue")
	if err != nil {
		t.Fatal("the cue command confirms each counterexample:", err)
	}
	ctx := context.Background()
	broke := 0
	for _, p := range narrowing {
		d := cue.DiffSchema(ctx, []byte(p.before), []byte(p.after))
		if d.State != cue.SchemaCompared || len(d.Changes) == 0 || d.Changes[0].Class != "breaking" {
			t.Logf("%s: %+v", p.name, d)
			continue
		}
		broke++
		c := d.Changes[0]
		if c.Field == "" && p.name != "struct disjunct dropped" {
			t.Errorf("%s: no field path", p.name)
		}
		dir := t.TempDir()
		for name, src := range map[string]string{"old.cue": p.before, "new.cue": p.after, "data.json": string(c.Witness)} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for _, side := range []string{"old.cue", "new.cue"} {
			cmd := exec.Command(vet, "vet", "-c", "-d", "#X", side, "data.json")
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if (err == nil) != (side == "old.cue") {
				t.Errorf("%s: cue vet %s disagrees on %s: %v %s", p.name, side, c.Witness, err, out)
			}
		}
		written, err := json.Marshal(d)
		if err != nil || strings.Contains(string(written), "secret") || strings.Contains(string(written), "Witness") {
			t.Errorf("%s: output carries a value: %s %v", p.name, written, err)
		}
		if again, _ := json.Marshal(cue.DiffSchema(ctx, []byte(p.before), []byte(p.after))); string(again) != string(written) {
			t.Errorf("%s: rerun differs: %s", p.name, again)
		}
	}
	if len(narrowing) != 20 || broke < 16 {
		t.Errorf("%d of %d narrowing pairs read breaking", broke, len(narrowing))
	}
	if len(other) != 14 {
		t.Errorf("%d other pairs", len(other))
	}
	for _, p := range other {
		d := cue.DiffSchema(ctx, []byte(p.before), []byte(p.after))
		if d.State != cue.SchemaCompared {
			t.Errorf("%s: %+v", p.name, d)
		}
		for _, c := range d.Changes {
			if c.Class == "breaking" {
				t.Errorf("%s reads breaking: %s", p.name, c.Witness)
			}
		}
	}

	// A gap is unknown with its reason, never safe.
	for _, p := range []struct{ name, before, after, want string }{
		{"syntax", `#X: {`, `#X: int`, "syntax_error"},
		{"import", "import \"example.com/p\"\n#X: p.#Y", `#X: int`, "load_failed"},
		{"size", `#X: int`, "#X: int\n//" + strings.Repeat("a", 3<<20), "read_limit"},
		{"other file", `#X: #Elsewhere`, `#X: #Elsewhere`, "incomplete_value"},
		{"unproven", `#X: {a: int}`, `#X: {a: int, [=~"^x"]: int}`, "unproven-construct"},
		{"outside", "#X: int\ny: 1", "#X: int\ny: 2", "outside_definition"},
		{"into embedding", `#X: int`, `{#X: int}`, "outside_definition"},
		{"into comprehension", `#X: int`, "if true {\n#X: int\n}", "outside_definition"},
		{"out of comprehension", "if true {\n#X: int\n}", `#X: int`, "outside_definition"},
	} {
		d := cue.DiffSchema(ctx, []byte(p.before), []byte(p.after))
		for _, c := range d.Changes {
			if c.Class == "breaking" || p.name != "outside" && p.want == "outside_definition" && c.Class != "unknown" {
				t.Errorf("%s: %+v", p.name, d)
			}
		}
		var got []string
		for _, u := range d.Unread {
			got = append(got, u.Reason)
		}
		for _, c := range d.Changes {
			got = append(got, c.Reason)
		}
		if !strings.Contains(strings.Join(got, " "), p.want) {
			t.Errorf("%s: %+v", p.name, d)
		}
	}
	d := cue.DiffSchema(ctx, []byte("#X: int\n#Gone: int"), []byte("#X: int"))
	if len(d.Changes) != 2 || d.Changes[0].Kind != "DEFINITION_REMOVED" || d.Changes[1].Kind != "DEFINITION_UNCHANGED" {
		t.Errorf("removed: %+v", d)
	}
}
