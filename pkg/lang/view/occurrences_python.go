package view

import (
	"context"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// readPythonOccurrences reads one whole file or gives the reason it is a skip.
func readPythonOccurrences(ctx context.Context, source []byte, name string) (*OccurrenceResult, string) {
	read, reason := extractor.ScanPythonLexical(ctx, source)
	if reason != "" {
		return nil, reason
	}
	out := &OccurrenceResult{Ranges: []lang.SourceRange{}}
	index := lang.NewSourceIndex(source)
	for _, span := range read.Names {
		if string(source[span[0]:span[1]]) == name {
			at, _ := index.Range(span[0], span[1])
			out.Ranges = append(out.Ranges, at)
		}
	}
	for _, span := range read.Comments {
		out.CommentMatches += spellingCount(string(source[span[0]:span[1]]), name)
	}
	for _, span := range read.Strings {
		out.StringMatches += spellingCount(string(source[span[0]:span[1]]), name)
	}
	return out, ""
}
