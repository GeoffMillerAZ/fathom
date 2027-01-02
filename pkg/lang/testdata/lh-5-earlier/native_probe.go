package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"runtime"
)

func main() {
	for _, path := range os.Args[1:] {
		source, err := os.ReadFile(path)
		if err != nil {
			panic(err)
		}
		set := token.NewFileSet()
		name := filepath.Base(path)
		f, err := parser.ParseFile(set, name, source, 0)
		if err != nil {
			panic(err)
		}
		version := runtime.Version()
		conf := types.Config{GoVersion: version}
		_, err = conf.Check("p", set, []*ast.File{f}, nil)
		diag := ""
		if err != nil {
			diag = err.Error()
		}
		enc := json.NewEncoder(os.Stdout)
		if err := enc.Encode(map[string]any{"file": name, "sha256": fmt.Sprintf("%x", sha256.Sum256(source)), "runtime": version, "diagnostic": diag}); err != nil {
			panic(err)
		}
	}
}
