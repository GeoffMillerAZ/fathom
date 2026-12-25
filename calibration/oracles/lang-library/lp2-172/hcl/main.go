// Command hcl prints, for each path on stdin, one JSON line with [identity, first line, last line, name line] of
// every resource, data, module, variable and output block and every local, from the hclsyntax ranges. Names and
// positions only.
package main

import (
	"bufio"
	"encoding/json"
	"os"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

var prefixes = map[string]string{"resource": "", "data": "data.", "module": "module.", "variable": "var.", "output": "output."}

func main() {
	in := bufio.NewScanner(os.Stdin)
	out := json.NewEncoder(os.Stdout)
	for in.Scan() {
		path := in.Text()
		src, err := os.ReadFile(path)
		if err != nil {
			panic(err)
		}
		file, diags := hclsyntax.ParseConfig(src, path, hcl.Pos{Line: 1, Column: 1})
		if diags.HasErrors() {
			_ = out.Encode(map[string]any{"path": path, "error": "syntax"})
			continue
		}
		entries := [][]any{}
		for _, b := range file.Body.(*hclsyntax.Body).Blocks {
			if b.Type == "locals" {
				for name, a := range b.Body.Attributes {
					entries = append(entries, []any{"local." + name, a.SrcRange.Start.Line, a.SrcRange.End.Line, a.SrcRange.Start.Line})
				}
			} else if prefix, ok := prefixes[b.Type]; ok && len(b.Labels) != 0 {
				entries = append(entries, []any{prefix + strings.Join(b.Labels, "."), b.TypeRange.Start.Line,
					b.Range().End.Line, b.TypeRange.Start.Line})
			}
		}
		slices.SortFunc(entries, func(a, b []any) int { return a[1].(int) - b[1].(int) })
		_ = out.Encode(map[string]any{"path": path, "entries": entries})
	}
}
