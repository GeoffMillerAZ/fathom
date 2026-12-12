// goparse is the Go native grader of LX-43e: go/parser of the toolchain it is built with, every error.
// It reads source on stdin and exits 0 when go/parser accepts it, 2 when it rejects it.
package main

import (
	"go/parser"
	"go/token"
	"io"
	"os"
)

func main() {
	src, err := io.ReadAll(os.Stdin)
	if err != nil {
		os.Exit(3)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "", src, parser.AllErrors); err != nil {
		os.Exit(2)
	}
}
