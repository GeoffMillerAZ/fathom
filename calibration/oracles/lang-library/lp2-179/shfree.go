//go:build ignore

// shfree replaces every sh: value in the YAML files under a scratch folder with
// a literal, so that task can load them and run no command. A file it cannot
// decode is removed.
//
// usage: go run shfree.go DIR
package main

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

func literal(n *yaml.Node, seen map[*yaml.Node]bool) {
	if n == nil || seen[n] {
		return
	}
	seen[n] = true
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].Value == "sh" {
				n.Content[i+1] = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "true", Anchor: n.Content[i+1].Anchor}
			}
		}
	}
	literal(n.Alias, seen)
	for _, c := range n.Content {
		literal(c, seen)
	}
}

func rewrite(src []byte) ([]byte, error) {
	var out bytes.Buffer
	dec, enc := yaml.NewDecoder(bytes.NewReader(src)), yaml.NewEncoder(&out)
	for {
		var doc yaml.Node
		if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
			return out.Bytes(), enc.Close()
		} else if err != nil {
			return nil, err
		}
		literal(&doc, map[*yaml.Node]bool{})
		if err := enc.Encode(&doc); err != nil {
			return nil, err
		}
	}
}

func main() {
	err := filepath.WalkDir(os.Args[1], func(p string, d fs.DirEntry, err error) error {
		ext := filepath.Ext(p)
		if err != nil || d.IsDir() || ext != ".yml" && ext != ".yaml" {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return os.Remove(p)
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out, err := rewrite(src)
		if err != nil {
			return os.Remove(p)
		}
		return os.WriteFile(p, out, 0o600)
	})
	if err != nil {
		panic(err)
	}
}
