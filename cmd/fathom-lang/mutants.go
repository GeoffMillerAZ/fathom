package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
)

type mutantReport struct {
	SchemaVersion int    `json:"schema_version"`
	Path          string `json:"path"`
	change.Mutants
}

var _ = registerVerb(verbRecord{
	Name:        "mutants",
	Usage:       "  fathom-lang mutants [-root DIR] FILE",
	Schemas:     []string{"mutants"},
	Provisional: true,
	Run:         cmdMutants,
})

func cmdMutants(ctx context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags := flag.NewFlagSet("mutants", flag.ContinueOnError)
	root := flags.String("root", ".", "directory the FILE argument is relative to")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	if flags.NArg() != 1 || !fs.ValidPath(flags.Arg(0)) || !utf8.ValidString(flags.Arg(0)) {
		return usageError{errors.New("mutants needs one FILE, a slash path under -root")}
	}
	name := flags.Arg(0)
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	// Stat first: opening a named pipe would block.
	info, err := fs.Stat(repo.FS(), name)
	if err != nil {
		return err
	}
	limit := int64(treeLimits(ctx).fileBytes)
	if !info.Mode().IsRegular() || info.Size() > limit {
		return fmt.Errorf("mutants reads a regular file of at most %d bytes", limit)
	}
	src, err := fs.ReadFile(repo.FS(), name)
	if err != nil {
		return err
	}
	reader, err := lang.New()
	if err != nil {
		return err
	}
	defer reader.Close()
	ctx, cancel := context.WithTimeout(ctx, linksDeadline)
	defer cancel()
	listed, err := change.ListMutants(ctx, reader, lang.File{Path: name, Src: src})
	if err != nil {
		return err
	}
	return writeDocument(out, "mutants", mutantReport{SchemaVersion: schemaVersion, Path: name, Mutants: listed})
}
