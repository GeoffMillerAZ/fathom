package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang/pathrules"
)

type ownersDocument struct {
	SchemaVersion int `json:"schema_version"`
	pathrules.OwnersReport
}

var _ = registerVerb(verbRecord{
	Name:        "owners",
	Usage:       "  fathom-lang owners [-root DIR] PATH...",
	Schemas:     []string{"owners"},
	Provisional: true,
	Run:         cmdOwners,
})

func cmdOwners(_ context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags := flag.NewFlagSet("owners", flag.ContinueOnError)
	root := flags.String("root", ".", "repository root")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	if flags.NArg() == 0 {
		return usageError{errors.New("owners needs one PATH or more, relative to -root")}
	}
	for _, p := range flags.Args() {
		if !utf8.ValidString(p) {
			return usageError{errors.New("owners needs UTF-8 paths")}
		}
	}
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	report := pathrules.MatchOwners(repo.FS(), flags.Args()...)
	if err := json.NewEncoder(out).Encode(ownersDocument{SchemaVersion: schemaVersion, OwnersReport: report}); err != nil {
		return err
	}
	for _, answer := range report.Paths {
		if answer.Status == pathrules.StatusUnknown {
			return errors.New("owners incomplete; see the paths that read unknown")
		}
	}
	return nil
}
