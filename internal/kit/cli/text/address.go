// Copied from app-kit. Return a fix with: slipstock back app-kit

package text

import (
	"flag"
	"fmt"
	"slices"
)

// Beside refuses a flag that says what to show, where an address says it already. how are the flags that only say
// how it is printed.
func Beside(fs *flag.FlagSet, how ...string) error {
	var err error
	fs.Visit(func(f *flag.Flag) {
		if err == nil && !slices.Contains(how, f.Name) {
			err = fmt.Errorf("-%s does nothing beside an address, which says itself what to show. Write it into the address", f.Name)
		}
	})
	return err
}
