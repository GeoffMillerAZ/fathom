package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

type lockfileReport struct {
	SchemaVersion int    `json:"schema_version"`
	Path          string `json:"path"`
	deps.Lockfile
}

var _ = registerVerb(verbRecord{
	Name:        "lockfile",
	Usage:       "  fathom-lang lockfile FILE",
	Schemas:     []string{"lockfile"},
	Provisional: true,
	Run:         cmdLockfile,
})

func cmdLockfile(_ context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags := flag.NewFlagSet("lockfile", flag.ContinueOnError)
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	if flags.NArg() != 1 {
		return usageError{errors.New("lockfile needs one package-lock.json or npm-shrinkwrap.json")}
	}
	file, err := openForRead(flags.Arg(0))
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", flags.Arg(0))
	}
	src, err := io.ReadAll(io.LimitReader(file, deps.MaxLockfileBytes+1))
	if err != nil {
		return err
	}
	report := lockfileReport{SchemaVersion: schemaVersion, Path: flags.Arg(0), Lockfile: deps.ReadLockfile(src)}
	if err := json.NewEncoder(out).Encode(report); err != nil {
		return err
	}
	if report.Refused != "" {
		return fmt.Errorf("lockfile refused: %s", report.Refused)
	}
	return nil
}
