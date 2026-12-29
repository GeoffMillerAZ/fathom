package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"path"
	"path/filepath"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
)

var _ = registerVerb(verbRecord{
	Name:        "interface",
	Usage:       "  fathom-lang interface [-root DIR] [-base DIR] DIR",
	Run:         cmdInterface,
	Schemas:     []string{"interface", "interface-diff"},
	Provisional: true,
})

type interfaceReport struct {
	SchemaVersion int    `json:"schema_version"`
	Dir           string `json:"dir"`
	iac.ModuleInterface
}

type interfaceDiffReport struct {
	SchemaVersion int    `json:"schema_version"`
	Base          string `json:"base"`
	Dir           string `json:"dir"`
	iac.InterfaceDiff
}

// cmdInterface prints the inputs and outputs of one Terraform module folder, or with -base what changed since the
// version in that folder and whether it breaks a caller. A partial interface is printed and exits 1.
func cmdInterface(ctx context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags := flag.NewFlagSet("interface", flag.ContinueOnError)
	root := flags.String("root", ".", "directory to read")
	base := flags.String("base", "", "folder under -root that holds the older version to compare with")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	if flags.NArg() != 1 {
		return usageError{errors.New("interface needs one module folder under -root")}
	}
	dir := path.Clean(filepath.ToSlash(flags.Arg(0)))
	older := path.Clean(filepath.ToSlash(*base))
	if !fs.ValidPath(dir) || !fs.ValidPath(older) && *base != "" {
		return usageError{errors.New("interface needs a folder under -root")}
	}
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	rootAbs, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	got, err := iac.ReadModuleInterface(ctx, repo.FS(), dir)
	if err != nil {
		return lang.PublicReadError(rootAbs, err)
	}
	if *base != "" {
		was, err := iac.ReadModuleInterface(ctx, repo.FS(), older)
		if err != nil {
			return lang.PublicReadError(rootAbs, fmt.Errorf("-base: %w", err))
		}
		diff := iac.DiffModuleInterface(was, got)
		if err := writeDocument(out, "interface-diff", interfaceDiffReport{SchemaVersion: schemaVersion, Base: older, Dir: dir, InterfaceDiff: *diff}); err != nil {
			return err
		}
		if len(diff.BasePartial)+len(diff.Partial) > 0 {
			return errors.New("interface is partial; see the named files")
		}
		return nil
	}
	if err := writeDocument(out, "interface", interfaceReport{SchemaVersion: schemaVersion, Dir: dir, ModuleInterface: *got}); err != nil {
		return err
	}
	if len(got.Partial) > 0 {
		return errors.New("interface is partial; see the named files")
	}
	return nil
}
