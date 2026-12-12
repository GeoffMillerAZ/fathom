package tsengine

// LX-3c N3c-D4, the layout control of RootErrorFlag, as ruling F185 reads it.

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/tetratelabs/wazero/api"
)

// rootPaddingZero is the closed list of F185-R3, by entry point name: the
// entry points whose grammar takes every leading byte into the tree, so no
// recorded leading shape gives the root a padding above zero. A listed entry
// point must read padding exactly zero, and one off the list must read it
// above zero, so the list holds against the fixtures and a grammar re-pin.
// The list does not grow without a ruling.
var rootPaddingZero = map[string]bool{
	"tree_sitter_commonlisp": true,
	"tree_sitter_r":          true,
	"tree_sitter_helm":       true,
	"tree_sitter_jinja":      true,
}

// rootHiddenMissing is the N3c-D4 d fixture: an input whose tree holds a
// hidden MISSING terminal, which the error query cannot capture. It is one of
// the 20 csharp cases of the LX-3 corpus, copied verbatim (MIT); its source,
// commit and licence are in testdata/rooterror/csharp/PROVENANCE.md.
var rootHiddenMissing = [3]string{"csharp", "tree_sitter_c_sharp", "hidden-missing"}

// rootLayout is what one parse reads from the root: the heap words of the two
// lengths (padding at +4, size at +16, each a byte count, a row and a column),
// the node's start and end, its end row from ts_node_end_point, and whether
// TSNode.id is TSTree.root and the symbol at +40 names the node's type. It
// reads heap bytes 0 to 41 only.
type rootLayout struct {
	padBytes, padRow, sizeBytes, sizeRow uint32
	start, end, endRow                   uint32
	idIsTreeRoot, symbolNamesType        bool
}

func readRootLayout(t *testing.T, p *Parser, tree *Tree) rootLayout {
	t.Helper()
	word, err := p.readBytes(tree.treePtr, 4)
	if err != nil {
		t.Fatal(err)
	}
	if word[0]&1 == 1 {
		t.Fatal("inline root: the layout canaries need a heap root")
	}
	h, err := p.readBytes(binary.LittleEndian.Uint32(word), 42)
	if err != nil {
		t.Fatal(err)
	}
	rp, n, err := tree.rootPtr()
	if err != nil {
		t.Fatal(err)
	}
	defer p.free(rp)
	nb, err := p.readBytes(rp, nodeSize)
	if err != nil {
		t.Fatal(err)
	}
	l := rootLayout{
		padBytes:     binary.LittleEndian.Uint32(h[4:]),
		padRow:       binary.LittleEndian.Uint32(h[8:]),
		sizeBytes:    binary.LittleEndian.Uint32(h[16:]),
		sizeRow:      binary.LittleEndian.Uint32(h[20:]),
		start:        n.StartByte,
		end:          n.EndByte,
		idIsTreeRoot: binary.LittleEndian.Uint32(nb[16:20]) == tree.treePtr,
	}
	l.endRow = rootEndRow(t, p, rp)
	typ, err := p.call("ts_node_type", uint64(rp))
	if err != nil {
		t.Fatal(err)
	}
	symbolName := p.mod.ExportedFunction("ts_language_symbol_name")
	if symbolName == nil {
		t.Fatal("the blob does not export ts_language_symbol_name")
	}
	name, err := symbolName.Call(p.ctx, uint64(p.langPtr), uint64(binary.LittleEndian.Uint16(h[40:])))
	if err != nil {
		t.Fatal(err)
	}
	l.symbolNamesType = uint32(typ[0]) == uint32(name[0]) && typ[0] != 0
	return l
}

// rootEndRow calls ts_node_end_point on the root node at rp. Under the wasm32
// C ABI the TSPoint result comes back through a pointer passed first, and the
// TSNode argument is passed by pointer.
func rootEndRow(t *testing.T, p *Parser, rp uint32) uint32 {
	t.Helper()
	fn := p.mod.ExportedFunction("ts_node_end_point")
	if fn == nil {
		t.Fatal("the blob does not export ts_node_end_point")
	}
	if d := fn.Definition(); len(d.ParamTypes()) != 2 || len(d.ResultTypes()) != 0 ||
		d.ParamTypes()[0] != api.ValueTypeI32 || d.ParamTypes()[1] != api.ValueTypeI32 {
		t.Fatalf("ts_node_end_point has params %v and results %v, want (i32 result pointer, i32 node pointer) and none", d.ParamTypes(), d.ResultTypes())
	}
	sret, err := p.malloc(8)
	if err != nil {
		t.Fatal(err)
	}
	defer p.free(sret)
	if _, err := fn.Call(p.ctx, uint64(sret), uint64(rp)); err != nil {
		t.Fatal(err)
	}
	b, err := p.readBytes(sret, 8)
	if err != nil {
		t.Fatal(err)
	}
	return binary.LittleEndian.Uint32(b[0:4])
}

func rootErrorFixture(t *testing.T, blob, entry, kind string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "rooterror", blob, entry+"."+kind))
	if err != nil {
		t.Fatalf("no %s fixture for %s/%s: %v", kind, blob, entry, err)
	}
	return b
}

func lineCount(b []byte) int {
	return len(bytes.Split(bytes.TrimSuffix(b, []byte("\n")), []byte("\n")))
}

// checkRootLayout asserts the structural canaries of N3c-D4 b on one parse and
// the row canary of F185-R3: the row word at +8 plus the row word at +20 is
// the row of ts_node_end_point, and the row word at +20 is above zero.
func checkRootLayout(t *testing.T, what string, l rootLayout) {
	t.Helper()
	switch {
	case !l.idIsTreeRoot:
		t.Errorf("%s: TSNode.id is not TSTree.root", what)
	case l.padBytes != l.start:
		t.Errorf("%s: padding at +4 is %d, the root starts at %d", what, l.padBytes, l.start)
	case l.padBytes+l.sizeBytes != l.end:
		t.Errorf("%s: padding %d plus size %d is not the end byte %d", what, l.padBytes, l.sizeBytes, l.end)
	case !l.symbolNamesType:
		t.Errorf("%s: the symbol at +40 does not name the root's type", what)
	case l.padRow+l.sizeRow != l.endRow:
		t.Errorf("%s: row %d at +8 plus row %d at +20 is not the end row %d", what, l.padRow, l.sizeRow, l.endRow)
	case l.sizeRow == 0:
		t.Errorf("%s: the row at +20 is 0, the row canary is empty", what)
	}
}

// rootPaddingProblem holds the clean fixture's padding to the list of
// F185-R3. It returns "" when the padding agrees with the list.
func rootPaddingProblem(entry string, padding uint32, list map[string]bool) string {
	switch {
	case list[entry] && padding != 0:
		return fmt.Sprintf("%s is on the list of F185-R3 and reads root padding %d: a shape gives padding, which comes to the architect", entry, padding)
	case !list[entry] && padding == 0:
		return fmt.Sprintf("%s: the clean fixture's root padding is 0; it must begin with bytes that give the root a padding (F185-R2)", entry)
	}
	return ""
}

// TestRootErrorLayout binds the private layout RootErrorFlag reads to the
// runtime of every blob (N3c-D4 as ruling F185 reads it). (a) The lock's core
// is the one the offsets were read from. (b, c) For every lock row and every
// entry point, from committed fixtures: the clean fixture is at least 300
// bytes and five lines, its root padding is above zero (exactly zero on the
// list of F185-R3), and on the clean and the error fixture the structural
// canaries and the row canary hold; the clean fixture reads flag clear and no
// error-query match, the error fixture flag set and a match. A missing fixture
// fails. (d) The hidden-MISSING fixture reads flag set with no match. (e) A
// closed parser reads flagged with an error.
func TestRootErrorLayout(t *testing.T) {
	lock, err := LoadGrammarLock()
	if err != nil {
		t.Fatal(err)
	}
	if lock.Core.Tag != rootErrorCoreTag || lock.Core.Commit != rootErrorCoreCommit {
		t.Fatalf("the lock's core is %s %s, RootErrorFlag's offsets were read from %s %s: re-derive them from lib/src/subtree.h before re-pinning",
			lock.Core.Tag, lock.Core.Commit, rootErrorCoreTag, rootErrorCoreCommit)
	}
	ctx := context.Background()
	for _, row := range lock.Grammars {
		for _, entry := range row.EntryPoints {
			t.Run(entry, func(t *testing.T) {
				clean := rootErrorFixture(t, row.Blob, entry, "clean")
				broken := rootErrorFixture(t, row.Blob, entry, "error")
				if len(clean) < 300 || lineCount(clean) < 5 {
					t.Errorf("clean fixture: %d bytes and %d lines, want at least 300 and 5", len(clean), lineCount(clean))
				}
				p, err := NewParser(ctx, row.Blob, entry)
				if err != nil {
					t.Fatal(err)
				}
				defer p.Close()
				q, err := p.CompileQuery("[(ERROR) (MISSING)] @error")
				if err != nil {
					t.Fatal(err)
				}
				defer q.Close()
				for _, c := range []struct {
					kind string
					src  []byte
				}{{"clean", clean}, {"error", broken}} {
					tree, err := p.Parse(c.src)
					if err != nil {
						t.Fatal(err)
					}
					l := readRootLayout(t, p, tree)
					flagged, ferr := tree.RootErrorFlag()
					ms, err := q.Run(tree)
					tree.Close()
					if err != nil {
						t.Fatal(err)
					}
					if ferr != nil {
						t.Fatalf("%s fixture: RootErrorFlag: %v", c.kind, ferr)
					}
					checkRootLayout(t, c.kind, l)
					t.Logf("%s: padding %d (row %d), size %d (row %d), end %d (row %d), flag %v, error matches %d",
						c.kind, l.padBytes, l.padRow, l.sizeBytes, l.sizeRow, l.end, l.endRow, flagged, len(ms))
					switch {
					case !flagged && len(ms) != 0:
						t.Errorf("%s fixture: flag clear while the error query matches %d", c.kind, len(ms))
					case c.kind == "clean" && (flagged || len(ms) != 0):
						t.Errorf("clean fixture: flag %v and %d error matches, want clear and 0", flagged, len(ms))
					case c.kind == "error" && (!flagged || len(ms) == 0):
						t.Errorf("error fixture: flag %v and %d error matches, want set and above 0", flagged, len(ms))
					}
					if c.kind == "clean" {
						if problem := rootPaddingProblem(entry, l.padBytes, rootPaddingZero); problem != "" {
							t.Error(problem)
						}
					}
				}
			})
		}
	}
	t.Run("hidden-missing", func(t *testing.T) {
		blob, entry, kind := rootHiddenMissing[0], rootHiddenMissing[1], rootHiddenMissing[2]
		src := rootErrorFixture(t, blob, entry, kind)
		p, err := NewParser(ctx, blob, entry)
		if err != nil {
			t.Fatal(err)
		}
		defer p.Close()
		q, err := p.CompileQuery("[(ERROR) (MISSING)] @error")
		if err != nil {
			t.Fatal(err)
		}
		defer q.Close()
		tree, err := p.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		defer tree.Close()
		checkRootLayout(t, kind, readRootLayout(t, p, tree))
		flagged, ferr := tree.RootErrorFlag()
		ms, err := q.Run(tree)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("hidden-missing: flag %v (err %v), error matches %d", flagged, ferr, len(ms))
		if ferr != nil || !flagged || len(ms) != 0 {
			t.Errorf("hidden-missing fixture: flag %v (err %v) and %d error matches, want set, no error and 0", flagged, ferr, len(ms))
		}
	})
	t.Run("closed-parser", func(t *testing.T) {
		p, err := NewParser(ctx, "python", "tree_sitter_python")
		if err != nil {
			t.Fatal(err)
		}
		tree, err := p.Parse([]byte("x = 1\n"))
		if err != nil {
			t.Fatal(err)
		}
		p.Close()
		flagged, ferr := tree.RootErrorFlag()
		tree.Close()
		if !flagged || ferr == nil {
			t.Errorf("closed parser: flag %v, err %v, want flagged with an error", flagged, ferr)
		}
	})
}

// TestRootPaddingListBites is the list's own control (F185-R3): an entry
// point off the list reading padding zero fails, and a listed one reading
// above zero fails.
func TestRootPaddingListBites(t *testing.T) {
	for _, c := range []struct {
		entry   string
		padding uint32
		fails   bool
	}{
		{"tree_sitter_go_off_list", 0, true},
		{"tree_sitter_go_off_list", 1, false},
		{"tree_sitter_commonlisp", 1, true},
		{"tree_sitter_commonlisp", 0, false},
	} {
		if failed := rootPaddingProblem(c.entry, c.padding, rootPaddingZero) != ""; failed != c.fails {
			t.Errorf("%s at padding %d: failed=%v, want %v", c.entry, c.padding, failed, c.fails)
		}
	}
}
