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

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

type subject struct {
	Path, Oracle string
	Source       []byte
	Siblings     []string
}

type observation struct {
	Dialect    string             `json:"dialect"`
	Observed   bool               `json:"observed"`
	Count      int                `json:"count"`
	Native     *bool              `json:"native"`
	Incomplete bool               `json:"incomplete"`
	Skipped    string             `json:"skipped"`
	Positions  []lang.SyntaxError `json:"positions"`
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
		results = append(results, observation{
			Dialect: result.Dialect, Observed: result.SyntaxErrors != nil, Count: result.SyntaxErrorCount,
			Native: native, Incomplete: result.Incomplete, Skipped: result.Skipped, Positions: positions,
		})
	}
	return json.NewEncoder(out).Encode(results)
}

func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
