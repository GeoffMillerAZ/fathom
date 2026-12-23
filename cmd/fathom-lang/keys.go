package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
)

const keysUsage = `usage:
  fathom-lang keys
  fathom-lang keys -check FILE

Print the fact-key catalog and its digest as JSON (provisional).
-check holds a stored facts output to the catalog's keys and value domains and
prints the violations by position. Exit 1 with a violation, 2 when FILE is not
a facts output.
`

func cmdKeys(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("keys", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	check := flags.String("check", "", "a stored facts output to validate")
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
	checking := false
	flags.Visit(func(f *flag.Flag) { checking = checking || f.Name == "check" })
	if checking {
		return checkFacts(*check, out)
	}
	catalog, err := coverage.LoadFactCatalog()
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(catalog)
}

func checkFacts(path string, out io.Writer) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return usageError{fmt.Errorf("keys -check cannot read FILE: %w", err)}
	}
	result, err := coverage.ValidateFacts(data)
	if err != nil {
		return usageError{err}
	}
	if err := json.NewEncoder(out).Encode(result); err != nil {
		return err
	}
	if n := len(result.Violations); n > 0 {
		return fmt.Errorf("keys: %d violations of the fact-key catalog", n)
	}
	return nil
}
