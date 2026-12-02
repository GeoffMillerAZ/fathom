package lang_test

import (
	"encoding/json"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestSourceRangeUsesAuthoredBytes(t *testing.T) {
	source := []byte("\xef\xbb\xbfα😀\r\nid id \"\\u03b1\"\xff\n")
	index := lang.NewSourceIndex(source)
	for _, tc := range []struct {
		name                       string
		start, end                 int
		line, col, endLine, endCol uint64
	}{
		{"BOM", 0, 3, 1, 1, 1, 4},
		{"non-ASCII", 3, 5, 1, 4, 1, 6},
		{"astral", 5, 9, 1, 6, 1, 10},
		{"CRLF", 9, 11, 1, 10, 2, 1},
		{"first name", 11, 13, 2, 1, 2, 3},
		{"second name", 14, 16, 2, 4, 2, 6},
		{"escape", 17, 25, 2, 7, 2, 15},
		{"invalid UTF-8", 25, 26, 2, 15, 2, 16},
		{"EOF", 27, 27, 3, 1, 3, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, okay := index.Range(tc.start, tc.end)
			want := lang.SourceRange{StartByte: tc.start, EndByte: tc.end, Line: tc.line, Col: tc.col, EndLine: tc.endLine, EndCol: tc.endCol}
			if !okay || got != want {
				t.Fatalf("range = %+v (%t), want %+v", got, okay, want)
			}
		})
	}

	wantPosition := func(offset int) (uint64, uint64) {
		line, col := uint64(1), uint64(1)
		for _, b := range source[:offset] {
			if b == '\n' {
				line, col = line+1, 1
			} else {
				col++
			}
		}
		return line, col
	}
	for start := range len(source) + 1 {
		for end := start; end <= len(source); end++ {
			line, col := wantPosition(start)
			endLine, endCol := wantPosition(end)
			got, okay := index.Range(start, end)
			if !okay || got != (lang.SourceRange{StartByte: start, EndByte: end, Line: line, Col: col, EndLine: endLine, EndCol: endCol}) {
				t.Fatalf("range %d:%d disagrees with direct authored byte count: %+v", start, end, got)
			}
		}
	}

	for _, bad := range [][2]int{{-1, 0}, {1, 0}, {0, len(source) + 1}} {
		if _, okay := index.Range(bad[0], bad[1]); okay {
			t.Fatalf("invalid offsets admitted: %v", bad)
		}
	}
}

func TestSourceRangeWire(t *testing.T) {
	var empty lang.SourceIndex
	got, okay := empty.Range(0, 0)
	if !okay {
		t.Fatal("empty file has no origin")
	}
	wire, err := json.Marshal(got)
	const want = `{"start_byte":0,"end_byte":0,"line":1,"col":1,"end_line":1,"end_col":1}`
	if err != nil || string(wire) != want {
		t.Fatalf("range wire = %s, %v; want %s", wire, err, want)
	}
}
