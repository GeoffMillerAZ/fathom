// Command lx3-check compares the standalone syntax projection with native
// parsers. It reads one JSON array on stdin and emits observations in order.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"os"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/langroute"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

type subject struct {
	Path, Oracle string
	Source       []byte
	Siblings     []string
	// Tree asks for the tree verdict. The replay never sets it, so the frozen
	// receipts keep their keys.
	Tree bool
}

type observation struct {
	Dialect    string             `json:"dialect"`
	Observed   bool               `json:"observed"`
	Count      int                `json:"count"`
	Native     *bool              `json:"native"`
	Incomplete bool               `json:"incomplete"`
	Skipped    string             `json:"skipped"`
	Positions  []lang.SyntaxError `json:"positions"`
	// TreeDependent is present only when asked for: the file's reading changes
	// with the tree around it, so the file alone does not decide its check.
	TreeDependent *bool `json:"tree_dependent,omitempty"`
	// AloneDialect is the dialect the file has with no siblings, the one a
	// check row names. The observation's own dialect reads the request's siblings.
	AloneDialect *string `json:"alone_dialect,omitempty"`
}

// treeDependent is the door's two-read test as the standalone check applies
// it: read the file alone and again with every marker its ancestors can hold
// (langroute.TreeMarkers). A changed dialect, skip reason or syntax verdict, or
// the door's own siblings-empty note, means the tree decides.
func treeDependent(reader *lang.Reader, s subject) (bool, string, error) {
	alone, err := reader.Extract(context.Background(), lang.File{Path: s.Path, Src: s.Source})
	if err != nil {
		return false, "", err
	}
	again, err := reader.Extract(context.Background(), lang.File{Path: s.Path, Src: s.Source, Siblings: langroute.TreeMarkers(s.Path)})
	if err != nil {
		return false, "", err
	}
	for _, note := range alone.Notes {
		if strings.HasPrefix(note, "siblings-empty:") {
			return true, alone.Dialect, nil
		}
	}
	verdict := func(r lang.Result) [6]any {
		return [6]any{r.Dialect, r.Skipped, r.SyntaxErrors != nil, r.SyntaxErrorCount, len(r.SyntaxErrors), r.Incomplete}
	}
	return verdict(alone) != verdict(again), alone.Dialect, nil
}

func run(in io.Reader, out io.Writer) error {
	var subjects []subject
	if err := json.NewDecoder(in).Decode(&subjects); err != nil {
		return err
	}
	reader, err := lang.New()
	if err != nil {
		return err
	}
	defer reader.Close()

	results := make([]observation, 0, len(subjects))
	for _, s := range subjects {
		result, err := reader.Extract(context.Background(), lang.File{Path: s.Path, Src: s.Source, Siblings: s.Siblings})
		if err != nil {
			return err
		}
		native := new(bool)
		switch s.Oracle {
		case "go":
			_, err := parser.ParseFile(token.NewFileSet(), s.Path, s.Source, parser.AllErrors)
			*native = err == nil
		case "":
			native = nil
		default:
			return fmt.Errorf("unknown native parser %q", s.Oracle)
		}
		positions := result.SyntaxErrors
		if positions == nil {
			positions = []lang.SyntaxError{}
		}
		row := observation{
			Dialect: result.Dialect, Observed: result.SyntaxErrors != nil, Count: result.SyntaxErrorCount,
			Native: native, Incomplete: result.Incomplete, Skipped: result.Skipped, Positions: positions,
		}
		if s.Tree {
			tree, alone, err := treeDependent(reader, s)
			if err != nil {
				return err
			}
			row.TreeDependent, row.AloneDialect = &tree, &alone
		}
		results = append(results, row)
	}
	return json.NewEncoder(out).Encode(results)
}

func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
