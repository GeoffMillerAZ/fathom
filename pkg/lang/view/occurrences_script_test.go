package view

import (
	"bufio"
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// TestScriptOccurrencesAgreeWithCompiler compares every name range of each
// native-accepted file with the pinned TypeScript compiler's syntax tree. The
// rows come from calibration/oracles/lang-library/lp2-47c/native.cjs.
func TestScriptOccurrencesAgreeWithCompiler(t *testing.T) {
	manifest := os.Getenv("FATHOM_LP247C_INPUT")
	if manifest == "" {
		t.Skip("set FATHOM_LP247C_INPUT to the native compiler rows")
	}
	file, err := os.Open(manifest)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	rows := bufio.NewScanner(file)
	rows.Buffer(make([]byte, 64<<10), 64<<20)
	type tally struct{ accepted, read, exact, ranges, refusedRead int }
	tallies := map[string]*tally{"typescript": {}, "javascript": {}}
	for rows.Scan() {
		var input struct {
			Path, Dialect string
			Source        []byte
			Accepted      bool
			Names         [][2]int
		}
		if err := json.Unmarshal(rows.Bytes(), &input); err != nil {
			t.Fatal(err)
		}
		count := tallies[input.Dialect]
		got, reason := extractor.ScanScriptLexical(t.Context(), input.Path, input.Source)
		if !input.Accepted {
			if reason == "" {
				count.refusedRead++
			}
			continue
		}
		count.accepted++
		if reason != "" {
			t.Logf("skip %s: %s", input.Path, reason)
			continue
		}
		count.read++
		if slices.Equal(got.Names, input.Names) {
			count.exact++
			count.ranges += len(input.Names)
			continue
		}
		t.Errorf("%s: missing %v, extra %v", input.Path, spanTexts(input.Source, input.Names, got.Names), spanTexts(input.Source, got.Names, input.Names))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for dialect, count := range tallies {
		t.Logf("%s: %+v", dialect, *count)
		if count.accepted < 1000 || float64(count.read) < 0.90*float64(count.accepted) || count.exact != count.read {
			t.Errorf("%s is below the bar: %+v", dialect, *count)
		}
	}
}

// spanTexts gives the offsets of the spans in from that other lacks.
func spanTexts(source []byte, from, other [][2]int) []string {
	var out []string
	for _, span := range from {
		if !slices.Contains(other, span) && len(out) < 4 {
			low := max(0, span[0]-30)
			out = append(out, strconv.Quote(string(source[low:span[0]])+"«"+string(source[span[0]:span[1]])+"»"))
		}
	}
	return out
}

func TestScriptOccurrencesForms(t *testing.T) {
	for _, tc := range []struct {
		path, source, name string
		ranges             int
	}{
		{"a.ts", "class A { constructor() {} }\n", "constructor", 0},
		{"a.js", "class A { static constructor() {} }\n", "constructor", 0},
		{"a.ts", "declare class A { constructor(); }\n", "constructor", 0},
		{"a.ts", "class A { get constructor() { return 1 } }\ninterface I { constructor(): void }\n", "constructor", 2},
		{"a.js", "const o = { constructor() {} }; o.constructor\n", "constructor", 2},
		{"a.ts", "let a: undefined = undefined\n", "undefined", 1},
		{"a.js", "export { a as default } from './a'\nimport.meta; function f() { new.target }\n", "default", 1},
		{"a.js", "import.meta; import.meta.url\n", "meta", 2},
		{"a.ts", "let x = [1] as const\n", "const", 1},
		{"a.ts", "function f(this: A): typeof this.a.b { return 1 }\n", "this", 2},
		{"a.ts", "let a: typeof this.a.b.c; let b: typeof this['x']; this.a.b.c\n", "this", 2},
		{"a.ts", "let a = <const>[1]; let b = <const>{ c: <const>'d' }\n", "const", 3},
		{"a.ts", "let n: bigint; let m: N.bigint\n", "bigint", 1},
		{"a.js", "class A { #x = 1; f() { return this.#x } }\n", "#x", 2},
		{"a.js", "const s = `x ${x} x`\n", "x", 1},
		{"a.tsx", "const e = <Tag name={v}>Tag</Tag>\n", "Tag", 2},
		{"a.jsx", "const e = <Tag name={v}>Tag</Tag>\n", "Tag", 2},
	} {
		got, reason := readScriptOccurrences(t.Context(), lang.File{Path: tc.path, Src: []byte(tc.source)}, tc.name)
		if reason != "" || len(got.Ranges) != tc.ranges {
			t.Errorf("%s %q %s: reason %q, read %+v, want %d ranges", tc.path, tc.source, tc.name, reason, got, tc.ranges)
		}
	}
	got, reason := readScriptOccurrences(t.Context(), lang.File{Path: "a.ts", Src: []byte("// x\nconst a = \"x\" + `x ${x} x`\n")}, "x")
	if reason != "" || len(got.Ranges) != 1 || got.CommentMatches != 1 || got.StringMatches != 3 {
		t.Errorf("match counts: %q %+v", reason, got)
	}
	for _, path := range []string{"a.ts", "a.tsx", "a.js"} {
		if got, reason := readScriptOccurrences(t.Context(), lang.File{Path: path, Src: []byte("const a = (\n")}, "a"); got != nil || reason != extractor.ScriptSyntaxError {
			t.Errorf("%s: recovery read %+v, reason %q", path, got, reason)
		}
	}
}
