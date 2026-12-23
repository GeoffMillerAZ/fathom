package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"io/fs"
	"path"
	"path/filepath"

	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
)

var _ = registerVerb(verbRecord{
	Name:        "interface",
	Usage:       "  fathom-lang interface [-root DIR] DIR",
	Run:         cmdInterface,
	Schemas:     []string{"interface"},
	Provisional: true,
})

type interfaceReport struct {
	SchemaVersion int    `json:"schema_version"`
	Dir           string `json:"dir"`
	iac.ModuleInterface
}

// cmdInterface prints the inputs and outputs of one Terraform module folder. A partial interface is printed and
// exits 1.
func cmdInterface(ctx context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags := flag.NewFlagSet("interface", flag.ContinueOnError)
	root := flags.String("root", ".", "directory to read")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	if flags.NArg() != 1 {
		return usageError{errors.New("interface needs one module folder under -root")}
	}
	dir := path.Clean(filepath.ToSlash(flags.Arg(0)))
	if !fs.ValidPath(dir) {
		return usageError{errors.New("interface needs a folder under -root")}
	}
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	got, err := iac.ReadModuleInterface(ctx, repo.FS(), dir)
	if err != nil {
		return err
	}
	if err := writeJSON(out, interfaceReport{SchemaVersion: schemaVersion, Dir: dir, ModuleInterface: *got}); err != nil {
		return err
	}
	if len(got.Partial) > 0 {
		return errors.New("interface is partial; see the named files")
	}
	return nil
}
