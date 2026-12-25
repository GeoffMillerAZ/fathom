// Command compare holds the extractor's end lines against the TypeScript
// compiler's (LP2-143). Run as: compare CHECKOUT ROWS.jsonl, the rows written
// by ../native.cjs. A declaration both list pairs one-to-one by kind and name
// with a start line at most two lines apart, the nearest first.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor"
)

var kinds = map[core.SourceKind]string{
	"JSClass": "class", "JSClassComponent": "class", "TSInterface": "interface", "TSEnum": "enum",
	"JSFunc": "function", "JSComponent": "function", "JSHook": "function", "JSMethod": "method",
}

type declaration struct {
	Kind, Name string
	Line, End  int
}

func main() {
	if err := run(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(root, rows string) error {
	x, err := extractor.NewTSExtractor("typescript")
	if err != nil {
		return err
	}
	f, err := os.Open(rows)
	if err != nil {
		return err
	}
	defer f.Close()
	var files, refused, native, listed, matched, agree int
	byKind := map[string][2]int{}
	s := bufio.NewScanner(f)
	s.Buffer(nil, 1<<26)
	for s.Scan() {
		var row struct {
			Path         string
			Accepted     bool
			Declarations []declaration
		}
		if err := json.Unmarshal(s.Bytes(), &row); err != nil {
			return err
		}
		files++
		if !row.Accepted {
			refused++
			continue
		}
		src, err := os.ReadFile(filepath.Join(root, row.Path))
		if err != nil {
			return err
		}
		nodes, err := x.Extract("s", row.Path, src)
		if err != nil {
			return err
		}
		var ours []declaration
		for _, n := range nodes {
			if k := kinds[n.Kind]; k != "" {
				ours = append(ours, declaration{k, n.Name[strings.LastIndexByte(n.Name, '.')+1:], n.Line, n.EndLine})
			}
		}
		native += len(row.Declarations)
		listed += len(ours)
		used := make([]bool, len(ours))
		done := make([]bool, len(row.Declarations))
		for apart := 0; apart <= 2; apart++ {
			for i, d := range row.Declarations {
				if done[i] {
					continue
				}
				j := slices.IndexFunc(ours, func(o declaration) bool {
					return o.Kind == d.Kind && o.Name == d.Name && max(o.Line-d.Line, d.Line-o.Line) == apart
				})
				for j >= 0 && used[j] {
					next := slices.IndexFunc(ours[j+1:], func(o declaration) bool {
						return o.Kind == d.Kind && o.Name == d.Name && max(o.Line-d.Line, d.Line-o.Line) == apart
					})
					if next < 0 {
						j = -1
					} else {
						j += next + 1
					}
				}
				if j < 0 {
					continue
				}
				used[j], done[i] = true, true
				matched++
				c := byKind[d.Kind]
				c[1]++
				if ours[j].End == d.End {
					agree++
					c[0]++
				} else {
					fmt.Printf("miss %s:%d %s ends %d, compiler %d\n", row.Path, d.Line, d.Kind, ours[j].End, d.End)
				}
				byKind[d.Kind] = c
			}
		}
	}
	fmt.Printf("files %d refused %d native %d listed %d matched %d agree %d\n", files, refused, native, listed, matched, agree)
	fmt.Println("agree and matched by kind", byKind)
	return s.Err()
}
