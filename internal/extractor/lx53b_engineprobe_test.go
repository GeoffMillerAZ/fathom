//go:build fathom_engineprobe

package extractor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// The LX-53b step 1 door tests read the engine through the engine probe test
// build (go test -tags fathom_engineprobe).

var lx53bFull = DoorWant{CallLines: true, Fingerprints: true, DocSpans: true, Syntax: true}

// countErrorRuns counts every run of a query compiled from the error query's
// text while it is installed (N-B1a).
func countErrorRuns(t *testing.T) *atomic.Int64 {
	t.Helper()
	var n atomic.Int64
	t.Cleanup(tsengine.SetQueryRunHook(func(src string) error {
		if src == tsErrorQuery {
			n.Add(1)
		}
		return nil
	}))
	return &n
}

// failErrorQuery makes every run of the error query fail, as a failed run of
// the engine would.
func failErrorQuery(t *testing.T) {
	t.Helper()
	t.Cleanup(tsengine.SetQueryRunHook(func(src string) error {
		if src == tsErrorQuery {
			return errors.New("injected error-query fault")
		}
		return nil
	}))
}

// countDiscardedUse counts guest calls on a parser whose lease was discarded.
func countDiscardedUse(t *testing.T) *atomic.Int64 {
	t.Helper()
	var n atomic.Int64
	t.Cleanup(tsengine.SetDiscardedUse(func(string) { n.Add(1) }))
	return &n
}

// forceRootFlag makes every RootErrorFlag read set while it is installed
// (LX-3c N3c-D2.3), so a clean file runs the error query as on the base.
func forceRootFlag(t *testing.T) {
	t.Helper()
	t.Cleanup(tsengine.SetRootErrorFlagHook(func(bool, error) bool { return true }))
}

// oneErrorRun is the N-B1a bar for one whole-file read of TypeScript, TSX or
// JavaScript whose root error flag is set.
func oneErrorRun(runs int64) error {
	if runs != 1 {
		return fmt.Errorf("%d runs of the error query, want 1", runs)
	}
	return nil
}

// errorRuns is N-B1a in the form LX-3c gives it: zero runs of the error query
// on a file whose root error flag is clear, exactly one on a file whose flag
// is set, never two.
func errorRuns(runs int64, flagged bool) error {
	if !flagged {
		if runs != 0 {
			return fmt.Errorf("%d runs of the error query on a clear flag, want 0", runs)
		}
		return nil
	}
	return oneErrorRun(runs)
}

// faultGraded is the N-D2b bar for a read whose error query failed.
func faultGraded(why string, discardedUse int64) error {
	switch {
	case why != tsSyntaxQueryFailed:
		return fmt.Errorf("a failed error query reads %q, want %q", why, tsSyntaxQueryFailed)
	case discardedUse != 0:
		return fmt.Errorf("%d guest calls on the parser after its lease was discarded", discardedUse)
	}
	return nil
}

func lx53bExtractor(t *testing.T, dialect string) *TSExtractor {
	t.Helper()
	e, err := NewTSExtractor(dialect)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	return e
}

// lx53bBroken are the files of lx53bFiles with a syntax error, one or more per
// dialect (TypeScript, TSX, JavaScript): their root error flag is set.
var lx53bBroken = map[string]bool{"bad.ts": true, "bad.tsx": true, "bad.js": true}

// lx3cHiddenMissing is a file whose tree holds a hidden MISSING terminal, so
// its root error flag is set and the error query matches nothing (N3c-D2.4),
// from a dialect with no pre-parse step. It is the text of
// pkg/lang/deps/testdata/needs/fixture/lib/e/e.go read as Kotlin, one of the
// inputs the LX-3c sizing probe listed outside C#.
var lx3cHiddenMissing = struct{ dialect, path, src string }{"kotlin", "e.kt",
	"// Package e is reached by a linkname line.\npackage e\n\n// E is the linkname target.\nfunc E() int { return 3 }\n"}

var lx53bFiles = []struct{ dialect, path, src string }{
	{"typescript", "clean.ts", "/** Doc. */\nexport function f(a: number): number { return a + 1 }\nexport class C { m() { return 1 } }\n"},
	{"typescript", "bad.ts", "export const broken: = ;\nexport function g() {}\n"},
	{"typescript", "mod.mts", "export const m = 1;\n"},
	{"typescript", "mod.cts", "export const c = 1;\n"},
	{"typescript", "types.d.ts", "export declare function d(): void;\n"},
	{"typescript", "cr.ts", "export const a = 1;\rexport const b = 2;\n"},
	{"typescript", "view.tsx", "export const V = () => <div>{1}</div>;\n"},
	{"typescript", "bad.tsx", "export const A = () => <div>{</div>;\n"},
	{"javascript", "clean.js", "/** Doc. */\nfunction f(a) { return a + 1 }\nclass C { m() { return 1 } }\n"},
	{"javascript", "bad.js", "const x = ;\nfunction g() {}\n"},
	{"javascript", "mod.cjs", "module.exports = function c() {}\n"},
	{"javascript", "mod.mjs", "export function m() {}\n"},
	{"javascript", "bom.js", "\uFEFFfunction b() {}\n"},
	{"javascript", "view.jsx", "export const V = () => <div>{1}</div>;\n"},
}

// N-D2a, N-B1a as LX-3c gives it: a whole-file read of TypeScript, TSX or
// JavaScript runs the error query never on a clean file (its root error flag
// is clear) and once on a broken one, whether the door is asked for
// fingerprints, the syntax report or both. A hidden MISSING terminal sets the
// flag with nothing for the query to match: the query runs once.
func TestDoorRunsErrorQueryOnce(t *testing.T) {
	for _, want := range []DoorWant{lx53bFull, {Fingerprints: true}, {Syntax: true}} {
		for _, f := range lx53bFiles {
			t.Run(fmt.Sprintf("%s/%+v", f.path, want), func(t *testing.T) {
				e := lx53bExtractor(t, f.dialect)
				runs := countErrorRuns(t)
				if _, _, why, err := e.ExtractDoor("svc", f.path, []byte(f.src), want); err != nil || why != "" {
					t.Fatalf("read: %q %v", why, err)
				}
				// Asked for fingerprints alone, a file the fingerprint guard does not
				// reach (E5) runs no error query, as on the baseline.
				if want == (DoorWant{Fingerprints: true}) && runs.Load() == 0 {
					return
				}
				if err := errorRuns(runs.Load(), lx53bBroken[f.path]); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
	t.Run("hidden-missing", func(t *testing.T) {
		f := lx3cHiddenMissing
		e := lx53bExtractor(t, f.dialect)
		runs := countErrorRuns(t)
		_, out, why, err := e.ExtractDoor("svc", f.path, []byte(f.src), lx53bFull)
		if err != nil || why != "" {
			t.Fatalf("read: %q %v", why, err)
		}
		if out.Syntax.Count != 0 {
			t.Fatalf("the error query matched %d, the case is a hidden MISSING with no match", out.Syntax.Count)
		}
		if err := errorRuns(runs.Load(), true); err != nil {
			t.Fatal(err)
		}
	})
}

// N-B6 control: a .ts read with a second run of the error query, made straight
// at the engine and not through tsSyntax or tsErrorCount, fails the bar.
func TestDoorOneRunControlFailsOnASecondRun(t *testing.T) {
	e := lx53bExtractor(t, "typescript")
	runs := countErrorRuns(t)
	src := []byte("export const broken: = ;\n")
	if _, _, _, err := e.ExtractDoor("svc", "bad.ts", src, lx53bFull); err != nil {
		t.Fatal(err)
	}
	p, err := tsengine.NewParser(context.Background(), "typescript", "tree_sitter_typescript")
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	q, err := p.CompileQuery(tsErrorQuery)
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	tree, err := p.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	defer tree.Close()
	if _, err := q.Run(tree); err != nil {
		t.Fatal(err)
	}
	if oneErrorRun(runs.Load()) == nil {
		t.Fatalf("the one-run bar passed a read with %d runs", runs.Load())
	}
}

// N-D2a, N-D2b: when the error query fails on a whole-file read, the read is
// incomplete with reason syntax-query-failed and keeps the symbols it read.
// TypeScript and JavaScript have no fingerprints. The parser is used for
// nothing after the failure. This holds for every tree-sitter dialect.
func TestDoorSyntaxQueryFailureIsIncomplete(t *testing.T) {
	files := append(slices.Clone(lx53bFiles),
		struct{ dialect, path, src string }{"python", "mod.py", "def f():\n    return 1\n"},
		struct{ dialect, path, src string }{"dockerfile", "Dockerfile", "FROM alpine AS base\nRUN true\n"},
	)
	for _, f := range files {
		t.Run(f.path, func(t *testing.T) {
			e := lx53bExtractor(t, f.dialect)
			clean, _, why, err := e.ExtractDoor("svc", f.path, []byte(f.src), lx53bFull)
			if err != nil || why != "" {
				t.Fatalf("read: %q %v", why, err)
			}
			failErrorQuery(t)
			forceRootFlag(t)
			used := countDiscardedUse(t)
			faults := e.EngineFaults()
			nodes, out, why, err := e.ExtractDoor("svc", f.path, []byte(f.src), lx53bFull)
			if err != nil {
				t.Fatal(err)
			}
			if err := faultGraded(why, used.Load()); err != nil {
				t.Fatal(err)
			}
			if !sameSymbols(nodes, clean) {
				t.Fatalf("the failed read lost symbols: %v, want %v", nodes, clean)
			}
			if out.Syntax.Positions != nil || out.Syntax.Count != 0 {
				t.Fatalf("a failed syntax run reported %+v", out.Syntax)
			}
			if e.EngineFaults() != faults+1 {
				t.Fatalf("engine faults %d, want %d", e.EngineFaults(), faults+1)
			}
			if f.dialect == "typescript" || f.dialect == "javascript" {
				for i, fp := range out.Fingerprints {
					if fp != (NodeFingerprint{Withheld: WithheldNoExactNode}) {
						t.Fatalf("symbol %d has a fingerprint after a failed error query: %+v", i, fp)
					}
				}
			}
			// The next read leases afresh and reads in full.
			restore := tsengine.SetQueryRunHook(nil)
			defer restore()
			again, _, why, err := e.ExtractDoor("svc", f.path, []byte(f.src), lx53bFull)
			if err != nil || why != "" || !sameSymbols(again, clean) {
				t.Fatalf("the read after a fault: %q %v", why, err)
			}
		})
	}
	// LX-3c: with no hook, a clean file never reaches the failing query. It
	// reads complete and clean, and no fault is noted.
	t.Run("clean-flag-skips-the-failing-query", func(t *testing.T) {
		f := lx53bFiles[0]
		e := lx53bExtractor(t, f.dialect)
		clean, _, _, err := e.ExtractDoor("svc", f.path, []byte(f.src), lx53bFull)
		if err != nil {
			t.Fatal(err)
		}
		failErrorQuery(t)
		nodes, out, why, err := e.ExtractDoor("svc", f.path, []byte(f.src), lx53bFull)
		if err != nil || why != "" || e.EngineFaults() != 0 {
			t.Fatalf("why %q, err %v, faults %d", why, err, e.EngineFaults())
		}
		if !sameSymbols(nodes, clean) || out.Syntax.Count != 0 || out.Syntax.Positions == nil || len(out.Syntax.Positions) != 0 {
			t.Fatalf("symbols %v, syntax %+v, want the clean read and a clean report", nodes, out.Syntax)
		}
	})
}

// N-D2a: a door asked for fingerprints and not for the syntax report notes
// the fault of a failed run and has no fingerprints; the read is not made
// incomplete, since no syntax report was asked for.
func TestDoorFingerprintsOnlyFailedRun(t *testing.T) {
	src := []byte(lx53bFiles[0].src)
	t.Run("flag-forced", func(t *testing.T) {
		e := lx53bExtractor(t, "typescript")
		failErrorQuery(t)
		forceRootFlag(t)
		used := countDiscardedUse(t)
		_, out, why, err := e.ExtractDoor("svc", "clean.ts", src, DoorWant{Fingerprints: true})
		if err != nil || why != "" || used.Load() != 0 || e.EngineFaults() != 1 {
			t.Fatalf("why %q, err %v, discarded use %d, faults %d", why, err, used.Load(), e.EngineFaults())
		}
		for i, fp := range out.Fingerprints {
			if fp != (NodeFingerprint{Withheld: WithheldNoExactNode}) {
				t.Fatalf("symbol %d has a fingerprint after a failed error query: %+v", i, fp)
			}
		}
	})
	// LX-3c: with no hook, the clean file never reaches the failing query: no
	// fault, and its fingerprints are those of a read with no failure installed.
	t.Run("clean-flag-skips-the-failing-query", func(t *testing.T) {
		e := lx53bExtractor(t, "typescript")
		_, want, _, err := e.ExtractDoor("svc", "clean.ts", src, DoorWant{Fingerprints: true})
		if err != nil {
			t.Fatal(err)
		}
		failErrorQuery(t)
		_, out, why, err := e.ExtractDoor("svc", "clean.ts", src, DoorWant{Fingerprints: true})
		if err != nil || why != "" || e.EngineFaults() != 0 {
			t.Fatalf("why %q, err %v, faults %d", why, err, e.EngineFaults())
		}
		// Node points at the read's own node snapshot; every other field is
		// the fingerprint.
		noNode := func(fps []NodeFingerprint) []NodeFingerprint {
			fps = slices.Clone(fps)
			for i := range fps {
				fps[i].Node = nil
			}
			return fps
		}
		if len(want.Fingerprints) == 0 || !slices.Equal(noNode(out.Fingerprints), noNode(want.Fingerprints)) {
			t.Fatalf("fingerprints %+v, want %+v", out.Fingerprints, want.Fingerprints)
		}
	})
}

// N-B6 controls: the fault bar fails a read whose error query failed and that
// is not incomplete, and the probe sees a parser used after its lease was
// discarded.
func TestDoorFaultControls(t *testing.T) {
	if faultGraded("", 0) == nil {
		t.Fatal("the fault bar passed a complete read")
	}
	if faultGraded(tsSyntaxQueryFailed, 1) == nil {
		t.Fatal("the fault bar passed a parser used after the failure")
	}
	used := countDiscardedUse(t)
	l, err := tsengine.AcquireParser(context.Background(), "lx53b-control", "typescript", "tree_sitter_typescript")
	if err != nil {
		t.Fatal(err)
	}
	p := l.Parser()
	l.Discard()
	if _, err := p.Parse([]byte("let a = 1\n")); err == nil {
		t.Fatal("a discarded parser parsed")
	}
	if used.Load() == 0 {
		t.Fatal("the probe missed a parser used after its lease was discarded")
	}
}

func sameSymbols(a, b []core.SymbolNode) bool {
	return slices.EqualFunc(a, b, func(x, y core.SymbolNode) bool {
		return x.Name == y.Name && x.Kind == y.Kind && x.Line == y.Line && x.EndLine == y.EndLine
	})
}
