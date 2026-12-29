package main

// catalog_diff.go -- fathom-lang catalog diff: what changed between two versions a provider catalog holds
// (pkg/lang/iac.DiffCatalog). It prints names, paths and flags, never a schema value or description.

import (
	"errors"
	"flag"
	"io"
	"os"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
)

func cmdCatalogDiff(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("catalog diff", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return parseError(err)
	}
	if fs.NArg() != 2 {
		return usageError{errors.New("catalog diff takes two arguments, each CATALOG or CATALOG@VERSION")}
	}
	a, av, err := openCatalogVersion(fs.Arg(0))
	if err != nil {
		return err
	}
	b, bv, err := openCatalogVersion(fs.Arg(1))
	if err != nil {
		return err
	}
	d, err := iac.DiffCatalog(a, av, b, bv)
	if err != nil {
		return err
	}
	return writeDocument(out, "catalog-diff", struct {
		SchemaVersion int              `json:"schema_version"`
		Diff          *iac.CatalogDiff `json:"diff"`
	}{schemaVersion, d})
}

// openCatalogVersion reads PATH or PATH@VERSION. An argument that names a file is a path, whatever it holds, and
// with no version it means the highest one the catalog holds.
func openCatalogVersion(arg string) (*iac.Catalog, string, error) {
	path, version := arg, ""
	if _, err := os.Stat(arg); err != nil {
		if i := strings.LastIndexByte(arg, '@'); i > 0 {
			path, version = arg[:i], arg[i+1:]
		}
	}
	c, err := iac.OpenCatalog(path)
	if err != nil {
		return nil, "", err
	}
	if v := c.Versions(); version == "" && len(v) > 0 {
		version = v[len(v)-1]
	}
	return c, version, nil
}
