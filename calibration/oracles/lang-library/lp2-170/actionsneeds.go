//go:build ignore

// Command actionsneeds prints, for each workflow file argument, the needs
// edges actionlint parses and the undefined-needs errors it reports. Names and
// lines only.
package main

import (
	"encoding/json"
	"io"
	"os"
	"strings"

	"github.com/rhysd/actionlint"
)

type edge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Line int    `json:"line"`
}

func main() {
	for _, path := range os.Args[1:] {
		src, err := os.ReadFile(path)
		if err != nil {
			panic(err)
		}
		workflow, _ := actionlint.Parse(src)
		edges, dangling := []edge{}, []int{}
		if workflow != nil {
			for _, job := range workflow.Jobs {
				for _, need := range job.Needs {
					edges = append(edges, edge{job.ID.Value, need.Value, need.Pos.Line})
				}
			}
		}
		linter, err := actionlint.NewLinter(io.Discard, &actionlint.LinterOptions{})
		if err != nil {
			panic(err)
		}
		errs, err := linter.Lint(path, src, nil)
		if err != nil {
			panic(err)
		}
		for _, e := range errs {
			if strings.Contains(e.Message, "which does not exist") {
				dangling = append(dangling, e.Line)
			}
		}
		json.NewEncoder(os.Stdout).Encode(map[string]any{"path": path, "edges": edges, "dangling": dangling})
	}
}
