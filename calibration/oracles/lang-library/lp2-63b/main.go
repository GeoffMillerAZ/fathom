// Command lp2-63b prints the first-parent chain gittree lists for one range,
// oldest first, for record.py to compare with git rev-list.
package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/gittree"
)

func main() {
	chain, err := gittree.ListFirstParents(os.Args[1], os.Args[2], os.Args[3], gittree.Limits{})
	switch {
	case err == nil:
		fmt.Println(strings.Join(chain.Commits, "\n"))
	case errors.Is(err, gittree.ErrShallow):
		fmt.Println("shallow-boundary")
	case errors.Is(err, gittree.ErrNotFirstParent):
		fmt.Println("old-not-on-chain")
	default:
		fmt.Println(err)
		os.Exit(1)
	}
}
