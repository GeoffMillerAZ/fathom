package cue_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/cue"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// structFields are the fields of body when it is one struct literal, and false otherwise.
func structFields(body string) ([]string, bool) {
	if !strings.HasPrefix(body, "{") {
		return nil, false
	}
	var fields []string
	depth, from, quoted := 0, 1, false
	for i, c := range body {
		switch {
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '{' || c == '[' || c == '(':
			depth++
		case c == '}' || c == ']' || c == ')':
			if depth--; depth == 0 {
				return append(fields, strings.TrimSpace(body[from:i])), i == len(body)-1
			}
		case c == ',' && depth == 1:
			fields = append(fields, strings.TrimSpace(body[from:i]))
			from = i + 1
		}
	}
	return nil, false
}

// splitSchema writes one side of a pair over n files of one package. A struct definition that names no sibling
// field is written one field per declaration. Every other definition stays whole, each in another file.
func splitSchema(name, src string, n int) fstest.MapFS {
	imports := ""
	files := make([]string, n)
	at := 0
	put := func(s string) {
		files[at%n] += s + "\n"
		at++
	}
	for _, line := range strings.Split(src, "\n") {
		if strings.HasPrefix(line, "import ") {
			imports = line + "\n"
			continue
		}
		label, body, _ := strings.Cut(line, ": ")
		fields, isStruct := structFields(body)
		if !isStruct || slices.Contains(fields, "...") || name == "int to reference" || name == "comprehension narrowed" {
			put(line)
			continue
		}
		for _, f := range fields {
			put(label + ": {" + f + "}")
		}
		for i := len(fields); i < n; i++ {
			put(label + ": {}")
		}
	}
	out := fstest.MapFS{}
	for i, body := range files {
		head := "package p\n"
		if strings.Contains(body, "strings.") {
			head += imports
		}
		out["s/f"+strconv.Itoa(i)+".cue"] = &fstest.MapFile{Data: []byte(head + body)}
	}
	return out
}

func TestDiffSchemaCUEPackages(t *testing.T) {
	ctx := context.Background()
	pairs := append(append([]schemaPair{}, narrowing...), other...)
	for _, n := range []int{2, 3} {
		for _, p := range pairs {
			one := definitionX(cue.DiffSchema(ctx, []byte(p.before), []byte(p.after)))
			d := cue.DiffSchemaPackages(ctx, splitSchema(p.name, p.before, n), splitSchema(p.name, p.after, n), "s", "s", deps.CUEImports)
			many := definitionX(d)
			// An open struct and a struct with one declaration stay in one file, so every pair is comparable.
			if d.State != cue.SchemaCompared || many.Class != one.Class || many.Reason != one.Reason || many.Kind != one.Kind {
				t.Errorf("%s over %d files: %+v, one file %+v", p.name, n, d, one)
			}
			if many.OldFile == "" || many.NewFile == "" {
				t.Errorf("%s: no file: %+v", p.name, many)
			}
		}
	}
}

func moduleFS(files map[string]string) fstest.MapFS {
	out := fstest.MapFS{"cue.mod/module.cue": {Data: []byte("module: \"example.com/m\"\nlanguage: version: \"v0.9.0\"\n")}}
	for name, src := range files {
		out[name] = &fstest.MapFile{Data: []byte(src)}
	}
	return out
}

const usesLib = "package s\nimport \"example.com/m/lib\"\n#X: {a: lib.#Y}\n"

func TestDiffSchemaCUEPackagesImported(t *testing.T) {
	vet, err := exec.LookPath("cue")
	if err != nil {
		t.Fatal("the cue command confirms each counterexample:", err)
	}
	ctx := context.Background()
	for _, p := range []schemaPair{
		{"narrow type", `#Y: number`, `#Y: int`},
		{"add required", `#Y: {b: int}`, `#Y: {b: int, c: int}`},
		{"narrow bound", `#Y: int & <=10`, `#Y: int & <=5`},
		{"drop enum member", `#Y: "secret1" | "secret2"`, `#Y: "secret1"`},
		{"through a reference", "#Y: #Z\n#Z: {b?: int}", "#Y: #Z\n#Z: {b!: int}"},
		{"regex narrowed", `#Y: =~"^[a-z]+$"`, `#Y: =~"^[a-c]+$"`},
	} {
		sides := []fstest.MapFS{}
		for _, lib := range []string{p.before, p.after} {
			sides = append(sides, moduleFS(map[string]string{"s/s.cue": usesLib, "lib/lib.cue": "package lib\n" + lib}))
		}
		d := cue.DiffSchemaPackages(ctx, sides[0], sides[1], "s", "s", deps.CUEImports)
		c := definitionX(d)
		if c.Class != "breaking" || c.Field == "" {
			t.Errorf("%s: %+v", p.name, d)
			continue
		}
		for i, side := range sides {
			dir := t.TempDir()
			side["data.json"] = &fstest.MapFile{Data: c.Witness}
			if err := os.CopyFS(dir, side); err != nil {
				t.Fatal(err)
			}
			delete(side, "data.json")
			cmd := exec.Command(vet, "vet", "-c", "-d", "#X", "./s", filepath.Join(dir, "data.json"))
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if (err == nil) != (i == 0) {
				t.Errorf("%s: cue vet side %d disagrees on %s: %v %s", p.name, i, c.Witness, err, out)
			}
		}
		written, err := json.Marshal(d)
		if err != nil || strings.Contains(string(written), "secret") {
			t.Errorf("%s: output carries a value: %s %v", p.name, written, err)
		}
		if again, _ := json.Marshal(cue.DiffSchemaPackages(ctx, sides[0], sides[1], "s", "s", deps.CUEImports)); string(again) != string(written) {
			t.Errorf("%s: rerun differs: %s", p.name, again)
		}
	}
}

func TestDiffSchemaCUEPackagesGaps(t *testing.T) {
	ctx := context.Background()
	const plain = "package s\n#P: int\n#Gone: int\n"
	for _, c := range []struct {
		name          string
		before, after map[string]string
		want          string // Type=class of each change, or the unread reasons when nothing is compared
	}{
		{"removed", map[string]string{"s/a.cue": plain}, map[string]string{"s/a.cue": "package s\n#P: int\n"},
			"#Gone=breaking #P=safe"},
		{"parse error", map[string]string{"s/a.cue": plain}, map[string]string{"s/a.cue": "package s\n#P: int\n", "s/b.cue": "package s\n#Gone: {"},
			"#Gone=unknown #P=unknown"},
		{"tagged file", map[string]string{"s/a.cue": plain}, map[string]string{"s/a.cue": "package s\n#P: int\n", "s/b.cue": "@if(x)\npackage s\n#Gone: int\n"},
			"#Gone=unknown #P=safe"},
		{"outside import", map[string]string{"s/a.cue": "package s\nimport \"other.example/q\"\n#Q: q.#Y\n#P: int\n"},
			map[string]string{"s/a.cue": "package s\nimport \"other.example/q\"\n#Q: q.#Y\n#P: int\n"},
			"#P=safe #Q=unknown"},
		{"broken import", map[string]string{"s/a.cue": "package s\nimport \"example.com/m/lib\"\n#Q: lib.#Y\n#P: int\n", "lib/a.cue": "package lib\n#Y: int\n"},
			map[string]string{"s/a.cue": "package s\nimport \"example.com/m/lib\"\n#Q: lib.#Y\n#P: int\n", "lib/a.cue": "package lib\n#Y: int\n", "lib/b.cue": "package lib\n#Z: {"},
			"#P=safe #Q=unknown"},
		{"two packages", map[string]string{"s/a.cue": "package s\n#P: int\n", "s/b.cue": "package t\n#Q: int\n"},
			map[string]string{"s/a.cue": "package s\n#P: int\n"}, "#P=unknown #Q=unknown"},
		{"parent folder", map[string]string{"a.cue": "package s\n#N: number\n", "s/a.cue": "package s\n#P: {v: #N}\n"},
			map[string]string{"a.cue": "package s\n#N: int\n", "s/a.cue": "package s\n#P: {v: #N}\n"}, "#N=breaking #P=breaking"},
		{"no folder", map[string]string{"s/a.cue": plain}, map[string]string{}, "#Gone=unknown #P=unknown"},
	} {
		d := cue.DiffSchemaPackages(ctx, moduleFS(c.before), moduleFS(c.after), "s", "s", deps.CUEImports)
		var got []string
		for _, change := range d.Changes {
			if change.Type != "" {
				got = append(got, change.Type+"="+change.Class)
			}
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s: %q: %+v", c.name, got, d)
		}
	}
	var none fs.FS = fstest.MapFS{}
	if d := cue.DiffSchemaPackages(ctx, none, none, "s", "s", deps.CUEImports); d.State != cue.SchemaUnknown || d.Changes != nil || len(d.Unread) != 2 {
		t.Errorf("empty: %+v", d)
	}
}
