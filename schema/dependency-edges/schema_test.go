package dependencyedges

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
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
			{"// edge: ", "#Edge"},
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

func TestJSONScopedEvidenceWire(t *testing.T) {
	ctx := cuecontext.New()
	schema, err := os.ReadFile("schema.cue")
	if err != nil {
		t.Fatal(err)
	}
	batch := ctx.CompileBytes(schema).LookupPath(cue.ParsePath("#Batch"))
	validate := func(record []byte) error {
		value := ctx.CompileBytes([]byte(`{"schema_version":1,"files":[` + string(record) + `]}`))
		return batch.Unify(value).Validate(cue.Concrete(true))
	}

	const noScope = `{"path":"data.json","dialect":"json","measured":true,"trusted":false,"complete":false,"edges":[],"unknowns":[]}`
	t.Run("omitted scope", func(t *testing.T) {
		if validate([]byte(noScope)) == nil {
			t.Fatal("CUE inferred a completeness claim absent from the submitted JSON")
		}
	})
	t.Run("fabricated built-in import", func(t *testing.T) {
		record := `{"path":"data.json","dialect":"json","measured":true,"trusted":false,"complete":false,"complete_kinds":["embed","import"],"edges":[{"from":"data.json","kind":"import","raw":"target.js","to":"target.js","resolution":"file","version":"","line":1,"provenance":"builtin"}],"unknowns":[]}`
		if validate([]byte(record)) == nil {
			t.Fatal("CUE accepted a built-in JSON import alongside the empty-set claim")
		}
	})
	t.Run("malformed data", func(t *testing.T) {
		var reader deps.Reader
		record, err := reader.ReadFile(t.Context(), fstest.MapFS{}, deps.Input{Path: "data.json"}, []byte("{"))
		if err != nil {
			t.Fatal(err)
		}
		body, err := json.Marshal(record)
		if err != nil {
			t.Fatal(err)
		}
		if err := validate(body); err != nil {
			t.Fatalf("genuine incomplete JSON did not validate: %v", err)
		}
	})
	t.Run("unpinned declared import", func(t *testing.T) {
		edge := deps.Edge{From: "data.json", Kind: deps.KindImport, Raw: "example",
			To: "npm:example", Resolution: deps.ResolvedExternal, Line: 1}
		reader, err := deps.New(deps.WithDeclaredEdges(edge))
		if err != nil {
			t.Fatal(err)
		}
		record, err := reader.ReadFile(t.Context(), fstest.MapFS{}, deps.Input{Path: "data.json"}, []byte("{}"))
		edge.Provenance, edge.PackageWithheld = deps.ProvenanceDeclared, "unpinned"
		if err != nil || record.Complete || len(record.CompleteKinds) != 0 ||
			len(record.Edges) != 1 || record.Edges[0] != edge {
			t.Fatalf("SDK lost the unpinned declaration or claimed scope: %+v, %v", record, err)
		}
		body, err := json.Marshal(record)
		if err != nil {
			t.Fatal(err)
		}
		if err := validate(body); err != nil {
			t.Fatalf("unpinned declaration evidence did not validate: %v", err)
		}
		if len(record.Unknowns) != 2 || record.Unknowns[0].Code != deps.UnknownUnsupportedConstruct ||
			len(record.Unknowns[0].DecidableBy) != 1 || record.Unknowns[0].DecidableBy[0] != deps.DecideDeclaration ||
			record.Unknowns[1].Code != deps.UnknownExternalUnpinned {
			t.Fatalf("want both independent declaration and version disclosures: %+v", record)
		}
	})
	for _, kind := range []deps.Kind{deps.KindImport, deps.KindEmbed, deps.KindConfigRef} {
		t.Run("declared "+string(kind), func(t *testing.T) {
			edge := deps.Edge{From: "data.json", Kind: kind, Raw: "target.js", To: "target.js", Resolution: deps.ResolvedFile, Line: 1}
			reader, err := deps.New(deps.WithDeclaredEdges(edge))
			if err != nil {
				t.Fatal(err)
			}
			record, err := reader.ReadFile(t.Context(), fstest.MapFS{}, deps.Input{Path: "data.json"}, []byte("{}"))
			edge.Provenance = deps.ProvenanceDeclared
			if err != nil || record.Complete || len(record.Edges) != 1 || record.Edges[0] != edge {
				t.Fatalf("SDK declaration was not preserved: %+v, %v", record, err)
			}
			scoped := kind == deps.KindConfigRef
			if (len(record.CompleteKinds) != 0) != scoped {
				t.Fatalf("JSON claimed the wrong scoped completeness: %+v", record)
			}
			if !scoped && (len(record.Unknowns) != 1 || record.Unknowns[0].Code != deps.UnknownUnsupportedConstruct ||
				len(record.Unknowns[0].DecidableBy) != 1 || record.Unknowns[0].DecidableBy[0] != deps.DecideDeclaration) {
				t.Fatalf("missing declaration completeness disclosure: %+v", record)
			}

			body, err := json.Marshal(record)
			if err != nil {
				t.Fatal(err)
			}
			if err := validate(body); err != nil {
				t.Fatalf("SDK declaration evidence did not validate: %v", err)
			}
		})
	}
}
