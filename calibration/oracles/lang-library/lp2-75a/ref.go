//go:build ignore

// The distribution reference parser. Prints the class of each argument, one per line.
// Built by oracle.py in a module of its own, so the parser is no dependency of this one.
package main

import (
	_ "crypto/sha256"
	_ "crypto/sha512"
	"fmt"
	"os"

	"github.com/distribution/reference"
)

func main() {
	for _, arg := range os.Args[1:] {
		ref, err := reference.ParseNormalizedNamed(arg)
		switch _, pinned := ref.(reference.Digested); {
		case err != nil:
			fmt.Println("unknown")
		case pinned:
			fmt.Println("exact")
		default:
			fmt.Println("floating")
		}
	}
}
