//go:build fathom_engineprobe

package lang

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

const lx53bErrorQuery = "[(ERROR) (MISSING)] @error"

// LX-53b N-D2b through the reader: a failed error query makes the read
// incomplete with the door's reason, keeps the symbols, binds no doc span and
// keeps no count. Engine probe test build (-tags fathom_engineprobe).
func TestReaderSyntaxQueryFailureIsIncomplete(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for path, src := range map[string]string{
		"doc.ts":     "/** Doc. */\nexport function f(a: number): number { return a + 1 }\n",
		"bad.ts":     "/** Doc. */\nexport function f() {}\nexport const broken: = ;\n",
		"doc.js":     "/** Doc. */\nfunction f(a) { return a + 1 }\n",
		"Dockerfile": "FROM alpine AS base\nRUN true\n",
		"mod.py":     "def f():\n    \"\"\"Doc.\"\"\"\n    return 1\n",
	} {
		t.Run(path, func(t *testing.T) {
			clean, err := r.Extract(context.Background(), File{Path: path, Src: []byte(src)})
			if err != nil || clean.Incomplete {
				t.Fatalf("read: %v %+v", err, clean.Notes)
			}
			restore := tsengine.SetQueryRunHook(func(q string) error {
				if q == lx53bErrorQuery {
					return errors.New("injected error-query fault")
				}
				return nil
			})
			defer restore()
			got, err := r.Extract(context.Background(), File{Path: path, Src: []byte(src)})
			if err != nil {
				t.Fatal(err)
			}
			if !got.Incomplete || !slices.Contains(got.Notes, "incomplete: syntax-query-failed") {
				t.Fatalf("a failed error query read complete: %+v", got.Notes)
			}
			if got.SyntaxErrorCount != 0 || got.SyntaxErrors != nil {
				t.Fatalf("a failed error query kept syntax: %d %v", got.SyntaxErrorCount, got.SyntaxErrors)
			}
			if len(got.Symbols) != len(clean.Symbols) {
				t.Fatalf("symbols %d, want %d", len(got.Symbols), len(clean.Symbols))
			}
			for i, s := range got.Symbols {
				if s.Name != clean.Symbols[i].Name || s.DocLine != 0 {
					t.Fatalf("symbol %d: %+v, clean %+v", i, s, clean.Symbols[i])
				}
			}
		})
	}
}

// N-B1a through the reader: one run of the error query for every TypeScript,
// TSX and JavaScript file.
func TestReaderRunsErrorQueryOnce(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for path, src := range map[string]string{
		"clean.ts": "export function f(a: number): number { return a + 1 }\n",
		"bad.ts":   "export const broken: = ;\n",
		"v.tsx":    "export const V = () => <div>{1}</div>;\n",
		"clean.js": "function f(a) { return a + 1 }\n",
		"m.mjs":    "export function m() {}\n",
	} {
		var runs int
		restore := tsengine.SetQueryRunHook(func(q string) error {
			if q == lx53bErrorQuery {
				runs++
			}
			return nil
		})
		_, err := r.Extract(context.Background(), File{Path: path, Src: []byte(src)})
		restore()
		if err != nil || runs != 1 {
			t.Errorf("%s: %d runs of the error query (%v), want 1", path, runs, err)
		}
	}
}
