package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type roleFileRow struct {
	SchemaVersion int    `json:"schema_version"`
	Row           string `json:"row"`
	view.FileRole
	TestUnit        *compose.TestUnit    `json:"test_unit,omitempty"`
	TestUnitUnknown string               `json:"test_unit_unknown,omitempty"`
	EntryPoints     []compose.EntryPoint `json:"entry_points,omitempty"`
	EntryUnknown    []string             `json:"entry_unknown,omitempty"`
	FanIn           *int                 `json:"fan_in,omitempty"`
	FanInRank       int                  `json:"fan_in_rank,omitempty"`
}

type rolesSummaryRow struct {
	occurrenceSummaryRow
	FanIn        string   `json:"fan_in"`
	FanInUnknown []string `json:"fan_in_unknown,omitempty"`
}

func cmdRoles(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("roles", flag.ContinueOnError)
	bounds := treeBoundFlags(flags)
	root := flags.String("root", ".", "directory to read")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	ctx, cacheErr := bounds(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	if flags.NArg() != 0 {
		return usageError{errors.New("roles takes no arguments; name the directory with -root")}
	}
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	limits := treeLimits(ctx)
	report := view.ClassifyFiles(ctx, repo.FS(), view.TreeOptions{
		MaxEntries: limits.entries, MaxFiles: limits.files, MaxBytes: limits.bytes,
		MaxFileBytes: limits.fileBytes, Timeout: limits.timeout(),
	})
	graph, err := loadGraph(ctx, graphRun{
		root: *root, maxMemory: defaultMaxMemory, expandGoPackages: true,
		kinds: compose.Kinds{Deps: true, Links: true},
	})
	if err != nil {
		return err
	}
	readCtx, cancel := context.WithTimeout(ctx, treeLimits(ctx).timeout())
	defer cancel()
	entries := map[string]compose.FileEntries{}
	for _, file := range compose.FindEntryPoints(readCtx, repo.FS(), graph.tree, limits.fileBytes) {
		entries[file.Path] = file
	}
	ranks := compose.FanIn(graph.build)
	fanIn := map[string]compose.FileFanIn{}
	for _, file := range ranks.Files {
		fanIn[file.Path] = file
	}
	units := compose.FindTestUnits(readCtx, repo.FS(), report.Files, limits.fileBytes)
	writer := json.NewEncoder(out)
	for _, file := range report.Files {
		row := roleFileRow{
			SchemaVersion: schemaVersion, Row: "file", FileRole: file,
			TestUnit: units[file.Path].Unit, TestUnitUnknown: units[file.Path].Unknown,
			EntryPoints: entries[file.Path].Entries, EntryUnknown: entries[file.Path].Unknown,
		}
		if count, ok := fanIn[file.Path]; ok {
			row.FanIn, row.FanInRank = &count.FanIn, count.Rank
		} else {
			row.EntryUnknown = []string{"not read by the graph"}
		}
		if err := writer.Encode(row); err != nil {
			return err
		}
	}
	summary := rolesSummaryRow{
		occurrenceSummaryRow: occurrenceSummaryRow{
			SchemaVersion: schemaVersion, Row: "summary", FilesRead: report.FilesRead,
			FilesSkipped: len(report.Skipped), Skipped: treeSkipDisplay(report.Skipped),
		},
		FanIn: "complete", FanInUnknown: ranks.Unknown,
	}
	if len(ranks.Unknown) > 0 {
		summary.FanIn = "partial"
	}
	if err := writer.Encode(summary); err != nil {
		return err
	}
	return treeReadExit(ctx, report.Skipped, "roles tree read incomplete; see skipped paths")
}
