package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
)

type alignReport struct {
	SchemaVersion int `json:"schema_version"`
	change.Alignment
}

// cmdAlign classes the symbols of one file by what two sides did to a base
// (change.AlignFile).
func cmdAlign(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("align", flag.ContinueOnError)
	name := flags.String("path", "", "the path of the file, for its dialect and addresses")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	if flags.NArg() != 3 || *name == "" || !utf8.ValidString(*name) {
		return usageError{errors.New("align needs -path PATH, then BASE, OURS and THEIRS")}
	}
	var sides [3][]byte
	for i, file := range flags.Args() {
		if file == os.DevNull {
			continue
		}
		src, err := readAlignSide(file)
		if err != nil {
			return err
		}
		sides[i] = src
	}
	reader, err := lang.New()
	if err != nil {
		return err
	}
	defer reader.Close()
	ctx, cancel := context.WithTimeout(ctx, linksDeadline)
	defer cancel()
	aligned, err := change.AlignFile(ctx, reader, *name, sides[0], sides[1], sides[2])
	if err != nil {
		return err
	}
	if err := writeDocument(out, "align", alignReport{SchemaVersion: schemaVersion, Alignment: aligned}); err != nil {
		return err
	}
	if aligned.Status != change.AlignComplete {
		return errUnreadable
	}
	return nil
}

// readAlignSide is one side's bytes, never nil: an empty file is present.
func readAlignSide(file string) ([]byte, error) {
	// Stat first: opening a named pipe would block.
	info, err := os.Stat(file)
	if err != nil {
		return nil, err
	}
	limit := int64(lang.DefaultMaxFileBytes)
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("a side is a regular file of at most %d bytes", limit)
	}
	src, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return append([]byte{}, src...), nil
}
