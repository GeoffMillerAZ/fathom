//go:build ignore

// Command judge prints the lines of the stages, ARG instructions and stage instructions BuildKit's parser reads
// from each Dockerfile named on stdin. It prints positions and a digest only.
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/moby/buildkit/frontend/dockerfile/parser"
)

type answer struct {
	Path   string   `json:"path"`
	SHA    string   `json:"sha"`
	Error  bool     `json:"error,omitempty"`
	Stages [][2]int `json:"stages"`
	Args   [][2]int `json:"args"`
	// Body is every instruction of a stage as its stage number, first line and last line.
	Body [][3]int `json:"body"`
}

func read(path string) (a answer) {
	a = answer{Path: path, Stages: [][2]int{}, Args: [][2]int{}, Body: [][3]int{}}
	src, err := os.ReadFile(path)
	if err != nil {
		a.Error = true
		return a
	}
	sum := sha256.Sum256(src)
	a.SHA = hex.EncodeToString(sum[:8])
	res, err := parser.Parse(bytes.NewReader(src))
	if err != nil {
		a.Error = true
		return a
	}
	for _, n := range res.AST.Children {
		name := strings.ToLower(n.Value)
		if name == "arg" {
			a.Args = append(a.Args, [2]int{n.StartLine, n.EndLine})
		}
		if name == "from" {
			a.Stages = append(a.Stages, [2]int{n.StartLine, n.EndLine})
		}
		if i := len(a.Stages) - 1; i >= 0 {
			a.Stages[i][1] = max(a.Stages[i][1], n.EndLine)
			a.Body = append(a.Body, [3]int{i, n.StartLine, n.EndLine})
		}
	}
	return a
}

func main() {
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		b, _ := json.Marshal(read(in.Text()))
		fmt.Println(string(b))
	}
}
