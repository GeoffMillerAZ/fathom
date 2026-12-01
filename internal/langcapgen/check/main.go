// Command check runs the repository's standalone capability gates.
package main

import (
	"fmt"
	"os"

	"github.com/geoffmilleraz/fathom/internal/langcapgen"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "library parity:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	switch {
	case len(args) == 1 && args[0] == "check":
		count, err := langcapgen.CheckParity(os.DirFS("."))
		if err != nil {
			return err
		}
		fmt.Printf("library parity: %d exact unmeasured pairs recorded\n", count)
		return nil
	case len(args) == 3 && args[0] == "release":
		return langcapgen.CheckRelease(args[1], args[2])
	case len(args) == 2 && args[0] == "pre-push":
		return langcapgen.CheckReleasePush(args[1], os.Stdin)
	default:
		return fmt.Errorf("usage: check | release TAG REMOTE | pre-push REMOTE")
	}
}
