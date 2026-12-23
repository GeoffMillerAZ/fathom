package view

import (
	"context"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// readScriptOccurrences reads one whole TypeScript or JavaScript file or gives
// the reason it is a skip.
func readScriptOccurrences(ctx context.Context, file lang.File, name string) (*OccurrenceResult, string) {
	read, reason := extractor.ScanScriptLexical(ctx, file.Path, file.Src)
	if reason != "" {
		return nil, reason
	}
	out := &OccurrenceResult{Ranges: []lang.SourceRange{}}
	index := lang.NewSourceIndex(file.Src)
	for _, span := range read.Names {
		if string(file.Src[span[0]:span[1]]) == name {
			at, _ := index.Range(span[0], span[1])
			out.Ranges = append(out.Ranges, at)
		}
	}
	for _, span := range read.Comments {
		out.CommentMatches += spellingCount(string(file.Src[span[0]:span[1]]), name)
	}
	for _, span := range read.Strings {
		out.StringMatches += spellingCount(string(file.Src[span[0]:span[1]]), name)
	}
	return out, ""
}
