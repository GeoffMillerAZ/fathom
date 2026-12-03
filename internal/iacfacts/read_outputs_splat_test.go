package iacfacts

import (
	"slices"
	"testing"
	"testing/fstest"
)

// B30: a splat reads the attribute after it, so the output's Reads name it.
func TestReadTerraformOutputsSplatAttribute(t *testing.T) {
	repo := fstest.MapFS{"main.tf": file(`
output "full" { value = aws_db_instance.main[*].password }
output "legacy" { value = aws_db_instance.main.*.password }
output "hidden" { value = nonsensitive(aws_db_instance.main[*].password) }
`)}
	set, err := ReadTerraformOutputs(repo, ".")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]IaCOutput{}
	for _, o := range set.Outputs {
		got[o.Name] = o
	}
	for _, name := range []string{"full", "legacy"} {
		if o := got[name]; o.Marked || o.Unread != "" || !slices.Contains(o.Reads, "aws_db_instance.main.password") {
			t.Errorf("%s %+v", name, o)
		}
	}
	if o := got["hidden"]; len(o.Reads) != 0 {
		t.Errorf("hidden %+v", o)
	}
}
