// Command lp2-74b reads shell scripts with mvdan.cc/sh and prints each command
// with its words and the directory it runs in. It reads a JSON list of
// {"text", "dir"} on stdin. A null word or directory is one the shell computes.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

type script struct {
	Text string  `json:"text"`
	Dir  *string `json:"dir"`
}

type call struct {
	At    int       `json:"at"` // byte offset of the command word
	Words []*string `json:"words"`
	Dir   *string   `json:"dir"`
}

type walker struct {
	calls []call
	moved bool
}

// literal returns a word's value, or nil when the shell computes it.
func literal(word *syntax.Word) *string {
	var out strings.Builder
	var part func(p syntax.WordPart, quoted bool) bool
	part = func(p syntax.WordPart, quoted bool) bool {
		switch p := p.(type) {
		case *syntax.Lit:
			v := p.Value
			for i := 0; i < len(v); i++ {
				if v[i] == '\\' && i+1 < len(v) && (!quoted || strings.IndexByte("\"\\$`", v[i+1]) >= 0) {
					i++
				} else if !quoted && (strings.IndexByte("*?[{", v[i]) >= 0 || v[i] == '~' && out.Len() == 0) {
					return false
				}
				out.WriteByte(v[i])
			}
		case *syntax.SglQuoted:
			out.WriteString(p.Value)
			return !p.Dollar
		case *syntax.DblQuoted:
			for _, q := range p.Parts {
				if !part(q, true) {
					return false
				}
			}
		default:
			return false
		}
		return true
	}
	for _, p := range word.Parts {
		if !part(p, false) {
			return nil
		}
	}
	v := out.String()
	return &v
}

func commandName(c *syntax.CallExpr) string {
	if len(c.Args) == 0 {
		return ""
	}
	if v := literal(c.Args[0]); v != nil {
		return *v
	}
	return ""
}

func moves(node syntax.Node) bool {
	found := false
	syntax.Walk(node, func(n syntax.Node) bool {
		if c, ok := n.(*syntax.CallExpr); ok {
			switch commandName(c) {
			case "cd", "pushd", "popd":
				found = true
			}
		}
		return true
	})
	return found
}

// walk visits a node in a shell whose directory is *dir.
func (w *walker) walk(node syntax.Node, dir **string) {
	fork := func(n syntax.Node) {
		copied := *dir
		w.walk(n, &copied)
	}
	syntax.Walk(node, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.Stmt:
			if (n.Background || n.Coprocess) && n != node {
				fork(n)
				return false
			}
		case *syntax.Subshell, *syntax.CmdSubst, *syntax.ProcSubst:
			if n != node {
				fork(n)
				return false
			}
			// The node's own children share the copy made for it.
		case *syntax.BinaryCmd:
			switch n.Op {
			case syntax.Pipe, syntax.PipeAll:
				fork(n.X)
				fork(n.Y)
				return false
			case syntax.OrStmt:
				w.walk(n.X, dir)
				fork(n.Y)
				if moves(n.Y) {
					*dir = nil
				}
				return false
			}
		case *syntax.FuncDecl:
			inner := *dir
			if w.moved {
				inner = nil
			}
			w.walk(n.Body, &inner)
			return false
		case *syntax.IfClause, *syntax.WhileClause, *syntax.ForClause, *syntax.CaseClause:
			if n != node {
				copied := *dir
				w.walk(n, &copied)
				if moves(n) {
					*dir = nil
				}
				return false
			}
		case *syntax.CallExpr:
			w.call(n, dir)
			return false
		}
		return true
	})
}

func (w *walker) call(c *syntax.CallExpr, dir **string) {
	inner := func(n syntax.Node) {
		syntax.Walk(n, func(m syntax.Node) bool {
			switch m.(type) {
			case *syntax.CmdSubst, *syntax.ProcSubst:
				copied := *dir
				w.walk(m, &copied)
				return false
			}
			return true
		})
	}
	for _, a := range c.Assigns {
		inner(a)
	}
	words := []*string{}
	for _, arg := range c.Args {
		inner(arg)
		v := literal(arg)
		if v == nil && len(arg.Parts) > 1 {
			if lit, ok := arg.Parts[0].(*syntax.Lit); ok {
				if name, _, found := strings.Cut(lit.Value, "="); found && name != "" && name[0] != '-' {
					name += "="
					v = &name
				}
			}
		}
		words = append(words, v)
	}
	if len(words) == 0 {
		return
	}
	w.calls = append(w.calls, call{At: int(c.Args[0].Pos().Offset()), Words: words, Dir: *dir})
	name := commandName(c)
	switch name {
	case "popd":
		*dir = nil
	case "cd", "pushd":
		rest := words[1:]
		for len(rest) > 0 && rest[0] != nil && (*rest[0] == "-P" || *rest[0] == "-L" || *rest[0] == "--") {
			rest = rest[1:]
		}
		if len(rest) != 1 || rest[0] == nil || *rest[0] == "-" || path.IsAbs(*rest[0]) || *dir == nil {
			*dir = nil
			return
		}
		next := path.Join(**dir, *rest[0])
		*dir = &next
	}
}

func main() {
	var scripts []script
	if err := json.NewDecoder(os.Stdin).Decode(&scripts); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	out := make([][]call, len(scripts))
	for i, s := range scripts {
		file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(s.Text), "")
		if err != nil {
			continue // null: the script was not parsed
		}
		w := &walker{calls: []call{}, moved: moves(file)}
		dir := s.Dir
		w.walk(file, &dir)
		out[i] = w.calls
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		os.Exit(2)
	}
}
