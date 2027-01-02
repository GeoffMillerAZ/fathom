package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/export"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// writeRows prints extract's files as JSON Lines: the header, then view.Rows of each file in the order the nested
// document lists them. It is the one place the binary shapes rows, so a Go consumer of view.Rows gets the same lines.
func writeRows(out io.Writer, files []fileResult) error {
	rows := []view.Row{view.Header(schemaVersion)}
	for _, f := range files {
		var r lang.Result
		errText := f.Error
		if f.Result != nil {
			r = *f.Result
		} else if errText == "" {
			errText = "no result"
		}
		rows = append(rows, view.Rows(f.Path, errText, r)...)
	}
	return view.WriteJSONLines(out, rows)
}

// schemaFS holds the JSON Schema sources, beside this command. The same files are published under
// docs/schema/fathom-lang, and a test fails when the two copies differ.
//
//go:embed schemas/*.schema.json
var schemaFS embed.FS

// cmdSchema prints the JSON Schema (draft 2020-12) of one output shape, embedded in the binary so a consumer gets
// the schema of the version it runs. Provisional (CH-D6).
func cmdSchema(ctx context.Context, args []string, out io.Writer) error {
	if len(args) > 0 && args[0] == "-compat" {
		if len(args) != 2 {
			return usageError{errors.New("schema -compat takes one directory")}
		}
		return schemaCompat(ctx, args[1], out)
	}
	names := schemaNameList()
	list := strings.Join(names[:len(names)-1], ", ") + ", or " + names[len(names)-1]
	if len(args) != 1 {
		return usageError{errors.New("schema takes one name: " + list)}
	}
	name := args[0]
	if !slices.Contains(names, name) {
		return usageError{fmt.Errorf("schema %q: want %s", name, list)}
	}
	b, err := schemaFiles.ReadFile("schemas/" + name + ".schema.json")
	if err != nil {
		return err
	}
	_, err = out.Write(b)
	return err
}

// schemaCompat compares the embedded schemas with the copy in dir and prints
// the breaks, then fails when there is one.
func schemaCompat(ctx context.Context, dir string, out io.Writer) error {
	current, err := fs.Sub(schemaFiles, "schemas")
	if err != nil {
		return err
	}
	reading := beginProvenance(ctx, provenanceSource{name: "copy", dir: dir})
	older := os.DirFS(dir)
	breaks, err := export.CompareSchemas(older, current)
	if err != nil {
		return err
	}
	compared, err := fs.Glob(older, "*.schema.json")
	if err != nil {
		return err
	}
	type schemaTier struct {
		Name string `json:"name"`
		Tier string `json:"tier"`
	}
	var tiers []schemaTier
	for _, name := range slices.Sorted(slices.Values(schemaNameList())) {
		data, err := fs.ReadFile(current, name+".schema.json")
		if err != nil {
			return err
		}
		var head struct {
			Tier string `json:"x-tier"`
		}
		if err := json.Unmarshal(data, &head); err != nil {
			return err
		}
		tiers = append(tiers, schemaTier{name, head.Tier})
	}
	header, err := reading.finish(ctx, flag.NewFlagSet("schema", flag.ContinueOnError))
	if err != nil {
		return err
	}
	if err := writeJSON(out, export.Envelope{
		Schema: "compat", SchemaVersion: schemaVersion, Tier: "provisional", Provenance: header,
		Coverage: map[string]int{"schemas_compared": len(compared)},
		Payload: struct {
			Breaks  []export.SchemaBreak `json:"breaks"`
			Schemas []schemaTier         `json:"schemas"`
		}{breaks, tiers},
	}); err != nil {
		return err
	}
	if len(breaks) > 0 {
		return fmt.Errorf("schema -compat: %d incompatible change(s)", len(breaks))
	}
	return nil
}
