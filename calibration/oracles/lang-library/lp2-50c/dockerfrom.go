//go:build ignore

// dockerfrom prints the base image of each stage as BuildKit reads it, with
// global ARG defaults applied. Run it inside the deps-docker oracle module:
// go run <this file> FILE...
package main

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
	"github.com/moby/buildkit/frontend/dockerfile/shell"
)

type fact struct {
	Family string `json:"family"`
	Unit   string `json:"unit"`
	Key    string `json:"key"`
	Value  string `json:"value"`
	Line   int    `json:"line"`
}

func read(name string) ([]fact, bool) {
	f, err := os.Open(name)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	parsed, err := parser.Parse(f)
	if err != nil {
		return nil, false
	}
	stages, args, err := instructions.Parse(parsed.AST, nil)
	if err != nil {
		return nil, false
	}
	lexer := shell.NewLex(parsed.EscapeToken)
	var env []string
	for _, command := range args {
		for _, arg := range command.Args {
			if arg.Value == nil {
				continue
			}
			value, _, err := lexer.ProcessWord(*arg.Value, shell.EnvsFromSlice(env))
			if err != nil {
				return nil, false
			}
			env = append(env, arg.Key+"="+value)
		}
	}
	names := map[string]bool{}
	out := []fact{}
	for _, stage := range stages {
		value := stage.BaseName
		if word, _, err := lexer.ProcessWord(value, shell.EnvsFromSlice(env)); err == nil && word != "" {
			value = word
		}
		if names[strings.ToLower(value)] || value == "scratch" {
			value = "none"
		}
		out = append(out, fact{Family: "image", Value: value, Line: stage.Location[0].Start.Line})
		if stage.Name != "" {
			names[strings.ToLower(stage.Name)] = true
		}
	}
	return out, true
}

func main() {
	out := map[string][]fact{}
	for _, name := range os.Args[1:] {
		if facts, ok := read(name); ok {
			out[name] = facts
		}
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		os.Exit(1)
	}
}
