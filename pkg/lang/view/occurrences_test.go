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
		CommentMatches: 2, StringMatches: 3,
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
		"other.rb":  {Data: []byte("alpha = 3\n")},
	}
	one := ReadOccurrences(t.Context(), files, "alpha", TreeOptions{Workers: 1})
	four := ReadOccurrences(t.Context(), files, "alpha", TreeOptions{Workers: 4})
	if !reflect.DeepEqual(one, four) || one.FilesRead != 2 || len(one.Files) != 2 ||
		!reflect.DeepEqual(one.Skipped, []TreeSkip{{Path: "broken.go", Reason: "unreadable"}, {Path: "other.rb", Reason: SkipUnmeasuredDialect}}) {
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

func TestPythonOccurrencesReadNamesAndFStringFields(t *testing.T) {
	source := "\xef\xbb\xbfmatch = case = type = _ = 1if x else 0x1f\r\n" +
		"x = f'x {x!r:>{x}} {{x}} {f'{x}'} \\N{DASH} {x=}' # x\r\n" +
		"\fy = rf\"\\{x}\" 'x'\r\n"
	got, reason := readPythonOccurrences(t.Context(), []byte(source), "x")
	if reason != "" || len(got.Ranges) != 7 || got.CommentMatches != 1 || got.StringMatches != 3 {
		t.Fatalf("occurrences = %+v, reason %q", got, reason)
	}
	for _, span := range got.Ranges {
		if source[span.StartByte:span.EndByte] != "x" {
			t.Errorf("range %+v does not read back the name", span)
		}
	}
	for name, want := range map[string]int{"match": 1, "case": 1, "type": 1, "_": 1, "if": 0, "DASH": 0, "f": 0, "r": 1} {
		if got, _ := readPythonOccurrences(t.Context(), []byte(source), name); len(got.Ranges) != want {
			t.Errorf("%s: %d ranges, want %d", name, len(got.Ranges), want)
		}
	}
}

func TestPythonOccurrencesSkipWhatTheyCannotRead(t *testing.T) {
	for source, want := range map[string]string{
		"x = 'open\n":         "syntax-error",
		"x = (\n":             "syntax-error",
		"def f(:\n  x\n":      "syntax-error",
		"if x:\n    x\n  x\n": "syntax-error",
		"print x\n":           "syntax-error",
		"x = t'{x}'\n":        "syntax-error",
		"try:\n    pass\nexcept A, B:\n    pass\n": "syntax-error",
		"raise E, \"m\"\n":                         "syntax-error",
		"def f((a, b)):\n    pass\n":               "syntax-error",
		"x = 0777\n":                               "syntax-error",
		"x = 10L\n":                                "syntax-error",
		"x = 1 <> 2\n":                             "syntax-error",
		"x = ur\"a\"\n":                            "syntax-error",
		"x = b\"é\"\n":                             "syntax-error",
		"x = 1\n    y = 2\n":                       "syntax-error",
		"  x = 1\n":                                "syntax-error",
		"if x:\ny = 1\n":                           "syntax-error",
		"if x:\n":                                  "syntax-error",
		"def f(a=1, b):\n    pass\n":               "syntax-error",
		"x = lambda a=1, b: a\n":                   "syntax-error",
		"# coding: latin-1\nx = 1\n":               "unreadable",
		"x = '\xff'\n":                             "unreadable",
	} {
		if got, reason := readPythonOccurrences(t.Context(), []byte(source), "x"); got != nil || reason != want {
			t.Errorf("%q: result %+v, reason %q, want %q", source, got, reason, want)
		}
	}
	files := fstest.MapFS{"a.py": {Data: []byte("x = 1\n")}, "b.pyi": {Data: []byte("x: int\n")}, "c.py": {Data: []byte("x = (\n")}}
	got := ReadOccurrences(t.Context(), files, "x", TreeOptions{})
	if len(got.Files) != 2 || got.Files[0].Dialect != "python" ||
		!reflect.DeepEqual(got.Skipped, []TreeSkip{{Path: "c.py", Reason: "syntax-error"}}) {
		t.Fatalf("tree read: %+v", got)
	}
}

func TestPythonOccurrencesReadTheNeighborsOfRefusedForms(t *testing.T) {
	for _, source := range []string{
		"try:\n    pass\nexcept (A, B) as e:\n    pass\n",
		"raise E(1, 2) from x\n",
		"x = 00 + 0_0 + 09.5 + 0777j + 1_000 + 0x_F + 1. + .5 + 1if x else 2\n",
		"x = b\"a\" if\"é\" else rb'b'\n",
		"def f(a, /, b=1, *, c, d=2, **e):\n    pass\n",
		"def f(a=1, *x: int, b): return lambda c=1, *, d: d\n",
		"class A:  # c\n\n    # c\n    x = y[1:\n2]\n    if x: pass\n",
		"match x:\n    case\"a\":\n        pass\n",
	} {
		if _, reason := readPythonOccurrences(t.Context(), []byte(source), "x"); reason != "" {
			t.Errorf("%q: skipped as %s", source, reason)
		}
	}
}

func TestGoOccurrencesStringEscapesEndNoWord(t *testing.T) {
	source := []byte("package p\nvar s = \"a\\nfoo\\tfoo\" // foo\n")
	got, err := readGoOccurrences(source, "foo")
	if err != nil || got.StringMatches != 2 || got.CommentMatches != 1 {
		t.Fatalf("occurrences = %+v, error %v", got, err)
	}
	source = []byte("package p\nvar s = \"\\x41foo \\u00e9foo \\U0001F600foo \\101foo \\\"foo \\\\nfoo\"\nvar r = `\\nfoo`\n")
	for name, want := range map[string]int{"foo": 2, "nfoo": 2, "Afoo": 2, "x41foo": 0} {
		if got, err := readGoOccurrences(source, name); err != nil || got.StringMatches != want {
			t.Errorf("%s: occurrences = %+v, error %v, want %d", name, got, err, want)
		}
	}
}

func TestGoOccurrencesSkipDottedNames(t *testing.T) {
	files := fstest.MapFS{"a.go": {Data: []byte("package a\nfunc f() { fmt.Println() }\n")}}
	got := ReadOccurrences(t.Context(), files, "fmt.Println", TreeOptions{})
	if got.FilesRead != 0 || len(got.Files) != 0 ||
		!reflect.DeepEqual(got.Skipped, []TreeSkip{{Path: "a.go", Reason: SkipUnmeasuredDialect}}) {
		t.Fatalf("dotted name on Go = %+v", got)
	}
}
