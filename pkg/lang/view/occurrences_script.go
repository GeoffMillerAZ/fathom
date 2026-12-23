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
	return lexicalOccurrences(file.Src, name, read.Names, read.Comments, read.Strings), ""
}

// lexicalOccurrences counts one spelling in the byte spans of a whole read.
func lexicalOccurrences(src []byte, name string, names, comments, strings [][2]int) *OccurrenceResult {
	out := &OccurrenceResult{Ranges: []lang.SourceRange{}}
	index := lang.NewSourceIndex(src)
	for _, span := range names {
		if string(src[span[0]:span[1]]) == name {
			at, _ := index.Range(span[0], span[1])
			out.Ranges = append(out.Ranges, at)
		}
	}
	for _, span := range comments {
		out.CommentMatches += spellingCount(string(src[span[0]:span[1]]), name)
	}
	for _, span := range strings {
		out.StringMatches += spellingCount(string(src[span[0]:span[1]]), name)
	}
	return out
}
