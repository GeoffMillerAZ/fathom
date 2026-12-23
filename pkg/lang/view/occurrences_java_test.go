package view

import (
	"bufio"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// TestJavaOccurrencesAgreeWithJavaParser compares every name range of each
// native-accepted file with JavaParser's token ranges. The rows come from
// calibration/oracles/lang-library/lp2-47d/TokenDump.java.
func TestJavaOccurrencesAgreeWithJavaParser(t *testing.T) {
	manifest := os.Getenv("FATHOM_LP247D_INPUT")
	if manifest == "" {
		t.Skip("set FATHOM_LP247D_INPUT to the JavaParser rows")
	}
	file, err := os.Open(manifest)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	rows := bufio.NewScanner(file)
	rows.Buffer(make([]byte, 64<<10), 64<<20)
	var accepted, read, exact, ranges int
	for rows.Scan() {
		var input struct {
			Path     string
			Source   []byte
			Accepted bool
			Names    [][2]int
		}
		if err := json.Unmarshal(rows.Bytes(), &input); err != nil {
			t.Fatal(err)
		}
		if !input.Accepted {
			continue
		}
		accepted++
		got, reason := extractor.ScanJavaLexical(t.Context(), input.Source)
		if reason != "" {
			t.Logf("skip %s: %s", input.Path, reason)
			continue
		}
		read++
		if slices.Equal(got.Names, input.Names) {
			exact++
			ranges += len(input.Names)
			continue
		}
		t.Errorf("%s: missing %v, extra %v", input.Path, spanTexts(input.Source, input.Names, got.Names), spanTexts(input.Source, got.Names, input.Names))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	t.Logf("accepted %d, read %d, exact %d, ranges %d", accepted, read, exact, ranges)
	if accepted < 1000 || float64(read) < 0.95*float64(accepted) || exact != read {
		t.Errorf("below the bar: accepted %d, read %d, exact %d", accepted, read, exact)
	}
}

func TestJavaOccurrencesForms(t *testing.T) {
	for _, tc := range []struct {
		source, name string
		ranges       int
	}{
		{"record R(int a) {}\n", "record", 0},
		{"class A { int record, var, yield, sealed, permits, module; }\n", "record", 1},
		{"class A { int record, var, yield, sealed, permits, module; }\n", "var", 1},
		{"class A { void f() { var x = 1; for (var y : z) {} } }\n", "var", 0},
		{"class A { int f(int k) { return switch (k) { default -> { yield k; } }; } }\n", "yield", 0},
		{"sealed interface I permits J {}\n", "permits", 0},
		{"module a.b { requires transitive c.d; exports a.e to f.g; }\n", "d", 1},
		{"module a.b { requires transitive c.d; }\n", "requires", 0},
		{"class A { void f() { g((_, b) -> b); } }\n", "_", 1},
		{"class A { boolean a = true, b = false; Object c = null; }\n", "true", 0},
		{"class A { boolean a = true, b = false; Object c = null; }\n", "null", 0},
		{"class A { String s = \"\"\"\n  x \"x\" x\n  \"\"\"; }\n", "x", 0},
	} {
		got, reason := readJavaOccurrences(t.Context(), []byte(tc.source), tc.name)
		if reason != "" || len(got.Ranges) != tc.ranges {
			t.Errorf("%q %s: reason %q, read %+v, want %d ranges", tc.source, tc.name, reason, got, tc.ranges)
		}
	}
	source := "/** {@link x} x */\nclass x { String s = \"x\" + \"\"\"\n  x\\n x\n  \"\"\"; char c = 'x'; }\n"
	got, reason := readJavaOccurrences(t.Context(), []byte(source), "x")
	if reason != "" || len(got.Ranges) != 1 || got.CommentMatches != 2 || got.StringMatches != 3 {
		t.Errorf("match counts: %q %+v", reason, got)
	}
	for source, want := range map[string]string{
		"class A { int \\u0061b; }\n":                extractor.JavaUnicodeEscape,
		"class A { int a\\uuu0062; }\n":              extractor.JavaUnicodeEscape,
		"class A { } // \\u000a int b;\n":            extractor.JavaUnicodeEscape,
		"class A { String s = \"\\u0022; int b\"; }": extractor.JavaUnicodeEscape,
		"class A {\n": extractor.ScriptSyntaxError,
		"class A { String s = \"\\u0041 \\\\u\"; char c = '\"'; } // \\u0041\n": "",
	} {
		if _, reason := readJavaOccurrences(t.Context(), []byte(source), "a"); reason != want {
			t.Errorf("%q: reason %q, want %q", source, reason, want)
		}
	}
}
