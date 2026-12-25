package view

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// readBashOccurrences reads one whole bash file or gives the reason it is a skip.
func readBashOccurrences(ctx context.Context, source []byte, name string) (*OccurrenceResult, string) {
	read, reason := extractor.ScanShellLexical(ctx, source)
	if reason != "" {
		return nil, reason
	}
	out := lexicalOccurrences(source, name, asWritten, read.Names, nil, nil)
	for _, span := range read.Comments {
		out.CommentMatches += shellSpellingCount(string(source[span[0]:span[1]]), name)
	}
	for _, span := range read.Strings {
		out.StringMatches += shellSpellingCount(string(source[span[0]:span[1]]), name)
	}
	return out, ""
}

// shellSpellingCount is spellingCount for a name that may hold characters such
// as - or :, which then count as part of a word.
func shellSpellingCount(text, name string) int {
	part := func(r rune) bool {
		return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(name, r)
	}
	count := 0
	for _, word := range strings.FieldsFunc(text, func(r rune) bool { return r == utf8.RuneError || !part(r) }) {
		if word == name {
			count++
		}
	}
	return count
}
