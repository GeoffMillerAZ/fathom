//go:build fathom_engineprobe

package lang

import (
	"context"
	"errors"
	"slices"
	"strings"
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
			// LX-3c: the root error flag is forced set, so a clean file reaches
			// the failing query as on the base.
			defer tsengine.SetRootErrorFlagHook(func(bool, error) bool { return true })()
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
	// LX-3c: with no hook, a clean file with the failure installed never
	// reaches the query, and reads complete and clean.
	t.Run("clean-flag-skips-the-failing-query", func(t *testing.T) {
		src := []byte("/** Doc. */\nexport function f(a: number): number { return a + 1 }\n")
		clean, err := r.Extract(context.Background(), File{Path: "doc.ts", Src: src})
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
		got, err := r.Extract(context.Background(), File{Path: "doc.ts", Src: src})
		if err != nil || got.Incomplete || got.SyntaxErrorCount != 0 || len(got.Symbols) != len(clean.Symbols) {
			t.Fatalf("err %v, incomplete %v %+v, syntax %d, symbols %d of %d", err, got.Incomplete, got.Notes, got.SyntaxErrorCount, len(got.Symbols), len(clean.Symbols))
		}
	})
}

// N-B1a through the reader, as LX-3c gives it: no run of the error query on a
// clean TypeScript, TSX or JavaScript file (its root error flag is clear), one
// on a broken one, never two.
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
		"bad.tsx":  "export const A = () => <div>{</div>;\n",
		"clean.js": "function f(a) { return a + 1 }\n",
		"m.mjs":    "export function m() {}\n",
		"bad.js":   "const x = ;\n",
	} {
		want := 0
		if strings.HasPrefix(path, "bad.") {
			want = 1
		}
		var runs int
		restore := tsengine.SetQueryRunHook(func(q string) error {
			if q == lx53bErrorQuery {
				runs++
			}
			return nil
		})
		_, err := r.Extract(context.Background(), File{Path: path, Src: []byte(src)})
		restore()
		if err != nil || runs != want {
			t.Errorf("%s: %d runs of the error query (%v), want %d", path, runs, err, want)
		}
	}
}
