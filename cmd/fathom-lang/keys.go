package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
)

const keysUsage = `usage:
  fathom-lang keys

Print the fact-key catalog and its digest as JSON (provisional).
`

func cmdKeys(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("keys", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, err := fmt.Fprint(out, keysUsage)
			return err
		}
		return usageError{errors.New("invalid keys flags. See fathom-lang keys -h")}
	}
	if flags.NArg() != 0 {
		return usageError{errors.New("keys takes no PATH")}
	}
	catalog, err := coverage.LoadFactCatalog()
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(catalog)
}
