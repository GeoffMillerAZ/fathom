package view

import (
	"context"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// readCFamilyOccurrences reads one whole C or C++ file or gives the reason it
// is a skip.
func readCFamilyOccurrences(ctx context.Context, src []byte, name string) (*OccurrenceResult, string) {
	read, reason := extractor.ScanCFamilyLexical(ctx, src)
	if reason != "" {
		return nil, reason
	}
	written := func(s string) string { return s }
	return lexicalOccurrences(src, name, written, read.Names, read.Comments, read.Strings), ""
}
