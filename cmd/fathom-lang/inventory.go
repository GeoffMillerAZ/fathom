package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type inventoryReport struct {
	SchemaVersion int                   `json:"schema_version"`
	Inputs        []view.InventoryEntry `json:"inputs"`
	FilesRead     int                   `json:"files_read"`
	Skipped       []linkSkip            `json:"skipped"`
}

func cmdInventory(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("inventory", flag.ContinueOnError)
	root := flags.String("root", ".", "repository root")
	maxMemory := flags.String("max-memory", defaultMaxMemory, "memory ceiling of the reader process")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	if flags.NArg() != 0 {
		return usageError{errors.New("inventory takes no PATH")}
	}
	memory, err := parseSize(*maxMemory)
	if err != nil {
		return usageError{err}
	}
	repo, err := os.OpenRoot(*root)
	if err != nil {
		var pathErr *fs.PathError
		if errors.As(err, &pathErr) {
			err = pathErr.Err
		}
		return fmt.Errorf("opening inventory root: %w", err)
	}
	defer repo.Close()
	ctx, stop := supervisedInterrupt(ctx)
	ctx, cancel := context.WithTimeout(ctx, linksDeadline)
	defer cancel()
	results, skipped, filesRead := readTreeFiles(ctx, repo, defaultTreeLimits(), memory)
	stop()
	report := inventoryReport{SchemaVersion: schemaVersion, Inputs: view.Inventory(results), FilesRead: filesRead, Skipped: skipped}
	if err := writeJSON(out, report); err != nil {
		return err
	}
	return treeReadExit(skipped, "inventory tree read incomplete; see skipped paths")
}
