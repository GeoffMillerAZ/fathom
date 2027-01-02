package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"io/fs"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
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
	return writeRoles(ctx, out, repo.FS(), report, graph, err)
}

// Keep the role scan's file and byte limits in force when looking for entry
// points and test membership. A skipped configuration must remain visible
// to Stat so that an unread configuration cannot look like an absent one.
type roleInputs struct {
	fs.FS
	read map[string]bool
}

func (f roleInputs) Stat(name string) (fs.FileInfo, error) { return fs.Stat(f.FS, name) }

func (f roleInputs) Open(name string) (fs.File, error) {
	if !f.read[name] {
		return nil, fs.ErrPermission
	}
	return f.FS.Open(name)
}

// A graph failure leaves the independently classified roles intact. Emit
// those rows and a partial summary before returning the original error.
func writeRoles(ctx context.Context, out io.Writer, repo fs.FS, report view.RolesResult, graph graphLoaded, graphErr error) error {
	limits := treeLimits(ctx)
	readCtx, cancel := context.WithTimeout(ctx, limits.timeout())
	defer cancel()
	inputs := roleInputs{FS: repo, read: make(map[string]bool, len(report.Files))}
	for _, file := range report.Files {
		inputs.read[file.Path] = true
	}
	for _, skip := range report.Skipped {
		delete(inputs.read, skip.Path)
	}
	entries := map[string]compose.FileEntries{}
	var ranks compose.FanInReport
	if graphErr == nil {
		for _, file := range compose.FindEntryPoints(readCtx, inputs, graph.tree, limits.fileBytes) {
			entries[file.Path] = file
		}
		ranks = compose.FanIn(graph.build)
	}
	fanIn := map[string]compose.FileFanIn{}
	for _, file := range ranks.Files {
		fanIn[file.Path] = file
	}
	units := compose.FindTestUnits(readCtx, inputs, report.Files, limits.fileBytes)
	missing := graphErr != nil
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
			missing = true
			row.EntryUnknown = []string{"not read by the graph"}
		}
		if err := writer.Encode(row); err != nil {
			return err
		}
	}
	if missing && !slices.Contains(ranks.Unknown, depgraph.StopNotRead) {
		ranks.Unknown = append(ranks.Unknown, depgraph.StopNotRead)
		slices.Sort(ranks.Unknown)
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
	if graphErr != nil {
		return graphErr
	}
	return treeReadExit(ctx, report.Skipped, "roles tree read incomplete; see skipped paths")
}
