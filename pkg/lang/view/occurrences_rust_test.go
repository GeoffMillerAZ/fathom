package view

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

type rustNativeTotals struct {
	InputSHA256 string `json:"input_sha256"`
	Files       int    `json:"files"`
	Read        int    `json:"read"`
	Exact       int    `json:"exact"`
	Names       int    `json:"names"`
}

// compareRustNative holds every file the reader reports as read to the native
// ranges of all its names.
func compareRustNative(t *testing.T, input string) rustNativeTotals {
	t.Helper()
	file, err := os.Open(input)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	digest := sha256.New()
	rows := bufio.NewScanner(io.TeeReader(file, digest))
	rows.Buffer(make([]byte, 64<<10), 32<<20)
	var total rustNativeTotals
	for rows.Scan() {
		var row struct {
			Path     string   `json:"path"`
			Source   []byte   `json:"source"`
			Readable bool     `json:"readable"`
			Names    [][2]int `json:"names"`
		}
		if err := json.Unmarshal(rows.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		total.Files++
		got, reason := extractor.ScanRustLexical(row.Source)
		if reason != "" {
			t.Logf("%s: skipped, %s", row.Path, reason)
			continue
		}
		total.Read++
		if !row.Readable {
			t.Errorf("%s: read a file proc-macro2 refuses", row.Path)
			continue
		}
		if !slices.Equal(got.Names, row.Names) {
			t.Errorf("%s: ranges differ (%d native, %d read)", row.Path, len(row.Names), len(got.Names))
			continue
		}
		total.Exact++
		total.Names += len(row.Names)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	total.InputSHA256 = hex.EncodeToString(digest.Sum(nil))
	return total
}

// The hand-written files and their proc-macro2 ranges are committed. The pinned
// crates are staged by calibration/oracles/lang-library/lp2-157/native.py and
// named by FATHOM_LP2157_INPUT.
func TestRustOccurrencesAgreeWithLexer(t *testing.T) {
	local := compareRustNative(t, "testdata/rustoccurrences/native.jsonl")
	if local.Files != 2 || local.Read != 1 || local.Exact != 1 {
		t.Fatalf("hand-written files: %+v", local)
	}
	input := os.Getenv("FATHOM_LP2157_INPUT")
	if input == "" {
		return
	}
	record, err := os.ReadFile("testdata/rustoccurrences/pinned.json")
	if err != nil {
		t.Fatal(err)
	}
	var want rustNativeTotals
	if err := json.Unmarshal(record, &want); err != nil {
		t.Fatal(err)
	}
	got := compareRustNative(t, input)
	t.Logf("%+v", got)
	if got != want || got.Exact != got.Read || got.Read*100 < got.Files*95 || got.Files < 500 {
		t.Fatalf("pinned crates: %+v, record %+v", got, want)
	}
}

func TestRustOccurrencesForms(t *testing.T) {
	for _, tc := range []struct {
		source, name string
		ranges       int
	}{
		{"fn f<'a>(x: &'a str) {}\n", "a", 0},
		{"struct S { r#type: u8 }\n", "type", 1},
		{"struct S { r#type: u8 }\n", "r#type", 1},
		{"type A = u8;\n", "type", 0},
		{"macro_rules! m { ($x:expr) => { $x + 1 } }\n", "x", 2},
		{"fn f() { let n = 1usize+offset; }\n", "offset", 1},
		{"fn f() { gen(); }\n", "gen", 1},
	} {
		got, reason := readRustOccurrences([]byte(tc.source), tc.name)
		if reason != "" || len(got.Ranges) != tc.ranges {
			t.Errorf("%q %s: reason %q, read %+v, want %d ranges", tc.source, tc.name, reason, got, tc.ranges)
		}
	}
	source := "/// x\n/* /* x */ x */\nfn x() { print!(\"{x}\", br\"x\", 'x'); }\n"
	got, reason := readRustOccurrences([]byte(source), "x")
	if reason != "" || len(got.Ranges) != 1 || got.CommentMatches != 3 || got.StringMatches != 2 {
		t.Errorf("match counts: %q %+v", reason, got)
	}
	for _, broken := range []string{"fn f() {", "fn f() }", "/* open", "\"open", "r#\"open\"", "'", "let a = `;", "\xff"} {
		if _, reason := readRustOccurrences([]byte(broken), "a"); reason != extractor.ScriptSyntaxError {
			t.Errorf("%q: reason %q", broken, reason)
		}
	}
}
