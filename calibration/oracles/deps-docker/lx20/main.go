// Command lx20 counts typed Dockerfile declarations from pinned BuildKit. It
// takes source paths, emits aggregate counts, and executes no instructions.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
	"github.com/moby/buildkit/frontend/dockerfile/shell"
)

func main() {
	exact := flag.Bool("exact", false, "emit line- and stage-identified facts for one file")
	flag.Parse()
	if *exact {
		if flag.NArg() != 1 {
			panic("exact mode needs one Dockerfile")
		}
		if err := writeExact(flag.Arg(0)); err != nil {
			panic(err)
		}
		return
	}
	counts := make(map[string]int)
	for _, name := range flag.Args() {
		f, err := os.Open(name)
		if err != nil {
			panic(err)
		}
		result, err := parser.Parse(f)
		f.Close()
		counts["files"]++
		if err != nil {
			counts["parser-rejected"]++
			continue
		}
		stages, global, err := instructions.Parse(result.AST, nil)
		if err != nil || len(stages) == 0 {
			counts["instruction-rejected"]++
			continue
		}
		counts["parsed"]++
		counts["stages"] += len(stages)
		lex := shell.NewLex(result.EscapeToken)
		var defaults []string
		for _, instruction := range global {
			for _, arg := range instruction.Args {
				counts["global-arg"]++
				if arg.Value != nil {
					counts["global-arg-with-default"]++
					value, err := lex.ProcessWordWithMatches(*arg.Value, shell.EnvsFromSlice(defaults))
					if err == nil && len(value.Unmatched) == 0 {
						defaults = append(defaults, arg.Key+"="+value.Result)
					}
				}
			}
		}
		prior := make(map[string]int)
		for i, stage := range stages {
			base := stage.BaseName
			if strings.Contains(base, "$") {
				word, err := lex.ProcessWordWithMatches(base, shell.EnvsFromSlice(defaults))
				if err == nil && len(word.Unmatched) == 0 && len(word.Matched) > 0 && word.Result != "" {
					counts["from-defaulted"]++
					if _, ok := prior[strings.ToLower(word.Result)]; ok {
						counts["from-stage"]++
					}
				} else {
					counts["from-unknown"]++
				}
			} else if _, ok := prior[strings.ToLower(base)]; ok {
				counts["from-stage"]++
			} else if base == "scratch" {
				counts["from-scratch"]++
			} else {
				counts["from-image-literal"]++
			}
			for _, command := range stage.Commands {
				switch command := command.(type) {
				case *instructions.ArgCommand:
					counts["stage-arg"] += len(command.Args)
				case *instructions.EnvCommand:
					counts["env"] += len(command.Env)
				case *instructions.CopyCommand:
					counts["copy-inline-files"] += len(command.SourceContents)
					if command.From != "" {
						counts["copy-from"]++
						if previousStage(command.From, prior, i) {
							counts["copy-from-prior-stage"]++
						}
					}
				case *instructions.AddCommand:
					counts["add-inline-files"] += len(command.SourceContents)
				case *instructions.RunCommand:
					if err := command.Expand(func(word string) (string, error) {
						if strings.Contains(word, "$") {
							return "", errors.New("computed")
						}
						value, _, err := lex.ProcessWord(word, shell.EnvsFromSlice(nil))
						return value, err
					}); err != nil {
						counts["run-mount-expansion-refused"]++
						continue
					}
					for _, mount := range instructions.GetMounts(command) {
						if mount.From != "" {
							counts["mount-from"]++
							if previousStage(mount.From, prior, i) {
								counts["mount-from-prior-stage"]++
							}
						}
					}
				}
			}
			if stage.Name != "" {
				prior[strings.ToLower(stage.Name)] = i
			}
		}
		for _, instruction := range result.AST.Children {
			counts["heredocs"] += len(instruction.Heredocs)
		}
	}
	if err := json.NewEncoder(os.Stdout).Encode(counts); err != nil {
		panic(fmt.Errorf("encode counts: %w", err))
	}
}

func previousStage(from string, prior map[string]int, current int) bool {
	if n, err := strconv.Atoi(from); err == nil {
		return n >= 0 && n < current
	}
	_, ok := prior[strings.ToLower(from)]
	return ok
}
