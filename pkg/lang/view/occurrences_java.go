package view

import (
	"context"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// readJavaOccurrences reads one whole Java file or gives the reason it is a
// skip.
func readJavaOccurrences(ctx context.Context, src []byte, name string) (*OccurrenceResult, string) {
	read, reason := extractor.ScanJavaLexical(ctx, src)
	if reason != "" {
		return nil, reason
	}
	return lexicalOccurrences(src, name, asWritten, read.Names, read.Comments, read.Strings), ""
}
