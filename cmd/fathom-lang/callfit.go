package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"io"
	"io/fs"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

var _ = registerVerb(verbRecord{
	Name:        "callfit",
	Usage:       "  fathom-lang callfit OLD NEW",
	Run:         cmdCallFit,
	Schemas:     []string{"callfit"},
	Provisional: true,
})

type callFitReport struct {
	SchemaVersion int `json:"schema_version"`
	view.CallMisfitReport
	ModuleRows    []iac.ModuleCallMisfit  `json:"module_rows"`
	ModuleUnknown []iac.ModuleCallUnknown `json:"module_unknown"`
}

// cmdCallFit lists the Python calls of NEW that no longer fit a changed
// function, and the local Terraform module calls that newly no longer fit their
// module. It exits 1 when a file of either tree was not read.
func cmdCallFit(ctx context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags := flag.NewFlagSet("callfit", flag.ContinueOnError)
	bounds := treeBoundFlags(flags)
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	ctx, cacheErr := bounds(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	if flags.NArg() != 2 {
		return usageError{errors.New("callfit needs an old and a new directory")}
	}
	old, err := openTreeRoot(flags.Arg(0))
	if err != nil {
		return err
	}
	defer old.Close()
	repo, err := openTreeRoot(flags.Arg(1))
	if err != nil {
		return err
	}
	defer repo.Close()
	reader, err := deps.New()
	if err != nil {
		return err
	}
	imports := func(ctx context.Context, tree fs.FS, name string) ([]view.CallImport, error) {
		read, err := reader.ReadFiles(ctx, tree, []deps.Input{{Path: name, Dialect: "python"}})
		if err != nil {
			return nil, err
		}
		var arcs []view.CallImport
		for _, edge := range read[0].Edges {
			arcs = append(arcs, view.CallImport{Raw: edge.Raw, To: edge.To})
		}
		return arcs, nil
	}
	limits := treeLimits(ctx)
	report := view.ReadCallMisfits(ctx, old.FS(), repo.FS(), view.TreeOptions{
		MaxEntries: limits.entries, MaxFiles: limits.files, MaxBytes: limits.bytes,
		MaxFileBytes: limits.fileBytes, Timeout: limits.timeout(),
	}, imports)
	modules := iac.ReadModuleCallMisfits(ctx, old.FS(), repo.FS(), iac.ModuleCallLimits{
		MaxEntries: limits.entries, MaxFiles: limits.files, MaxBytes: limits.bytes,
		MaxFileBytes: limits.fileBytes, Timeout: limits.timeout(),
	})
	report.FilesRead += modules.FilesRead
	for _, skip := range modules.Skipped {
		report.Skipped = append(report.Skipped, view.CallSkip{Tree: skip.Tree, TreeSkip: view.TreeSkip{Path: skip.Path, Reason: skip.Reason, Subtree: skip.Subtree}})
	}
	// Both readers walk the trees, so a folder neither could list is named twice.
	slices.SortStableFunc(report.Skipped, func(a, b view.CallSkip) int {
		return cmp.Or(cmp.Compare(a.Tree, b.Tree), cmp.Compare(a.Path, b.Path), cmp.Compare(a.Reason, b.Reason))
	})
	report.Skipped = slices.Compact(report.Skipped)
	report.Complete = len(report.Skipped) == 0
	if err := writeDocument(out, "callfit", callFitReport{SchemaVersion: schemaVersion, CallMisfitReport: report, ModuleRows: modules.Rows, ModuleUnknown: modules.Unknown}); err != nil {
		return err
	}
	if report.Complete {
		return nil
	}
	skipped := make([]view.TreeSkip, len(report.Skipped))
	for i, skip := range report.Skipped {
		skipped[i] = skip.TreeSkip
	}
	return errors.New("callfit tree read incomplete; see skipped paths" + stoppedBy(ctx, skipped))
}
