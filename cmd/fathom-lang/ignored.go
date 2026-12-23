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

type ignoredDocument struct {
	SchemaVersion int `json:"schema_version"`
	pathrules.IgnoredReport
}

var _ = registerVerb(verbRecord{
	Name:        "ignored",
	Usage:       "  fathom-lang ignored [-root DIR] PATH...",
	Schemas:     []string{"ignored"},
	Provisional: true,
	Run:         cmdIgnored,
})

func cmdIgnored(_ context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags := flag.NewFlagSet("ignored", flag.ContinueOnError)
	root := flags.String("root", ".", "repository root")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	if flags.NArg() == 0 {
		return usageError{errors.New("ignored needs one PATH or more, relative to -root")}
	}
	for _, p := range flags.Args() {
		if !utf8.ValidString(p) {
			return usageError{errors.New("ignored needs UTF-8 paths")}
		}
	}
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	report := pathrules.MatchIgnored(repo.FS(), flags.Args()...)
	if err := json.NewEncoder(out).Encode(ignoredDocument{SchemaVersion: schemaVersion, IgnoredReport: report}); err != nil {
		return err
	}
	for _, answer := range report.Paths {
		if answer.Status == pathrules.StatusUnknown {
			return errors.New("ignored incomplete; see the paths that read unknown")
		}
	}
	return nil
}
