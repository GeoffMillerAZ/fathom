//go:build ignore

package main

import (
	"fmt"
	"os"

	"github.com/geoffmilleraz/fathom/internal/langcapgen"
)

func main() {
	b, err := langcapgen.Generate(os.DirFS("../.."))
	if err == nil {
		err = os.WriteFile("capabilities.json", b, 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "capabilities_gen:", err)
		os.Exit(1)
	}
}
