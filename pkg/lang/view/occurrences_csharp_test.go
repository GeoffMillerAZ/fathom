package view

import (
	"bufio"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// TestCSharpOccurrencesAgreeWithRoslyn compares every name range of each
// native-accepted file with Roslyn's identifier token ranges. The rows come
// from calibration/oracles/lang-library/lp2-194.
func TestCSharpOccurrencesAgreeWithRoslyn(t *testing.T) {
	manifest := os.Getenv("FATHOM_LP2194_INPUT")
	if manifest == "" {
		t.Skip("set FATHOM_LP2194_INPUT to the Roslyn rows")
	}
	file, err := os.Open(manifest)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	rows := bufio.NewScanner(file)
	rows.Buffer(make([]byte, 64<<10), 64<<20)
	var accepted, plain, read, exact, ranges int
	skips := map[string]int{}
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
		got, reason := extractor.ScanCSharpLexical(t.Context(), input.Source)
		if reason != extractor.CSharpConditionalDirective {
			plain++
		}
		if reason != "" {
			skips[reason]++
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
	t.Logf("accepted %d, without conditional directives %d, read %d, exact %d, ranges %d, skips %v", accepted, plain, read, exact, ranges, skips)
	if accepted < 1000 || float64(read) < 0.95*float64(plain) || exact != read {
		t.Errorf("below the bar: accepted %d, plain %d, read %d, exact %d", accepted, plain, read, exact)
	}
}

func TestCSharpOccurrencesForms(t *testing.T) {
	for _, tc := range []struct {
		source, name string
		ranges       int
	}{
		{"class A { int @x; void F() { x = @x; } }\n", "x", 3},
		{"class A { void F() { var v = nameof(A); dynamic d = v; } }\n", "var", 1},
		{"class A { void F() { var v = nameof(A); dynamic d = v; } }\n", "nameof", 1},
		{"class A { void F() { dynamic d = null; } }\n", "dynamic", 1},
		{"class A { int P { set => F(value); } }\n", "value", 1},
		{"class A { int P { get => field; set => this.field = value; } }\n", "field", 1},
		{"class A { int field; void F() { field = 1; } }\n", "field", 2},
		{"class A { object P { get { return p->field; } } }\n", "field", 1},
		{"class A { object P { get { return F(field: 1); } } }\n", "field", 1},
		{"class A { object P { get { return o is { field: 1 }; } } }\n", "field", 1},
		{"class A { object P { get { return o is { field.Length: 1 }; } } }\n", "field", 1},
		{"class A { object P { get { return (field: 1, b: 2); } } }\n", "field", 1},
		{"class A { object P { get { return a?.field; } } }\n", "field", 1},
		{"class A { object P { get { return a. /* c */ field; } } }\n", "field", 1},
		{"class A { object P { get { return new T { field = 1 }; } } }\n", "field", 1},
		{"class A { object P { get { return new { field = 1 }; } } }\n", "field", 1},
		{"class A { object P { get { return o is field or Color.field; } } }\n", "field", 2},
		{"class A { object P { get { return new field(); } } }\n", "field", 1},
		{"class A { object P { get { return (field)x; } } }\n", "field", 1},
		{"class A { object P { get { return o is T field; } } }\n", "field", 1},
		{"class A { object P { get { return o switch { field => 1, _ => 2 }; } } }\n", "field", 1},
		{"class A { object P { get { return from field in a select 1; } } }\n", "field", 1},
		{"class A { object P { get { return field.Length + field[0] + field!.Length + field++; } } }\n", "field", 0},
		{"class A { object P { get { return F(field, x: field, ref field); } } }\n", "field", 0},
		{"class A { object P { get { return o with { field = 1 }; } } }\n", "field", 0},
		{"class A { object P { get { return new { field }; } } }\n", "field", 0},
		{"class A { object P { get { return nameof(field) + (field) + $\"{field}\" + new[] { field }; } } }\n", "field", 0},
		{"class A { object P { get { field ??= (int)field; return c ? field : field; } } }\n", "field", 0},
		{"class A { object P { get { var x = field; G(y => field); return from a in field select field; } } }\n", "field", 0},
		{"class A { object P { get { foreach (var a in field) { if (field) { await field; } } return (field, 1); } } }\n", "field", 0},
		{"class A { bool F(object o) => o is var v && o switch { var w => true }; }\n", "var", 0},
		{"class A { int[] a = [with(1), 2]; }\n", "with", 0},
		{"class A { int[] a = [F(1)]; }\n", "F", 1},
		{"class A { void F(object o) { switch (o) { case _: break; } if (o is _) {} G(out var _, out int _); } }\n", "_", 2},
		{"class A { unsafe void F() { delegate* unmanaged[Cdecl]<void> p; } }\n", "Cdecl", 1},
		{"class A { unsafe void F() { delegate* unmanaged[Cdecl]<void> p; } }\n", "unmanaged", 0},
		{"class A<T> where T : unmanaged { }\n", "unmanaged", 1},
		{"class A { global::System.Int32 a; }\n", "global", 0},
		{"class A { void F() { G(static v => v, (_, w) => w); } }\n", "v", 2},
		{"class A { nint a; nuint b; int c; }\n", "nint", 1},
		{"class A { nint a; nuint b; int c; }\n", "int", 0},
		{"class A<T> where T : notnull { }\n", "notnull", 1},
		{"class A { string S(int x) => $\"x {x} {x,3:N} {S(x)}\" + $@\"x {x}\" + $\"\"\"x {x}\"\"\"; }\n", "x", 6},
		{"#pragma warning disable x\n#region x\nclass A { }\n#endregion\n", "x", 0},
		{"class A { string s = @\"\n#if x\n\"; int x; }\n", "x", 1},
	} {
		got, reason := readCSharpOccurrences(t.Context(), []byte(tc.source), tc.name)
		if reason != "" || len(got.Ranges) != tc.ranges {
			t.Errorf("%q %s: reason %q, read %+v, want %d ranges", tc.source, tc.name, reason, got, tc.ranges)
		}
	}
	source := "/// <see cref=\"x\"/>\nclass x { /* x */ string s = \"x\" + @\"x\" + $\"x {1} x\" + \"\"\"x\"\"\"; char c = 'x'; }\n"
	got, reason := readCSharpOccurrences(t.Context(), []byte(source), "x")
	if reason != "" || len(got.Ranges) != 1 || got.CommentMatches != 2 || got.StringMatches != 5 {
		t.Errorf("match counts: %q %+v", reason, got)
	}
	for source, want := range map[string]string{
		"class A { int \\u0061b; }\n":                  extractor.CSharpUnicodeEscape,
		"class A { int a\\u0062; }\n":                  extractor.CSharpUnicodeEscape,
		"\ufeff#if X\nclass A { }\n#endif\n":           extractor.CSharpConditionalDirective,
		"class A { }\n  # else\n":                      extractor.CSharpConditionalDirective,
		"class A {\n":                                  extractor.ScriptSyntaxError,
		"class A { string s = \"\\u0041\"; } // \\u\n": "",
	} {
		if _, reason := readCSharpOccurrences(t.Context(), []byte(source), "a"); reason != want {
			t.Errorf("%q: reason %q, want %q", source, reason, want)
		}
	}
}
