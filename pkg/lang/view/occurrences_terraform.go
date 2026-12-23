package view

import (
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The reasons a reference may read a name its text does not write.
const (
	reasonWholeValue     = "whole-value"     // it reads the object holding the name
	reasonComputedAccess = "computed-access" // a computed key may be a part of the name
)

// readTerraformOccurrences reads one whole Terraform file or gives the reason it is a skip.
func readTerraformOccurrences(src []byte, name string) (*OccurrenceResult, string) {
	read := extractor.ScanTerraformReads(src, strings.Split(name, "."))
	if read.Unbounded != "" {
		return nil, read.Unbounded
	}
	out := &OccurrenceResult{Ranges: []lang.SourceRange{}}
	count := spellingCount
	if strings.Contains(name, ".") {
		count = referenceCount
	}
	index := lang.NewSourceIndex(src)
	for _, span := range read.Names {
		at, _ := index.Range(span[0], span[1])
		out.Ranges = append(out.Ranges, at)
	}
	for _, span := range read.Whole {
		at, _ := index.Range(span[0], span[1])
		out.Unknown = append(out.Unknown, OccurrenceUnknown{Range: at, Reason: reasonWholeValue})
	}
	for _, span := range read.Computed {
		at, _ := index.Range(span[0], span[1])
		out.Unknown = append(out.Unknown, OccurrenceUnknown{Range: at, Reason: reasonComputedAccess})
	}
	slices.SortStableFunc(out.Unknown, func(a, b OccurrenceUnknown) int { return a.Range.StartByte - b.Range.StartByte })
	for _, span := range read.Comments {
		out.CommentMatches += count(string(src[span[0]:span[1]]), name)
	}
	for _, span := range read.Strings {
		out.StringMatches += count(string(src[span[0]:span[1]]), name)
	}
	return out, ""
}

// referenceCount counts name in text where it is not part of a longer word. A following dot selects from the name
// and still counts. A leading dot names a member of something else.
func referenceCount(text, name string) int {
	word := func(b byte) bool {
		return b == '_' || b == '-' || b >= 0x80 || (b|0x20 >= 'a' && b|0x20 <= 'z') || (b >= '0' && b <= '9')
	}
	count := 0
	for from := 0; name != ""; {
		i := strings.Index(text[from:], name)
		if i < 0 {
			return count
		}
		start, end := from+i, from+i+len(name)
		if (start == 0 || !word(text[start-1]) && text[start-1] != '.') && (end == len(text) || !word(text[end])) {
			count++
		}
		from = start + 1
	}
	return count
}
