package extractor

import (
	"fmt"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// DoorWant says which door-only outputs an extraction computes. Every field
// is one switch: a step runs only when its own flag is set, never because a
// DoorOut exists (F52-R2), so asking for one output cannot change another's
// handling. The product path passes no DoorOut at all.
type DoorWant struct {
	CallLines    bool
	Fingerprints bool
	DocSpans     bool
	// Syntax asks for the file's syntax positions from the parse that read it.
	Syntax bool
	// Visibility asks for each node's declared visibility mark (LP2-40).
	Visibility bool
	// Tokens asks that the fingerprints of a dialect with a token reader come
	// from it (LP2-209). Only delta and review ask.
	Tokens bool
}

// DoorOut is the standalone door's side channel (F15-R3): one struct for every
// door-only output, each slice indexed like the returned nodes. A nil *DoorOut
// is the product path, which computes none of it and runs no query for it.
type DoorOut struct {
	Want         DoorWant
	CallLines    []CallLines
	Fingerprints []NodeFingerprint
	DocSpans     []DocSpan
	// Syntax is filled only by a reader that keeps a live parse (a tree-sitter
	// dialect); the zero report means no syntax check completed.
	Syntax SyntaxReport
	// Visibility marks are "public", "private", "unknown:<reason>" or ""
	// for a node that declares no name of its own (an import, a package).
	Visibility []string
	// Unlisted says why a name the file declares is in no node, when the rest of the file was read.
	Unlisted []string
}

func (o *DoorOut) wantsCallLines() bool    { return o != nil && o.Want.CallLines }
func (o *DoorOut) wantsFingerprints() bool { return o != nil && o.Want.Fingerprints }
func (o *DoorOut) wantsDocSpans() bool     { return o != nil && o.Want.DocSpans }
func (o *DoorOut) wantsVisibility() bool   { return o != nil && o.Want.Visibility }

// aligned reports the first wanted sidecar whose length is not the node count:
// a shifted index would bind one symbol's fact to another's.
func (o *DoorOut) aligned(nodes int) error {
	if o.wantsCallLines() && len(o.CallLines) != nodes {
		return fmt.Errorf("call-line sidecar has %d entries for %d nodes", len(o.CallLines), nodes)
	}
	if o.wantsFingerprints() && len(o.Fingerprints) != nodes {
		return fmt.Errorf("fingerprint sidecar has %d entries for %d nodes", len(o.Fingerprints), nodes)
	}
	if o.wantsVisibility() && len(o.Visibility) != nodes {
		return fmt.Errorf("visibility sidecar has %d entries for %d nodes", len(o.Visibility), nodes)
	}
	if o.wantsDocSpans() && len(o.DocSpans) != nodes {
		return fmt.Errorf("doc-span sidecar has %d entries for %d nodes", len(o.DocSpans), nodes)
	}
	return nil
}

// DoorExtractor is the standalone door's one read: the nodes and the
// door-only outputs want asks for, with the extractor's one-line reason it
// could not fully read the file ("" when it did).
type DoorExtractor interface {
	ExtractDoor(service, relPath string, src []byte, want DoorWant) ([]core.SymbolNode, DoorOut, string, error)
}

// extractDoor reads through e's door when it has one, else through the older
// call-line door, a reporting read, or Extract, in that order.
func extractDoor(e Extractor, service, relPath string, src []byte, want DoorWant) ([]core.SymbolNode, DoorOut, string, error) {
	if d, ok := e.(DoorExtractor); ok {
		return d.ExtractDoor(service, relPath, src, want)
	}
	out := DoorOut{}
	if want.CallLines {
		nodes, lines, why, err := extractCallLines(e, service, relPath, src)
		out.CallLines = lines
		out.Want = DoorWant{CallLines: lines != nil} // report only what was computed
		return nodes, out, why, err
	}
	if reporting, ok := e.(ReportingExtractor); ok {
		nodes, why, err := reporting.ExtractReport(service, relPath, src)
		return nodes, out, why, err
	}
	nodes, err := e.Extract(service, relPath, src)
	return nodes, out, "", err
}
