package view

import (
	"context"
	"regexp"
	"strconv"
	"strings"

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
	return lexicalOccurrences(file.Src, name, unescapedName, read.Names, read.Comments, read.Strings), ""
}

var identifierEscape = regexp.MustCompile(`\\u(\{[0-9A-Fa-f]+\}|[0-9A-Fa-f]{4})`)

// unescapedName is the name a JavaScript or TypeScript identifier spells, with
// its unicode escapes read.
func unescapedName(written string) string {
	if !strings.Contains(written, `\`) {
		return written
	}
	return identifierEscape.ReplaceAllStringFunc(written, func(escape string) string {
		code, err := strconv.ParseUint(strings.Trim(escape[2:], "{}"), 16, 32)
		if err != nil {
			return escape
		}
		return string(rune(code))
	})
}

// asWritten is the spelling of a language that reads no escape in a name.
func asWritten(written string) string { return written }

// lexicalOccurrences counts one spelling in the byte spans of a whole read.
func lexicalOccurrences(src []byte, name string, spelled func(string) string, names, comments, literals [][2]int) *OccurrenceResult {
	out := &OccurrenceResult{Ranges: []lang.SourceRange{}}
	index := lang.NewSourceIndex(src)
	for _, span := range names {
		if spelled(string(src[span[0]:span[1]])) == name {
			at, _ := index.Range(span[0], span[1])
			out.Ranges = append(out.Ranges, at)
		}
	}
	for _, span := range comments {
		out.CommentMatches += spellingCount(string(src[span[0]:span[1]]), name)
	}
	for _, span := range literals {
		out.StringMatches += spellingCount(string(src[span[0]:span[1]]), name)
	}
	return out
}
