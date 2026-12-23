// Command lp2-63a reads [{id, path, text}] on stdin and prints what BuildKit's Dockerfile parser reads of each:
// {id: {unread} | {sites: [{entity, name, line, pinned}]}}.
package main

import (
	"encoding/json"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
	"github.com/moby/buildkit/frontend/dockerfile/shell"
)

type file struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type site struct {
	Entity string `json:"entity"`
	Name   string `json:"name"`
	Line   int    `json:"line"`
	Pinned string `json:"pinned"`
}

type answer struct {
	Unread string `json:"unread,omitempty"`
	Sites  []site `json:"sites"`
}

func read(text string) answer {
	parsed, err := parser.Parse(strings.NewReader(text))
	if err != nil {
		return answer{Unread: "parser-error"}
	}
	stages, meta, err := instructions.Parse(parsed.AST, nil)
	if err != nil {
		return answer{Unread: "parser-error"}
	}
	var env []string
	lex := shell.NewLex(parsed.EscapeToken)
	for _, cmd := range meta {
		for _, arg := range cmd.Args {
			if arg.Value != nil {
				value, _, err := lex.ProcessWord(*arg.Value, shell.EnvsFromSlice(env))
				if err != nil {
					return answer{Unread: "expansion-error"}
				}
				env = append(env, arg.Key+"="+value)
			}
		}
	}
	out := answer{Sites: []site{}}
	names := map[string]bool{}
	for i, stage := range stages {
		entity := strings.ToLower(stage.Name)
		if entity == "" {
			entity = "stage[" + strconv.Itoa(i) + "]"
		}
		base, _, err := lex.ProcessWord(stage.BaseName, shell.EnvsFromSlice(env))
		line := stage.Location[0].Start.Line
		switch {
		case err != nil || base == "":
			out.Sites = append(out.Sites, site{Entity: entity, Line: line, Pinned: "unknown"})
		case base != "scratch" && !names[strings.ToLower(base)]:
			name, _, pinned := strings.Cut(base, "@")
			if cut := strings.LastIndex(name, ":"); cut > strings.LastIndex(name, "/") {
				name = name[:cut]
			}
			s := site{Entity: entity, Name: name, Line: line, Pinned: "no"}
			if pinned {
				s.Pinned = "yes"
			}
			out.Sites = append(out.Sites, s)
		}
		if stage.Name != "" {
			names[strings.ToLower(stage.Name)] = true
		}
	}
	return out
}

func main() {
	var files []file
	if err := json.NewDecoder(os.Stdin).Decode(&files); err != nil {
		log.Fatal(err)
	}
	out := map[string]answer{}
	for _, f := range files {
		out[f.ID] = read(f.Text)
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		log.Fatal(err)
	}
}
