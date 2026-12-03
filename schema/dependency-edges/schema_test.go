package dependencyedges

import (
	"os"
	"slices"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

func TestDependencyEdgeSchema(t *testing.T) {
	ctx := cuecontext.New()
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	schema := read("schema.cue")
	valid := read("testdata/valid.cue")
	if err := ctx.CompileString(schema + "\n" + strings.TrimPrefix(valid, "package dependencyedges\n")).Validate(cue.Concrete(true)); err != nil {
		t.Fatal(err)
	}
	definitions := ctx.CompileString(schema)
	invalid := read("testdata/invalid.cue")
	for _, line := range strings.Split(invalid, "\n") {
		for _, example := range []struct{ prefix, definition string }{
			{"// case: ", "#Batch"},
			{"// export: ", "#DeclaredExport"},
		} {
			bad, ok := strings.CutPrefix(line, example.prefix)
			if !ok {
				continue
			}
			value := ctx.CompileString(bad)
			if err := value.Err(); err != nil {
				t.Fatalf("invalid fixture syntax: %v", err)
			}
			def := definitions.LookupPath(cue.ParsePath(example.definition))
			if def.Unify(value).Validate(cue.Concrete(true)) == nil {
				t.Errorf("schema accepted %s", bad)
			}
		}
	}
}

func TestGoRuntimeTargetSchemaMatchesPinnedInventory(t *testing.T) {
	assertRuntimeSchemaMatchesPin(t, "#GoRuntime", "../../pkg/lang/deps/internal/goruntime/packages.txt", "go:")
}

// assertRuntimeSchemaMatchesPin checks that a runtime definition is a closed
// disjunction of exactly the pinned names, each with the dialect's prefix.
func assertRuntimeSchemaMatchesPin(t *testing.T, path, pinFile, prefix string) {
	t.Helper()
	data, err := os.ReadFile("schema.cue")
	if err != nil {
		t.Fatal(err)
	}
	pin, err := os.ReadFile(pinFile)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.TrimSuffix(string(pin), "\n"), "\n")
	for i, name := range want {
		want[i] = prefix + name
	}
	ctx := cuecontext.New()
	definition := ctx.CompileBytes(data).LookupPath(cue.ParsePath(path))
	if err := definition.Err(); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	op, choices := definition.Expr()
	if op != cue.OrOp {
		t.Fatalf("%s is not a closed disjunction: %v", path, op)
	}
	got := make([]string, 0, len(choices))
	for _, choice := range choices {
		literal, err := choice.String()
		if err != nil {
			t.Fatalf("%s has a nonliteral choice: %v", path, err)
		}
		got = append(got, literal)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("%s differs from the pin: got %v, want %v", path, got, want)
	}
}

func TestRustRuntimeTargetSchemaMatchesPinnedInventory(t *testing.T) {
	assertRuntimeSchemaMatchesPin(t, "#RustRuntime", "../../pkg/lang/deps/internal/rustruntime/crates.txt", "rust:")
}
