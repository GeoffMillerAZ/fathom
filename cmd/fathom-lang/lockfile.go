package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

type lockfileReport struct {
	SchemaVersion int    `json:"schema_version"`
	Path          string `json:"path"`
	deps.Lockfile
}

type cargoLockfileReport struct {
	SchemaVersion int    `json:"schema_version"`
	Path          string `json:"path"`
	deps.CargoLockfile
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
		return usageError{errors.New("lockfile needs one package-lock.json, npm-shrinkwrap.json or Cargo.lock")}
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
	var report any
	var refused string
	// The file name says which format it is, as it does to the tool that wrote it.
	if filepath.Base(flags.Arg(0)) == "Cargo.lock" {
		lock := deps.ReadCargoLockfile(src)
		report, refused = cargoLockfileReport{SchemaVersion: schemaVersion, Path: flags.Arg(0), CargoLockfile: lock}, lock.Refused
	} else {
		lock := deps.ReadLockfile(src)
		report, refused = lockfileReport{SchemaVersion: schemaVersion, Path: flags.Arg(0), Lockfile: lock}, lock.Refused
	}
	if err := json.NewEncoder(out).Encode(report); err != nil {
		return err
	}
	if refused != "" {
		return fmt.Errorf("lockfile refused: %s", refused)
	}
	return nil
}
