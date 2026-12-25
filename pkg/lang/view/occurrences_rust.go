package view

import (
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// readRustOccurrences reads one whole Rust file or gives the reason it is a
// skip. r#type and type are one name.
func readRustOccurrences(src []byte, name string) (*OccurrenceResult, string) {
	read, reason := extractor.ScanRustLexical(src)
	if reason != "" {
		return nil, reason
	}
	return lexicalOccurrences(src, strings.TrimPrefix(name, "r#"), unrawName, read.Names, read.Comments, read.Strings), ""
}

// unrawName is the name a Rust identifier spells.
func unrawName(written string) string { return strings.TrimPrefix(written, "r#") }
