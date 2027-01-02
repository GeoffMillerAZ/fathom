package lang_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/iacfacts"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// LH-5. An accepted configuration alone does not demonstrate a declaration
// in the default reader. A partial HCL parse can return a name on bad input.
func TestTerraformCohorts(t *testing.T) {
	const reading = "docs/bench/readings/language-bringup/lh-5-terraform.md"
	data := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	hash := func(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
	load := func(name string, x any) {
		t.Helper()
		if err := json.Unmarshal(data(filepath.Join("testdata", "lh-5-terraform", name)), x); err != nil {
			t.Fatal(err)
		}
	}
	var spec struct{ Controls, Inputs, Releases map[string]string }
	type trial struct {
		Version, Case, Context, SHA256, Blocked, Diagnostic string
		Accepted                                            *bool
		Line                                                int
	}
	var result struct {
		Inputs      map[string]string
		Judge       string
		Trials      []trial
		Boundaries  []string
		Unavailable int
	}
	load("selection.json", &spec)
	load("answers.json", &result)
	for _, name := range []string{"selection.json", "declaration.json", "integrity.json"} {
		if hash(data(filepath.Join("testdata", "lh-5-terraform", name))) != result.Inputs[name] {
			t.Fatal("changed input", name)
		}
	}
	if hash(data("../../calibration/oracles/lang-library/lh-5-terraform/judge.py")) != result.Judge {
		t.Fatal("judge changed")
	}
	if len(result.Trials) != 58 || result.Unavailable != 6 || len(result.Boundaries) != 7 {
		t.Fatal("recheck native population")
	}
	byKey := map[[3]string]trial{}
	for _, r := range result.Trials {
		key := [3]string{r.Context, r.Version, r.Case}
		if _, ok := byKey[key]; ok {
			t.Fatal("repeated trial", key)
		}
		byKey[key] = r
	}
	check := func(group, release, name string, src []byte, want bool) {
		t.Helper()
		r, ok := byKey[[3]string{group, spec.Releases[release], name}]
		diagnostic, line := "", 0
		if !want {
			switch name {
			case "bad":
				diagnostic, line = "Invalid expression", 1
			case "precondition_block":
				diagnostic, line = "Unsupported block type", 3
			case "optional_attribute":
				diagnostic, line = "Invalid type specification", 3
			case "heldout":
				diagnostic, line = "Invalid type specification", 2
			case "provider_function":
				diagnostic, line = "Missing newline after argument", 2
				if release != "1.7" {
					diagnostic = "Unknown provider function"
				}
			default:
				t.Fatal("unexpected refusal", name)
			}
		}
		if !ok || r.Accepted == nil || *r.Accepted != want || r.Blocked != "" || r.SHA256 != hash(src) ||
			r.Diagnostic != diagnostic || r.Line != line {
			t.Fatalf("wrong native outcome for %s %s %s", group, release, name)
		}
	}
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	type symbol struct {
		kind, name string
		end        int
	}
	read := func(file string, src []byte, want symbol) {
		t.Helper()
		res, err := iacfacts.ReadTerraformFile(file, src)
		if err != nil || res.SyntaxErrors != 0 {
			t.Fatalf("HCL read %s: %v %+v", file, err, res)
		}
		got, err := reader.Extract(context.Background(), lang.File{Path: file, Src: src})
		if err != nil || got.Dialect != "terraform" || got.Incomplete || got.Skipped != "" || len(got.Symbols) != 1 {
			t.Fatalf("incomplete declaration %s: %v %v", file, got.Symbols, err)
		}
		s := got.Symbols[0]
		if s.Line != 1 || (symbol{s.Kind, s.Name, s.EndLine}) != want {
			t.Fatalf("%s: %+v", file, s)
		}
		if file == "precondition_block.tf" && !slices.ContainsFunc(got.References, func(v lang.Reference) bool { return v.Raw == "var.on" && v.Line == 4 }) {
			t.Error("missing precondition variable reference")
		}
	}
	bad := []byte(spec.Controls["bad"])
	if result, err := iacfacts.ReadTerraformFile("bad.tf", bad); err != nil || result.SyntaxErrors == 0 {
		t.Fatalf("malformed HCL reported clean %v", err)
	}
	held := []byte(spec.Controls["heldout"])
	read("heldout.tf", held, symbol{"TerraformVariable", "var.options", 3})
	for _, v := range []string{"1.2", "1.3", "1.4"} {
		check("all", v, "heldout", held, v != "1.2")
	}
	type example struct {
		previous, first, last, name string
		want                        symbol
	}
	proven := map[string]example{
		"terraform-1.2": {"1.1", "1.2", "1.2", "precondition_block", symbol{"TerraformResource", "null_resource.a", 8}},
		"terraform-1.3": {"1.2", "1.3", "1.4", "optional_attribute", symbol{"TerraformVariable", "var.a", 5}},
		"terraform-1.8": {"1.7", "1.8", "1.9", "provider_function", symbol{"TerraformOutput", "output.a", 3}},
	}
	tables, err := lang.LoadCohorts()
	if err != nil {
		t.Fatal(err)
	}
	if len(tables["terraform"]) != 8 {
		t.Fatal("recheck table")
	}
	for _, row := range tables["terraform"] {
		test, ok := proven[row.ID]
		if !ok {
			if row.State != lang.CohortUnmeasured || row.Reading != "" {
				t.Error("unproven promotion", row.ID)
			}
			continue
		}
		delete(proven, row.ID)
		if row.Oracle != "terraform validate" || row.From != test.first || row.To != test.last || !slices.Equal(row.Constructs, []string{test.name}) || !slices.Contains(result.Boundaries, row.ID) {
			t.Fatal("unexpected cohort", row.ID)
		}
		if row.State != lang.CohortProven || row.Reading != reading {
			t.Error("missing proof for", row.ID)
		}
		file := test.name + ".tf"
		src := data(filepath.Join("testdata", "cohorts", "terraform", file))
		if hash(src) != spec.Inputs[test.name] {
			t.Fatal("fixture changed", file)
		}
		read(file, src, test.want)
		group := "all"
		if test.name == "provider_function" {
			group = "declared"
			check("all", test.previous, test.name, src, false)
			for _, v := range []string{test.first, test.last} {
				check("all", v, test.name, src, false)
			}
		}
		for _, v := range []string{test.previous, test.first, test.last} {
			check(group, v, test.name, src, v != test.previous)
			for _, c := range []string{"good", "bad"} {
				check("all", v, c, []byte(spec.Controls[c]), c == "good")
			}
		}
	}
	if len(proven) > 0 {
		t.Fatal("missing rows", proven)
	}
}
