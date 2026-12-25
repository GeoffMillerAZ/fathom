package view

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

// hclWalkReaders is the lines the HCL variable walk finds reading var.name.
func hclWalkReaders(t *testing.T, name string, src []byte, key string) []ReviewSettingReader {
	t.Helper()
	file, diags := hclsyntax.ParseConfig(src, name, hcl.InitialPos)
	if diags.HasErrors() {
		t.Fatalf("%s: %v\n%s", name, diags, src)
	}
	var out []ReviewSettingReader
	var walk func(*hclsyntax.Body)
	walk = func(body *hclsyntax.Body) {
		for _, attr := range body.Attributes {
			for _, traversal := range attr.Expr.Variables() {
				if len(traversal) < 2 || traversal.RootName() != "var" {
					continue
				}
				if step, ok := traversal[1].(hcl.TraverseAttr); ok && step.Name == key {
					out = append(out, ReviewSettingReader{name, traversal.SourceRange().Start.Line})
				}
			}
		}
		for _, block := range body.Blocks {
			walk(block.Body)
		}
	}
	walk(file.Body.(*hclsyntax.Body))
	return out
}

func TestReviewSettingReadersMatchHCLWalk(t *testing.T) {
	const variables = 6
	// Each form takes one variable number. Some read it and some only spell it.
	forms := []string{
		"a = var.v%d",
		"a = var.v%d ? 1 : 0",
		"a = \"x-${var.v%d}\"",
		"a = [for x in var.v%d : x]",
		"a = { for k, x in var.v%d : k => x }",
		"a = var.v%d[*].id",
		"a = var.v%d[0]",
		"a = merge(var.v%d, {})",
		"a = var.v%d.name",
		"dynamic \"b\" {\n    for_each = var.v%d\n    content {\n      c = b.value\n    }\n  }",
		"a = <<-EOT\n    ${var.v%d}\n  EOT",
		"a = local.v%d",
		"a = \"var.v%d\"",
		"# var.v%d",
	}
	total := 0
	for seed := range uint64(200) {
		r := rand.New(rand.NewPCG(seed, 216))
		tree := map[string]string{}
		var old, next strings.Builder
		var declared strings.Builder
		for v := range variables {
			fmt.Fprintf(&declared, "variable \"v%d\" {}\n", v)
			fmt.Fprintf(&old, "v%d = 1\n", v)
			fmt.Fprintf(&next, "v%d = 2\n", v)
		}
		tree["m/variables.tf"] = declared.String()
		for f := range 1 + r.IntN(3) {
			var b strings.Builder
			for block := range 1 + r.IntN(5) {
				fmt.Fprintf(&b, "resource \"x\" \"r%d_%d\" {\n  %s\n}\n", f, block,
					fmt.Sprintf(forms[r.IntN(len(forms))], r.IntN(variables)))
			}
			tree[fmt.Sprintf("m/f%d.tf", f)] = b.String()
		}
		in := ReviewSettings{Changed: []ReviewSettingFile{{Path: "m/a.tfvars", Old: []byte(old.String()), New: []byte(next.String())}}}
		for name, src := range tree {
			in.Tree = append(in.Tree, FileResult{Path: name, Src: []byte(src)})
		}
		rows := reviewSettingReads(in)
		if len(rows) != variables {
			t.Fatalf("seed %d: %d rows", seed, len(rows))
		}
		for _, row := range rows {
			want := []ReviewSettingReader{}
			for name, src := range tree {
				want = append(want, hclWalkReaders(t, name, []byte(src), row.Key)...)
			}
			want = settingRow("", "", "", want).Readers
			total += len(want)
			if row.Unknown != "" || !slices.Equal(row.Readers, want) {
				t.Errorf("seed %d %s: readers %v unknown %q, walk %v", seed, row.Key, row.Readers, row.Unknown, want)
			}
		}
	}
	t.Logf("seeded modules 200, readers %d", total)
}
