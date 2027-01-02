package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
)

// goPackageReport is the answer of closure -reverse -go-packages (schema
// closure-go-packages).
type goPackageReport struct {
	SchemaVersion int      `json:"schema_version"`
	Seeds         []string `json:"seeds"`
	compose.GoPackageReach
	Provenance *provenance `json:"provenance,omitempty"`
}

func cmdClosureGoPackages(ctx context.Context, flags *flag.FlagSet, reverse bool, roots rootList, out io.Writer) error {
	var refused string
	flags.Visit(func(f *flag.Flag) {
		if refused == "" && f.Name != "root" && f.Name != "reverse" && f.Name != "go-packages" && f.Name != "result-cache" {
			refused = f.Name
		}
	})
	named, err := roots.named()
	switch {
	case err != nil:
		return usageError{err}
	case !reverse:
		return usageError{errors.New("-go-packages needs -reverse")}
	case refused != "":
		return usageError{fmt.Errorf("-%s does not apply to -go-packages", refused)}
	case named != nil:
		return usageError{errors.New("-go-packages does not apply to named roots")}
	}
	reading := beginProvenance(ctx, provenanceSource{dir: roots.last()})
	repo, err := os.OpenRoot(roots.last())
	if err != nil {
		return errors.New("cannot open the closure root")
	}
	defer repo.Close()
	ctx, cancel := context.WithTimeout(ctx, treeLimits(ctx).timeout())
	defer cancel()
	limits := treeLimits(ctx)
	seeds := slices.Compact(slices.Sorted(slices.Values(flags.Args())))
	reach, err := compose.ReverseGoPackages(ctx, repo, seeds, compose.Limits{Entries: limits.entries, Files: limits.files, Bytes: limits.bytes})
	if err != nil {
		return inputUsage(err)
	}
	report := goPackageReport{SchemaVersion: schemaVersion, Seeds: seeds, GoPackageReach: reach}
	if report.Provenance, err = reading.finish(ctx, flags); err != nil {
		return err
	}
	if err := writeDocument(out, "closure-go-packages", report); err != nil {
		return err
	}
	for _, s := range reach.Stoppers {
		if s.Code == "unread-seed" {
			return fmt.Errorf("%s was not read; see skipped paths%s", s.Path, stoppedBy(ctx, reach.Skipped))
		}
	}
	return treeReadExit(ctx, reach.Skipped, "graph tree read incomplete; see skipped paths")
}
