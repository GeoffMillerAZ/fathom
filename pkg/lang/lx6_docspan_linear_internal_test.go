package lang

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

// LX-6 r3 F9: the physical end line of a doc is read from the parser's line table, so the work is linear in the
// file. 40,000 documented declarations (each with a // comment, every 100th with a /* block */ comment) on a CRLF
// file read the bytes of the block comments only: the old prefix recount read about 17 GB on 869 kB.
func TestGoDocEndLineWorkIsLinear(t *testing.T) {
	const n = 40000
	var b strings.Builder
	b.WriteString("package p\r\n\r\n")
	var syms []Symbol
	line := 3
	for i := 0; i < n; i++ {
		if i%100 == 0 {
			b.WriteString("/* block\r\ndoc */\r\n")
			line += 2
		} else {
			b.WriteString("// c\r\n")
			line++
		}
		fmt.Fprintf(&b, "var v%d = 1\r\n", i)
		syms = append(syms, Symbol{Name: fmt.Sprintf("v%d", i), Kind: "GoVar", Line: line})
		line++
	}
	src := []byte(b.String())
	var scanned int
	docSpanScanned = func(n int) { scanned += n }
	defer func() { docSpanScanned = nil }()
	res := Result{Symbols: syms}
	res.bindGoDocs(src)
	if limit := 10 * n; scanned > limit {
		t.Errorf("%d bytes read to find %d comment ends in a %d-byte file, want at most %d", scanned, n, len(src), limit)
	}
	// Still right: a line comment is the line above its var, a block comment the two (CRLF controls).
	for i, s := range res.Symbols {
		span := 1 + boolInt(i%100 == 0) // lines of the comment
		if s.DocEndLine != s.Line-1 || s.DocLine != s.Line-span {
			t.Fatalf("symbol %d: line %d doc %d-%d", i, s.Line, s.DocLine, s.DocEndLine)
		}
	}
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// LX-6 r3 K134: the end line comes from the parser's line table, not from counting newlines in the source before the
// comment. The bytes before the comment are blanked here, so an implementation that counts them in src answers line
// 1, and the table answers the true line.
func TestGoDocEndLineComesFromLineTable(t *testing.T) {
	src := []byte("package p\r\n\r\nvar a = 1\r\n\r\n/* block\r\ndoc */\r\nvar b = 2\r\n")
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "p.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	var doc *ast.CommentGroup
	for _, c := range f.Comments {
		doc = c
	}
	start := fset.Position(doc.Pos()).Offset
	blanked := append(bytes.Repeat([]byte{'x'}, start), src[start:]...)
	if got := physicalEndLine(fset, blanked, doc); got != 6 {
		t.Errorf("end line %d, want 6", got)
	}
}

// LX-6 r4 F9: one block comment shared by every name of a multi-name declaration is scanned once, not once per name.
// 2,000 names under one 100 kB block comment read about the comment's length, not 2,000 times it.
func TestGoDocEndLineSharedBlockScannedOnce(t *testing.T) {
	const names = 2000
	const commentLen = 100000
	var b strings.Builder
	b.WriteString("package p\r\n\r\n/* ")
	b.WriteString(strings.Repeat("x", commentLen))
	b.WriteString(" */\r\nvar ")
	var syms []Symbol
	for i := 0; i < names; i++ {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "v%d", i)
		syms = append(syms, Symbol{Name: fmt.Sprintf("v%d", i), Kind: "GoVar", Line: 4})
	}
	b.WriteString(" = 1\r\n")
	src := []byte(b.String())
	var scanned int
	docSpanScanned = func(n int) { scanned += n }
	defer func() { docSpanScanned = nil }()
	res := Result{Symbols: syms}
	res.bindGoDocs(src)
	if limit := 2 * commentLen; scanned > limit {
		t.Errorf("%d bytes read for one shared %d-byte comment, want at most %d", scanned, commentLen, limit)
	}
	for i, s := range res.Symbols {
		if s.DocLine != 3 || s.DocEndLine != 3 {
			t.Fatalf("symbol %d: doc %d-%d, want 3-3", i, s.DocLine, s.DocEndLine)
		}
	}
}
