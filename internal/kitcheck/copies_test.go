// Package kitcheck checks the plan pilot's copies without either source repository.
package kitcheck

import (
	"testing"

	"github.com/geoffmilleraz/fathom/internal/slipstock/verify"
)

func TestKitCopies(t *testing.T) {
	report, err := verify.Check("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range report.Problems {
		t.Error(problem)
	}
}
