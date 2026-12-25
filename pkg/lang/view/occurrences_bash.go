package view

import (
	"context"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// readBashOccurrences reads one whole bash file or gives the reason it is a skip.
func readBashOccurrences(ctx context.Context, source []byte, name string) (*OccurrenceResult, string) {
	read, reason := scanBash(ctx, source)
	if reason != "" {
		return nil, reason
	}
	out := lexicalOccurrences(source, name, asWritten, read.names, nil, nil)
	for _, span := range read.comments {
		out.CommentMatches += shellSpellingCount(string(source[span[0]:span[1]]), name)
	}
	for _, span := range read.strings {
		out.StringMatches += shellSpellingCount(string(source[span[0]:span[1]]), name)
	}
	index := lang.NewSourceIndex(source)
	for _, u := range read.unknown {
		if u.word != "" && shellSpellingCount(u.word, name) == 0 {
			continue
		}
		at, _ := index.Range(u.span[0], u.span[1])
		out.Unknown = append(out.Unknown, OccurrenceUnknown{Range: at, Reason: u.reason})
	}
	return out, ""
}

type bashRead struct {
	names, comments, strings [][2]int
	unknown                  []bashUnknown
}

// scanBash takes comments, strings and the skip reason from the extractor and
// the names from the walk.
func scanBash(ctx context.Context, source []byte) (bashRead, string) {
	lexical, reason := extractor.ScanShellLexical(ctx, source)
	if reason != "" {
		return bashRead{}, reason
	}
	walk, err := walkBashNames(ctx, source)
	if err != nil {
		return bashRead{}, "unreadable"
	}
	out := bashRead{comments: lexical.Comments, unknown: walk.unknown}
	for start, end := range walk.names {
		out.names = append(out.names, [2]int{start, end})
	}
	// The extractor knows the expansions of a heredoc body, which the grammar
	// does not always read.
	for _, span := range lexical.Names {
		if _, ok := walk.names[span[0]]; !ok && walk.inHeredoc(span[0]) {
			out.names = append(out.names, span)
		}
	}
	slices.SortFunc(out.names, func(a, b [2]int) int { return a[0] - b[0] })
	// A word the walk reads as a name is not string text.
	for _, span := range lexical.Strings {
		at := span[0]
		for _, name := range out.names {
			if name[0] >= at && name[1] <= span[1] {
				out.strings = append(out.strings, [2]int{at, name[0]})
				at = name[1]
			}
		}
		out.strings = append(out.strings, [2]int{at, span[1]})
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
