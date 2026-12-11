package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"sort"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor"
)

type input struct {
	Pool    string `json:"pool"`
	Path    string `json:"path"`
	Dialect string `json:"dialect"`
	Abs     string `json:"abs"`
}

type binding struct {
	Pool         string `json:"pool"`
	Path         string `json:"path"`
	SourceSHA256 string `json:"source_sha256"`
	Verified     bool   `json:"verified"`
}

type bindingSet struct {
	Memberships int       `json:"memberships"`
	Rows        []binding `json:"rows"`
}

type result struct {
	Pool         string            `json:"pool"`
	Path         string            `json:"path"`
	SourceSHA256 string            `json:"source_sha256"`
	Symbols      []core.SymbolNode `json:"symbols"`
}

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: replay_symbols <input-manifest.json> <source-bindings.json> <output.jsonl>")
		os.Exit(2)
	}
	var inputs []input
	mustJSON(os.Args[1], &inputs)
	selected := make([]input, 0, 7331)
	for _, row := range inputs {
		if row.Dialect == "typescript" || row.Dialect == "tsx" {
			selected = append(selected, row)
		}
	}
	var bindings bindingSet
	mustJSON(os.Args[2], &bindings)
	if len(selected) != 7331 || len(bindings.Rows) != 7331 || bindings.Memberships != 7331 {
		fatalf("frozen TypeScript/TSX membership count mismatch: input=%d bindings=%d declared=%d", len(selected), len(bindings.Rows), bindings.Memberships)
	}
	want := make(map[string]string, len(bindings.Rows))
	for _, row := range bindings.Rows {
		key := row.Pool + "\x00" + row.Path
		if !row.Verified || row.SourceSHA256 == "" || want[key] != "" {
			fatalf("invalid or duplicate source binding in %s", row.Pool)
		}
		want[key] = row.SourceSHA256
	}
	e, err := extractor.NewTSExtractor("typescript")
	if err != nil {
		fatalf("create TypeScript extractor: %v", err)
	}
	defer e.Close()
	out, err := os.Create(os.Args[3])
	if err != nil {
		fatalf("create output: %v", err)
	}
	defer out.Close()
	w := bufio.NewWriterSize(out, 1<<20)
	for _, row := range selected {
		key := row.Pool + "\x00" + row.Path
		expected, ok := want[key]
		if !ok {
			fatalf("missing source binding in %s", row.Pool)
		}
		src, err := os.ReadFile(row.Abs)
		if err != nil {
			fatalf("read frozen source in %s: %v", row.Pool, err)
		}
		sum := sha256.Sum256(src)
		got := hex.EncodeToString(sum[:])
		if got != expected {
			fatalf("frozen source digest mismatch in %s", row.Pool)
		}
		symbols, err := e.Extract("lx53c", row.Path, src)
		if err != nil {
			fatalf("extract frozen source in %s: %v", row.Pool, err)
		}
		sort.SliceStable(symbols, func(i, j int) bool {
			a, b := symbols[i], symbols[j]
			if a.Line != b.Line {
				return a.Line < b.Line
			}
			if a.Name != b.Name {
				return a.Name < b.Name
			}
			if a.Kind != b.Kind {
				return a.Kind < b.Kind
			}
			if a.EndLine != b.EndLine {
				return a.EndLine < b.EndLine
			}
			return a.Signature < b.Signature
		})
		if err := json.NewEncoder(w).Encode(result{Pool: row.Pool, Path: row.Path, SourceSHA256: got, Symbols: symbols}); err != nil {
			fatalf("write replay: %v", err)
		}
	}
	if err := w.Flush(); err != nil {
		fatalf("flush replay: %v", err)
	}
	fmt.Printf("memberships=%d\n", len(selected))
}

func mustJSON(path string, dst any) {
	b, err := os.ReadFile(path)
	if err != nil {
		fatalf("read %s: %v", path, err)
	}
	if err := json.Unmarshal(b, dst); err != nil {
		fatalf("decode %s: %v", path, err)
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
