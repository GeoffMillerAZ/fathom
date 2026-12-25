package view

import (
	"github.com/geoffmilleraz/fathom/internal/langlink"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// cueOccurrences is the linked CUE family's reader, or nil.
func cueOccurrences() func(string, []byte, string) (langlink.Occurrences, string) {
	family, _ := langlink.Lookup(langlink.CUE)
	return family.Occurrences
}

// readCUEOccurrences reads one whole CUE file or gives the reason it is a skip.
func readCUEOccurrences(path string, source []byte, name string) (*OccurrenceResult, string) {
	read, reason := cueOccurrences()(path, source, name)
	if reason != "" {
		return nil, reason
	}
	out := &OccurrenceResult{Ranges: []lang.SourceRange{}}
	index := lang.NewSourceIndex(source)
	for _, span := range read.Names {
		r, _ := index.Range(span[0], span[1])
		out.Ranges = append(out.Ranges, r)
	}
	for _, span := range read.Computed {
		r, _ := index.Range(span[0], span[1])
		out.Unknown = append(out.Unknown, OccurrenceUnknown{Range: r, Reason: reasonComputedAccess})
	}
	for _, text := range read.Comments {
		out.CommentMatches += shellSpellingCount(text, name)
	}
	for _, text := range read.Strings {
		out.StringMatches += shellSpellingCount(text, name)
	}
	return out, ""
}
