package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"os/exec"
	"path"
	"slices"
	"strings"
)

// decl is one declaration a native reader found. An empty value is one it does
// not compare.
type decl struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Line      int    `json:"line"`
	Signature string `json:"signature"`
	Body      string `json:"body"`
	Context   string `json:"context"`
}

type parsed struct {
	Decls []decl `json:"decls"`
	Error bool   `json:"error"`
}

// move is one symbol that left From and is equal to the one holder in To.
type move struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	From string `json:"from"`
	To   string `json:"to"`
}

func (m move) String() string { return m.Kind + " " + m.Name + " " + m.From + " -> " + m.To }

func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func dialectOf(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".go":
		return "go"
	case ".py", ".pyi", ".pyw":
		return "python"
	}
	return ""
}

// python is one CPython process that reads file after file.
type python struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
}

func startPython(interpreter, script string) (*python, error) {
	cmd := exec.Command(interpreter, "-I", script)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	return &python{cmd: cmd, in: in, out: bufio.NewReader(out)}, cmd.Start()
}

func (p *python) read(src []byte) (parsed, error) {
	var out parsed
	line, err := json.Marshal(map[string]string{"key": "", "src": base64.StdEncoding.EncodeToString(src)})
	if err != nil {
		return out, err
	}
	if _, err := p.in.Write(append(line, '\n')); err != nil {
		return out, err
	}
	answer, err := p.out.ReadBytes('\n')
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(answer, &out)
}

// snapshot is one tree: the declarations of each source file, and the dialects
// with a file the native reader could not parse.
type snapshot map[string]parsed

// nativeMoves recounts the exact moves of a tree pair from LP2-45b's
// definition. A file the native parser refuses hides holders, so its dialect
// has no native move.
func nativeMoves(old, new snapshot) []move {
	type key struct{ dialect, body, signature string }
	blocked := map[string]bool{}
	index := func(tree snapshot) (map[key][]move, map[key][]string, map[string]bool) {
		holders, contexts, declared := map[key][]move{}, map[key][]string{}, map[string]bool{}
		for name, file := range tree {
			if file.Error {
				blocked[dialectOf(name)] = true
			}
			for _, d := range file.Decls {
				declared[name+"\x00"+d.Kind+"\x00"+d.Name] = true
				if d.Body == "" || d.Signature == "" {
					continue
				}
				k := key{dialectOf(name), d.Body, d.Signature}
				holders[k] = append(holders[k], move{Kind: d.Kind, Name: d.Name, To: name})
				contexts[k] = append(contexts[k], d.Context)
			}
		}
		return holders, contexts, declared
	}
	before, _, _ := index(old)
	after, afterContext, declared := index(new)
	out := []move{}
	for name, file := range old {
		if blocked[dialectOf(name)] {
			continue
		}
		for _, d := range file.Decls {
			if d.Body == "" || d.Signature == "" || d.Context == "" || declared[name+"\x00"+d.Kind+"\x00"+d.Name] {
				continue
			}
			k := key{dialectOf(name), d.Body, d.Signature}
			to := after[k]
			if len(to) == 1 && len(before[k]) == 1 && to[0].Kind == d.Kind && to[0].Name == d.Name && afterContext[k][0] == d.Context {
				out = append(out, move{d.Kind, d.Name, name, to[0].To})
			}
		}
	}
	slices.SortFunc(out, func(a, b move) int { return strings.Compare(a.String(), b.String()) })
	return out
}
