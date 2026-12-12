package view

import (
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	langcue "github.com/geoffmilleraz/fathom/pkg/lang/cue"
)

// TestDeltaMatrixAdmitsOnlyComparedDialects ties the verb's real list to the
// real capability matrix (F222). A dialect whose delta cell reads proven or
// partial must be one the verb compares. The matrix is built with the CUE
// option linked, because the default Reader omits CUE and would hide it.
func TestDeltaMatrixAdmitsOnlyComparedDialects(t *testing.T) {
	reader, err := lang.New(langcue.Option())
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	read := 0
	for _, dialect := range reader.CapabilityMatrix().Dialects {
		for _, v := range dialect.Views {
			if v.Name != "delta" {
				continue
			}
			if v.State != "proven" && v.State != "partial" {
				continue
			}
			read++
			if !comparedDeltaDialect(dialect.ID) {
				t.Errorf("%s/delta reads %s, but the delta verb does not compare %s", dialect.ID, v.State, dialect.ID)
			}
		}
	}
	if read == 0 {
		t.Fatal("no dialect reads delta as proven or partial: the control saw nothing")
	}
}
