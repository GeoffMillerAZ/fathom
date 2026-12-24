//go:build ignore

// Command judge prints the stages, ARG names and ENV names BuildKit reads from each Dockerfile named on stdin.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
)

type answer struct {
	Path   string   `json:"path"`
	Error  bool     `json:"error,omitempty"`
	Stages []string `json:"stages"`
	Args   []string `json:"args"`
	Env    []string `json:"env"`
}

func unquote(s string) string { return strings.NewReplacer(`"`, "", `'`, "").Replace(s) }

func read(path string) (a answer) {
	a = answer{Path: path, Stages: []string{}, Args: []string{}, Env: []string{}}
	f, err := os.Open(path)
	if err != nil {
		a.Error = true
		return a
	}
	defer f.Close()
	res, err := parser.Parse(f)
	if err != nil {
		a.Error = true
		return a
	}
	stages, meta, err := instructions.Parse(res.AST, nil)
	if err != nil {
		a.Error = true
		return a
	}
	args := func(c instructions.ArgCommand) {
		for _, p := range c.Args {
			a.Args = append(a.Args, unquote(p.Key))
		}
	}
	for _, c := range meta {
		args(c)
	}
	for _, s := range stages {
		a.Stages = append(a.Stages, s.Name)
		for _, c := range s.Commands {
			switch c := c.(type) {
			case *instructions.ArgCommand:
				args(*c)
			case *instructions.EnvCommand:
				for _, p := range c.Env {
					a.Env = append(a.Env, unquote(p.Key))
				}
			}
		}
	}
	slices.Sort(a.Args)
	slices.Sort(a.Env)
	return a
}

func main() {
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		b, _ := json.Marshal(read(in.Text()))
		fmt.Println(string(b))
	}
}
