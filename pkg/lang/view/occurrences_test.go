package view

import (
	"bytes"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestLX55GoOccurrencesRetainAuthoredRanges(t *testing.T) {
	source := []byte("\xef\xbb\xbfpackage sample\r\n" +
		"func alpha() { alpha(); alpha_x() }\r\n" +
		"// alpha alpha_x alpha\r\n" +
		"var _ = `alpha\ralpha`\r\n" +
		"var _ = \"\\u0061lpha\"\r\n")
	got, err := readGoOccurrences(source, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	want := OccurrenceResult{
		CommentMatches: 2, StringMatches: 2,
		Ranges: []lang.SourceRange{
			{StartByte: 24, EndByte: 29, Line: 2, Col: 6, EndLine: 2, EndCol: 11},
			{StartByte: 34, EndByte: 39, Line: 2, Col: 16, EndLine: 2, EndCol: 21},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("occurrences = %+v, want %+v", got, want)
	}
	for _, span := range got.Ranges {
		if !bytes.Equal(source[span.StartByte:span.EndByte], []byte("alpha")) {
			t.Errorf("range %+v does not read back the authored identifier", span)
		}
	}
}

func TestLX55GoOccurrencesCountUnicodeSpellingOnly(t *testing.T) {
	source := []byte("package sample\nvar /* 😀 */ π = 1 // π π2\nvar _ = \"π\"\n")
	got, err := readGoOccurrences(source, "π")
	if err != nil || got.CommentMatches != 1 || got.StringMatches != 1 || len(got.Ranges) != 1 {
		t.Fatalf("occurrences = %+v, error %v", got, err)
	}
	want := lang.SourceRange{StartByte: 30, EndByte: 32, Line: 2, Col: 16, EndLine: 2, EndCol: 18}
	if got.Ranges[0] != want {
		t.Fatalf("astral prefix changed UTF-8 byte coordinates: %+v, want %+v", got.Ranges[0], want)
	}
	if _, err := readGoOccurrences([]byte("package a\nvar alpha = \"unterminated\n"), "alpha"); err == nil {
		t.Fatal("unreadable token stream was admitted")
	}
}

func TestLX55GoOccurrencesUseBoundedTree(t *testing.T) {
	files := fstest.MapFS{
		"a.go":      {Data: []byte("package a\nvar alpha = 1\n")},
		"b.go":      {Data: []byte("package a\nvar beta = 2 // alpha\n")},
		"broken.go": {Data: []byte("package a\nvar alpha = \"unterminated\n")},
		"other.py":  {Data: []byte("alpha = 3\n")},
	}
	one := ReadOccurrences(t.Context(), files, "alpha", TreeOptions{Workers: 1})
	four := ReadOccurrences(t.Context(), files, "alpha", TreeOptions{Workers: 4})
	if !reflect.DeepEqual(one, four) || one.FilesRead != 2 || len(one.Files) != 2 ||
		!reflect.DeepEqual(one.Skipped, []TreeSkip{{Path: "broken.go", Reason: "unreadable"}, {Path: "other.py", Reason: SkipUnmeasuredDialect}}) {
		t.Fatalf("unexpected per-file lexical reads: %+v, %+v", one, four)
	}
	if one.Files[0].Path != "a.go" || len(one.Files[0].Ranges) != 1 ||
		one.Files[1].Path != "b.go" || one.Files[1].CommentMatches != 1 {
		t.Fatalf("wrong sorted file result: %+v", one.Files)
	}
}

func TestLX55GoOccurrencesUseRecognizedTokensAroundInvalidBytes(t *testing.T) {
	source := []byte("package p\n\xff needle\n")
	got, err := readGoOccurrences(source, "needle")
	want := lang.SourceRange{StartByte: 12, EndByte: 18, Line: 2, Col: 3, EndLine: 2, EndCol: 9}
	if err != nil || len(got.Ranges) != 1 || got.Ranges[0] != want {
		t.Fatalf("occurrences next to an invalid byte = %+v, error %v, want %+v", got, err, want)
	}
	for _, source := range []string{
		"package p\n� needle\n",
		"package p\n// invalid: \xff\nvar needle = \"unterminated\n",
	} {
		if _, err := readGoOccurrences([]byte(source), "needle"); err == nil {
			t.Fatalf("malformed token stream reported a complete read: %q", source)
		}
	}
}
