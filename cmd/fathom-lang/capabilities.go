package main

import (
	"flag"
	"fmt"
	"io"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func cmdLangCapabilities(args []string, out, errw io.Writer) error {
	fs := flag.NewFlagSet("capabilities", flag.ContinueOnError)
	fs.SetOutput(errw)
	pack := fs.String("pack", "", "directory of a dialect pack to add")
	if err := fs.Parse(args); err != nil {
		return parseError(err)
	}
	if fs.NArg() != 0 {
		return usageError{fmt.Errorf("capabilities takes no positional arguments")}
	}
	r, err := lang.New(packOptions(*pack)...)
	if err != nil {
		return err
	}
	defer r.Close()
	return writeDocument(out, "capabilities", struct {
		SchemaVersion int `json:"schema_version"`
		lang.CapabilityMatrix
	}{schemaVersion, r.CapabilityMatrix()})
}
