package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/geoffmilleraz/fathom/pkg/lang"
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
	bounds := treeBoundFlags(flags)
	root := flags.String("root", ".", "repository root")
	moduleSize := moduleFlag(flags)
	maxMemory := flags.String("max-memory", defaultMaxMemory, "memory ceiling of the reader process")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	ctx, cacheErr := bounds(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	if flags.NArg() != 0 {
		return usageError{errors.New("inventory takes no PATH")}
	}
	memory, err := parseSize(*maxMemory)
	if err != nil {
		return usageError{err}
	}
	ctx, err = configureModule(ctx, flags, *moduleSize, memory, lang.DefaultReadDeadline)
	if err != nil {
		return err
	}
	repo, err := os.OpenRoot(*root)
	if err != nil {
		return fmt.Errorf("opening inventory root: %w", lang.PublicReadError(*root, err))
	}
	defer repo.Close()
	ctx, stop := supervisedInterrupt(ctx)
	ctx, cancel := context.WithTimeout(ctx, treeLimits(ctx).timeout())
	defer cancel()
	results, skipped, filesRead := readTreeFiles(ctx, repo, treeLimits(ctx), memory)
	stop()
	report := inventoryReport{SchemaVersion: schemaVersion, Inputs: view.InventoryWithPackages(results), FilesRead: filesRead, Skipped: skipped}
	if err := writeDocument(out, "inventory", report); err != nil {
		return err
	}
	return treeReadExit(ctx, skipped, "inventory tree read incomplete; see skipped paths")
}
