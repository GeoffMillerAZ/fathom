package view

import (
	"bufio"
	"encoding/json"
	"go/scanner"
	"go/token"
	"os"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// TestLX55PinnedNativeGoRangeEquality compares the shipped lexer and range
// projection against Go's native positions on every frozen tracked blob.
// The optional manifest is staged with verified blob bytes by the reading
// runner and stays outside the ordinary package suite.
func TestLX55PinnedNativeGoRangeEquality(t *testing.T) {
	manifest := os.Getenv("FATHOM_LX55_GO_INPUT")
	if manifest == "" {
		t.Skip("set FATHOM_LX55_GO_INPUT to the frozen Go source stream")
	}
	file, err := os.Open(manifest)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	rows := bufio.NewScanner(file)
	rows.Buffer(make([]byte, 64<<10), 16<<20)
	var files, tokens int
	for rows.Scan() {
		var input struct {
			Path   string `json:"path"`
			Source []byte `json:"source"`
		}
		if err := json.Unmarshal(rows.Bytes(), &input); err != nil {
			t.Fatal(err)
		}
		index := lang.NewSourceIndex(input.Source)
		var got []lang.SourceRange
		if err := scanGoTokens(input.Source, func(kind token.Token, start, end int) {
			if kind == token.IDENT {
				span, ok := index.Range(start, end)
				if !ok {
					t.Fatalf("%s: occurrence outside authored bytes", input.Path)
				}
				got = append(got, span)
			}
		}); err != nil {
			t.Fatalf("%s: door lexer refused the frozen input: %v", input.Path, err)
		}
		want := nativeGoRanges(t, input.Path, input.Source)
		if !slices.Equal(want, got) {
			t.Fatalf("%s: native and door ranges differ (%d native, %d door)", input.Path, len(want), len(got))
		}
		files++
		tokens += len(want)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if files != 1391 || tokens != 905149 {
		t.Fatalf("frozen Go coverage changed: files %d, native identifiers %d", files, tokens)
	}
	t.Logf("LX-55 Go native range equality: %d/%d identifiers across %d/%d pinned files", tokens, tokens, files, files)
}

func nativeGoRanges(t *testing.T, path string, src []byte) []lang.SourceRange {
	t.Helper()
	file := token.NewFileSet().AddFile(path, -1, len(src))
	var lexer scanner.Scanner
	lexer.Init(file, src, func(_ token.Position, _ string) {
		t.Fatalf("%s: native scanner refused the frozen input", path)
	}, 0)
	var out []lang.SourceRange
	for {
		pos, kind, name := lexer.Scan()
		switch kind {
		case token.EOF:
			return out
		case token.IDENT:
			end := pos + token.Pos(len(name))
			a, b := file.PositionFor(pos, false), file.PositionFor(end, false)
			if string(src[a.Offset:b.Offset]) != name {
				t.Fatalf("%s: native identifier did not read back the authored bytes", path)
			}
			out = append(out, lang.SourceRange{
				StartByte: a.Offset, EndByte: b.Offset,
				Line: uint64(a.Line), Col: uint64(a.Column),
				EndLine: uint64(b.Line), EndCol: uint64(b.Column),
			})
		}
	}
}
