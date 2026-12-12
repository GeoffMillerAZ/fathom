package tsengine

import (
	"encoding/binary"
	"errors"
)

// The private tree-sitter layout RootErrorFlag reads (LX-3c, N3c-D2.1): core
// v0.26.11 built for wasm32, lib/src/tree.h (TSTree.root is the first field)
// and lib/src/subtree.h (SubtreeHeapData). The four values sit together on
// purpose: TestRootErrorLayout fails when the lock's core differs from
// rootErrorCoreTag and rootErrorCoreCommit, so a core re-pin cannot pass
// without someone re-deriving the offsets (grammars/PROVENANCE.md).
const (
	rootErrorCoreTag    = "v0.26.11"
	rootErrorCoreCommit = "64402de2857cc197ecc4ca3bc144ea91fda7e72e"
	subtreeErrorCost    = 32 // SubtreeHeapData.error_cost, a uint32
	subtreeFlags2       = 45 // bit 0 depends_on_column, bit 1 is_missing, bit 2 is_keyword
	subtreeMissingBit   = 1 << 1
)

// errParserClosed is RootErrorFlag's error on a closed parser.
var errParserClosed = errors.New("tsengine: RootErrorFlag: parser closed")

// RootErrorFlag reports whether the tree's root holds an error, read from
// guest memory with no guest call: the root Subtree word at TSTree.root, then
// for a heap root its error cost and its is_missing bit. flagged false means
// the error cost summed to the root is zero, so no ERROR and no MISSING node
// is in the tree and the error query has no capture. An inline root, a closed
// parser and a failed read all report flagged, the last two with the error.
//
// Valid only for a parser made from a lock row at the pinned core: the
// offsets are private to tree-sitter v0.26.11, and TestRootErrorLayout binds
// them to every blob of the lock.
func (t *Tree) RootErrorFlag() (flagged bool, err error) {
	probeCall(t.p, "RootErrorFlag")
	flagged, err = t.rootErrorFlag()
	return probeRootErrorFlag(flagged, err), err
}

func (t *Tree) rootErrorFlag() (bool, error) {
	if t.p.closed.Load() {
		return true, errParserClosed
	}
	word, err := t.p.readBytes(t.treePtr, 4)
	if err != nil {
		return true, err
	}
	if word[0]&1 == 1 {
		return true, nil
	}
	h, err := t.p.readBytes(binary.LittleEndian.Uint32(word), subtreeFlags2+1)
	if err != nil {
		return true, err
	}
	// The is_missing bit is a belt: by the lane's reading a root is never
	// MISSING, so no fixture binds this offset. It can only add flags.
	return binary.LittleEndian.Uint32(h[subtreeErrorCost:]) != 0 || h[subtreeFlags2]&subtreeMissingBit != 0, nil
}
