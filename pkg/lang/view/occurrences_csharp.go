package view

import (
	"context"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// readCSharpOccurrences reads one whole C# file or gives the reason it is a
// skip. A verbatim name @x is the name x.
func readCSharpOccurrences(ctx context.Context, src []byte, name string) (*OccurrenceResult, string) {
	read, reason := extractor.ScanCSharpLexical(ctx, src)
	if reason != "" {
		return nil, reason
	}
	verbatim := func(s string) string { return strings.TrimPrefix(s, "@") }
	return lexicalOccurrences(src, name, verbatim, read.Names, read.Comments, read.Strings), ""
}
