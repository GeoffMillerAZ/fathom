package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"os"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

var _ = registerVerb(verbRecord{
	Name:        "callkeys",
	Usage:       "  fathom-lang callkeys (-table env|routes|crypto | -tables FILE) [-root DIR]",
	Run:         cmdCallKeys,
	Schemas:     []string{"callkeys"},
	Provisional: true,
})

type callKeysReport struct {
	SchemaVersion int                  `json:"schema_version"`
	Table         string               `json:"table"`
	LookedFor     []view.CallKeyCallee `json:"looked_for"`
	Packages      []string             `json:"packages,omitempty"`
	Sites         []view.CallKeySite   `json:"sites"`
	FilesRead     int                  `json:"files_read"`
	FilesSkipped  int                  `json:"files_skipped"`
	Skipped       []treeSkipWire       `json:"skipped"`
	Measured      *bool                `json:"measured,omitempty"`
	TableDigest   string               `json:"table_digest,omitempty"`
}

// cmdCallKeys prints the call sites of one built-in table or of a caller's table file. It exits 1 when a file the table reads was not read.
func cmdCallKeys(ctx context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags := flag.NewFlagSet("callkeys", flag.ContinueOnError)
	bounds := treeBoundFlags(flags)
	root := flags.String("root", ".", "directory to read")
	table := flags.String("table", "", "call table to read: env, routes or crypto")
	file := flags.String("tables", "", "JSON file of a caller's call table")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	ctx, cacheErr := bounds(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	if flags.NArg() != 0 || (*table == "") == (*file == "") || *table != "" && *table != "env" && *table != "routes" && *table != "crypto" {
		return usageError{errors.New("callkeys needs -table env, -table routes, -table crypto or -tables FILE and no other argument")}
	}
	var tables view.CallTables
	if *file != "" {
		var err error
		if tables, err = readCallTableFile(*file); err != nil {
			return usageError{err}
		}
	}
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	limits := treeLimits(ctx)
	options := view.TreeOptions{
		MaxEntries: limits.entries, MaxFiles: limits.files, MaxBytes: limits.bytes,
		MaxFileBytes: limits.fileBytes, Timeout: limits.timeout(),
	}
	var got view.CallKeyResult
	if *file != "" {
		got, err = view.ReadCallKeysWithTables(ctx, repo.FS(), tables, options)
	} else {
		got, err = view.ReadCallKeys(ctx, repo.FS(), *table, options)
	}
	if err != nil {
		return err
	}
	if err := writeDocument(out, "callkeys", callKeysReport{
		SchemaVersion: schemaVersion, Table: got.Table, LookedFor: got.LookedFor, Packages: got.Packages, Sites: got.Sites,
		FilesRead: got.FilesRead, FilesSkipped: len(got.Skipped), Skipped: treeSkipDisplay(got.Skipped),
		Measured: got.Measured, TableDigest: got.TableDigest,
	}); err != nil {
		return err
	}
	for i, skip := range got.Skipped {
		if skip.Reason == view.SkipUnmeasuredDialect {
			continue
		}
		if err := treeReadExit(ctx, got.Skipped[i:i+1], "callkeys tree read incomplete; see skipped paths"); err != nil {
			return err
		}
	}
	return nil
}

// readCallTableFile reads and checks a table file. No error names the file's path.
func readCallTableFile(name string) (view.CallTables, error) {
	unread := errors.New("callkeys cannot read the table file")
	info, err := os.Stat(name)
	if err != nil || !info.Mode().IsRegular() {
		return view.CallTables{}, unread
	}
	file, err := os.Open(name)
	if err != nil {
		return view.CallTables{}, unread
	}
	defer file.Close()
	// One byte over the bound lets the parser refuse the size.
	data, err := io.ReadAll(io.LimitReader(file, view.MaxCallTableBytes+1))
	if err != nil {
		return view.CallTables{}, unread
	}
	return view.ParseCallTables(data)
}
