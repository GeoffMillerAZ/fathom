package view

import (
	"context"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// ReadCSharpTests is ReadTestConservation for the xUnit, NUnit and MSTest
// tests of .cs files. A test is a method with a test attribute, named by its
// classes and method.
func ReadCSharpTests(ctx context.Context, sources []TestSource) TestConservation {
	return readMethodTests(ctx, sources, ".cs", extractor.ScanCSharpTests)
}
