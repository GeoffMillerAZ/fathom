package lang_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// managedSymbols is what the reader has to return for each Java and C# fixture, as kind and name in source order.
var managedSymbols = map[string][]string{
	"csharp/collection_expression.cs":         {"CSharpClass A", "CSharpMethod A.F"},
	"csharp/field_keyword.cs":                 {"CSharpClass A", "CSharpProperty A.X"},
	"csharp/file_scoped_namespace.cs":         {"CSharpNamespace N", "CSharpClass A", "CSharpMethod A.F"},
	"csharp/global_using.cs":                  {"CSharpClass A", "CSharpMethod A.F"},
	"csharp/list_pattern.cs":                  {"CSharpClass A", "CSharpMethod A.F"},
	"csharp/params_collection.cs":             {"CSharpClass A", "CSharpMethod A.F"},
	"csharp/primary_constructor.cs":           {"CSharpClass Point", "CSharpMethod Point.Sum"},
	"csharp/raw_string_literal.cs":            {"CSharpClass A", "CSharpField A.S"},
	"csharp/record_declaration.cs":            {"CSharpClass Point", "CSharpProperty Point.X"},
	"csharp/switch_expression.cs":             {"CSharpClass A", "CSharpMethod A.F"},
	"csharp/top_level_statements.cs":          {"CSharpClass Helper", "CSharpMethod Helper.Twice"},
	"csharp/using_declaration.cs":             {"CSharpClass A", "CSharpMethod A.F"},
	"java/compact_source_file.java":           {"JavaMethod main"},
	"java/instanceof_pattern.java":            {"JavaClass A", "JavaMethod A.f"},
	"java/local_variable_type_inference.java": {"JavaClass A", "JavaMethod A.f"},
	"java/record_declaration.java":            {"JavaRecord Point"},
	"java/record_pattern.java":                {"JavaRecord P", "JavaClass A", "JavaMethod A.f"},
	"java/sealed_interface.java":              {"JavaInterface Shape", "JavaClass Square"},
	"java/switch_expression.java":             {"JavaClass A", "JavaMethod A.f"},
	"java/switch_pattern.java":                {"JavaClass A", "JavaMethod A.f"},
	"java/text_block.java":                    {"JavaClass A", "JavaField s"},
	"java/unnamed_variable.java":              {"JavaClass A", "JavaMethod A.f"},
}

// TestManagedCohortsReadWhole replays the compilers' recorded answers, with no toolchain, and reads each Java and C#
// fixture. A range reads proven exactly when every one of its constructs passes.
func TestManagedCohortsReadWhole(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "cohorts", "managed-verdicts.json"))
	if err != nil {
		t.Fatal(err)
	}
	var recorded struct {
		Fixtures []struct {
			Dialect        string `json:"dialect"`
			Construct      string `json:"construct"`
			SHA256         string `json:"sha256"`
			Release        string `json:"release"`
			Accepts        bool   `json:"accepts"`
			EarlierAccepts bool   `json:"earlier_accepts"`
		} `json:"fixtures"`
	}
	if err := json.Unmarshal(b, &recorded); err != nil {
		t.Fatal(err)
	}
	tables, err := lang.LoadCohorts()
	if err != nil {
		t.Fatal(err)
	}
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()

	seen := 0
	for id, ext := range map[string]string{"csharp": ".cs", "java": ".java"} {
		for _, c := range tables[id] {
			whole := true
			for _, name := range c.Constructs {
				key := id + "/" + name + ext
				src, err := os.ReadFile(filepath.Join("testdata", "cohorts", id, name+ext))
				if err != nil {
					t.Fatal(err)
				}
				sum := sha256.Sum256(src)
				accepted := false
				for _, v := range recorded.Fixtures {
					if v.Dialect != id || v.Construct != name {
						continue
					}
					seen++
					if v.SHA256 != hex.EncodeToString(sum[:]) || v.Release != c.From {
						t.Errorf("%s: the recorded answer is for other bytes or another release", key)
						continue
					}
					accepted = v.Accepts
					// The language refuses every one of these one release earlier.
					if v.EarlierAccepts {
						t.Errorf("%s: accepted one release earlier", key)
					}
				}
				res, err := reader.Extract(context.Background(), lang.File{Path: name + ext, Src: src})
				if err != nil {
					t.Fatal(err)
				}
				var got []string
				for _, s := range res.Symbols {
					got = append(got, s.Kind+" "+s.Name)
				}
				clean := res.SyntaxErrors != nil && res.SyntaxErrorCount == 0
				if !accepted || !clean || !slices.Equal(got, managedSymbols[key]) {
					whole = false
					t.Errorf("%s: accepted %t, clean %t, symbols %v", key, accepted, clean, got)
				}
			}
			if whole != (c.State == lang.CohortProven) {
				t.Errorf("%s: state %q, every construct passes: %t", c.ID, c.State, whole)
			}
			if c.Reading != "" {
				if _, err := os.Stat(filepath.Join("..", "..", filepath.FromSlash(c.Reading))); err != nil {
					t.Errorf("%s: %v", c.ID, err)
				}
			}
		}
		if got := lang.CohortState(tables[id]); got != lang.CohortProven {
			t.Errorf("%s: state %q", id, got)
		}
	}
	if seen != len(recorded.Fixtures) || seen != len(managedSymbols) {
		t.Errorf("%d answers used, %d recorded, %d symbol lists", seen, len(recorded.Fixtures), len(managedSymbols))
	}
}
