//go:build ignore

// dockernodes prints every token of each Dockerfile as BuildKit's parser reads
// it, and the stages whose base holds a digest once global ARG defaults apply.
//
//	go run <this file> FILE...   (from calibration/oracles/deps-docker)
package main

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"

	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
	"github.com/moby/buildkit/frontend/dockerfile/shell"
)

type node struct {
	Path  string `json:"path"`
	Value string `json:"value"`
	Line  int    `json:"line"`
}

type site struct {
	Operator string `json:"operator"`
	Line     int    `json:"line"`
	Path     string `json:"path"`
}

type file struct {
	Nodes []node `json:"nodes"`
	Sites []site `json:"sites"`
}

func read(name string) (file, bool) {
	out := file{Nodes: []node{}, Sites: []site{}}
	f, err := os.Open(name)
	if err != nil {
		return out, false
	}
	defer f.Close()
	parsed, err := parser.Parse(f)
	if err != nil {
		return out, false
	}
	stages, args, err := instructions.Parse(parsed.AST, nil)
	if err != nil {
		return out, false
	}
	at := map[int]string{}
	for i, in := range parsed.AST.Children {
		prefix := strconv.Itoa(i)
		add := func(path, value string) {
			out.Nodes = append(out.Nodes, node{prefix + "/" + path, value, in.StartLine})
		}
		add("cmd", in.Value)
		for j, flag := range in.Flags {
			add("flag/"+strconv.Itoa(j), flag)
		}
		j := 0
		for token := in.Next; token != nil; token = token.Next {
			add(strconv.Itoa(j), token.Value)
			j++
		}
		for k, doc := range in.Heredocs {
			add("heredoc/"+strconv.Itoa(k), doc.Content)
		}
		at[in.StartLine] = prefix + "/0"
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
				return out, false
			}
			env = append(env, arg.Key+"="+value)
		}
	}
	for _, stage := range stages {
		base := stage.BaseName
		if word, _, err := lexer.ProcessWord(base, shell.EnvsFromSlice(env)); err == nil && word != "" {
			base = word
		}
		if strings.Contains(base, "@sha256:") {
			line := stage.Location[0].Start.Line
			out.Sites = append(out.Sites, site{"drop-digest", line, at[line]})
		}
	}
	return out, true
}

func main() {
	out := map[string]file{}
	for _, name := range os.Args[1:] {
		if facts, ok := read(name); ok {
			out[name] = facts
		}
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		os.Exit(1)
	}
}
