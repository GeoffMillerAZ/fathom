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

type pythonNativeTotals struct {
	InputSHA256    string `json:"input_sha256"`
	Files          int    `json:"files"`
	NativeReadable int    `json:"native_readable"`
	Read           int    `json:"read"`
	Exact          int    `json:"exact"`
	Names          int    `json:"names"`
	FStringNames   int    `json:"fstring_names"`
}

// comparePythonNative holds every file the reader reports as read to the
// native ranges of all its names.
func comparePythonNative(t *testing.T, input string) pythonNativeTotals {
	t.Helper()
	file, err := os.Open(input)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	digest := sha256.New()
	rows := bufio.NewScanner(io.TeeReader(file, digest))
	rows.Buffer(make([]byte, 64<<10), 32<<20)
	var total pythonNativeTotals
	for rows.Scan() {
		var row struct {
			Path         string   `json:"path"`
			Source       []byte   `json:"source"`
			Readable     bool     `json:"readable"`
			Names        [][2]int `json:"names"`
			FStringNames int      `json:"fstring_names"`
		}
		if err := json.Unmarshal(rows.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		total.Files++
		got, reason := extractor.ScanPythonLexical(t.Context(), row.Source)
		if !row.Readable {
			if reason == "" {
				t.Errorf("%s: read a file CPython refuses", row.Path)
			}
			continue
		}
		total.NativeReadable++
		if reason != "" {
			t.Logf("%s: skipped, %s", row.Path, reason)
			continue
		}
		total.Read++
		slices.SortFunc(got.Names, func(a, b [2]int) int { return a[0] - b[0] })
		if !slices.Equal(got.Names, row.Names) {
			t.Errorf("%s: ranges differ (%d native, %d read)", row.Path, len(row.Names), len(got.Names))
			continue
		}
		total.Exact++
		total.Names += len(row.Names)
		total.FStringNames += row.FStringNames
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	total.InputSHA256 = hex.EncodeToString(digest.Sum(nil))
	return total
}

// The hand-written files and their CPython 3.13.17 ranges are committed. The
// pinned subjects are staged by native.py and named by FATHOM_LP247B_PY_INPUT.
func TestPythonOccurrencesAgreeWithTokenize(t *testing.T) {
	local := comparePythonNative(t, "testdata/pyoccurrences/native.jsonl")
	if local.NativeReadable != 2 || local.Exact != 2 {
		t.Fatalf("hand-written files: %+v", local)
	}
	input := os.Getenv("FATHOM_LP247B_PY_INPUT")
	if input == "" {
		return
	}
	record, err := os.ReadFile("testdata/pyoccurrences/pinned.json")
	if err != nil {
		t.Fatal(err)
	}
	var want pythonNativeTotals
	if err := json.Unmarshal(record, &want); err != nil {
		t.Fatal(err)
	}
	got := comparePythonNative(t, input)
	t.Logf("%+v", got)
	if got != want || got.Exact != got.Read || got.Read*100 < got.NativeReadable*95 ||
		got.NativeReadable < 1000 || got.FStringNames < 200 {
		t.Fatalf("pinned subjects: %+v, record %+v", got, want)
	}
}
